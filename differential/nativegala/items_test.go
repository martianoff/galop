package nativegala_test

import (
	"flag"
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/martianoff/galop/differential/corpus"
	"github.com/martianoff/galop/differential/mutate"
	"github.com/martianoff/galop/differential/nativegala"
)

var source corpus.Source

func init() { source.RegisterFlags(flag.CommandLine) }

// result is everything a parse of src gives, as text: the tree or the
// syntax error, then the tree and the errors of the recovering parse.
func result(src string) string {
	var b strings.Builder
	if n, err := nativegala.Parse(src); err != nil {
		b.WriteString("error: " + err.Error())
	} else {
		b.WriteString(n.ToStringTree())
	}
	n, errs := nativegala.ParseSourceFileWithRecovery(nativegala.Tokens(src))
	fmt.Fprintf(&b, "\n%s\n%v", n.ToStringTree(), errs)
	return b.String()
}

// same checks that src parses the same with and without items, and returns
// the parse's work with them.
func same(t *testing.T, name, src string) nativegala.Stats {
	t.Helper()
	nativegala.SetItems(false)
	want := result(src)
	nativegala.SetItems(true)
	if got := result(src); got != want {
		t.Fatalf("%s: the parse with items differs from the parse without", name)
	}
	_, s, _ := nativegala.ParseWithStats(src)
	return s
}

// large is a GALA file of about size bytes made from the corpus: a package
// clause, then the top-level declarations of the corpus files in order,
// repeated. Some of them need the first pass's search, so a large file of
// them used to need it many times over.
func large(t *testing.T, files []corpus.File, size int) string {
	var b strings.Builder
	b.WriteString("package large\n\n")
	for b.Len() < size {
		for _, f := range files {
			n, err := nativegala.Parse(f.Src)
			if err != nil {
				continue
			}
			for _, d := range n.AllTopLevelDeclaration() {
				b.WriteString(d.SourceText())
				b.WriteString("\n\n")
			}
			if b.Len() >= size {
				break
			}
		}
	}
	return b.String()
}

// TestItemsChangeNothing checks that searching item by item gives the parse
// over the whole input: the same tree, or the same syntax error, and the same
// recovering parse, on every corpus file, on mutants of them, and on a large
// file made from the corpus and mutants of it. It turns items off and on, so
// it must not run in parallel with other tests.
func TestItemsChangeNothing(t *testing.T) {
	files, err := source.Load()
	if err != nil {
		t.Fatal(err)
	}
	defer nativegala.SetItems(true)
	var replays int
	for _, f := range files {
		replays += same(t, f.Name, f.Src).ItemReplays
	}
	r := rand.New(rand.NewSource(1))
	for i := 0; i < 3000; i++ {
		f := files[r.Intn(len(files))]
		same(t, fmt.Sprintf("mutant %d of %s", i, f.Name), mutate.Mutate(r, f.Src))
	}
	src := large(t, files, 1<<20)
	s := same(t, "the large file", src)
	if s.ItemReplays == 0 || s.FullContext != 0 {
		t.Errorf("the large file: %+v; want item replays and no full-context prediction", s)
	}
	for i := 0; i < 4; i++ {
		same(t, fmt.Sprintf("mutant %d of the large file", i), mutate.Mutate(r, src))
	}
	t.Logf("corpus: %d item replays; the large file (%d bytes): %+v", replays, len(src), s)
}
