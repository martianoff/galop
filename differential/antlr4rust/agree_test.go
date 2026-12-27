// The trees of galop's Rust parsers against antlr4rust's, on the inputs the
// comparison times (see BUILD.bazel): SigNoz's filter expressions with
// FilterQuery.g4, and every file of the GALA corpus with gala.g4. galop's
// parsers are checked against ANTLR 4.13's elsewhere (//differential/rust);
// here the trees of every input both parse must be the same, and an input
// one parses and the other does not must be one antlr4rust misreads (see
// leadsOffChannel).
package antlr4rust_test

import (
	"bufio"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/martianoff/galop/differential/corpus"
)

var (
	exprs    = flag.String("exprs", "", "SigNoz's expressions, a JSON array (runfiles location)")
	manifest = flag.String("manifest", "", "the GALA corpus manifest (runfiles location)")
	fqGalop  = flag.String("filterquery_galop", "", "galop's FilterQuery dump program")
	fqA4r    = flag.String("filterquery_antlr4rust", "", "antlr4rust's FilterQuery dump program")
	galaG    = flag.String("gala_galop", "", "galop's gala dump program")
	galaA4r  = flag.String("gala_antlr4rust", "", "antlr4rust's gala dump program")
)

func TestFilterQueryTrees(t *testing.T) {
	data, err := os.ReadFile(corpus.Locate(*exprs))
	if err != nil {
		t.Fatal(err)
	}
	var texts []string
	if err := json.Unmarshal(data, &texts); err != nil {
		t.Fatal(err)
	}
	compare(t, texts, *fqGalop, *fqA4r)
}

func TestGalaTrees(t *testing.T) {
	files, err := corpus.FromManifest(*manifest)
	if err != nil {
		t.Fatal(err)
	}
	texts := make([]string, len(files))
	for i, f := range files {
		texts[i] = f.Src
	}
	compare(t, texts, *galaG, *galaA4r)
}

// compare checks that galop's and antlr4rust's dump programs give the same
// trees for texts, and that where only galop's parses an input, antlr4rust
// misreads its first token (leadsOffChannel). It logs the counts, and fails
// if no tree is the same.
func compare(t *testing.T, texts []string, galop, a4r string) {
	t.Helper()
	file := filepath.Join(t.TempDir(), "inputs.txt")
	if err := corpus.WriteSamples(file, texts); err != nil {
		t.Fatal(err)
	}
	g, a := dump(t, galop, file), dump(t, a4r, file)
	if len(g) != len(texts) || len(a) != len(texts) {
		t.Fatalf("%d inputs, galop's dump gave %d trees, antlr4rust's %d", len(texts), len(g), len(a))
	}
	same, rejected, misread := 0, 0, 0
	for i, text := range texts {
		switch {
		case g[i] == a[i] && g[i] == "":
			rejected++
		case g[i] == a[i]:
			same++
		case g[i] != "" && a[i] == "" && leadsOffChannel(text):
			misread++
		default:
			t.Errorf("input %d: galop's tree\n%s\nantlr4rust's\n%s\ninput:\n%s", i, g[i], a[i], text)
		}
	}
	t.Logf("%d inputs: %d the same trees, %d rejected by both, %d with a comment first that antlr4rust parses as a token", len(texts), same, rejected, misread)
	if same == 0 {
		t.Error("no input parsed the same by both")
	}
}

// leadsOffChannel is whether text begins, after white space, with a comment:
// a token off the parser's channel, which antlr4rust 0.3.0-beta's
// CommonTokenStream hands its parser as the first token (its lt(1) reads
// the token at the stream's index before skipping off-channel tokens, as
// ANTLR's lazy initialization does), so that it reports a syntax error
// there.
func leadsOffChannel(text string) bool {
	s := strings.TrimLeft(text, " \t\r\n")
	return strings.HasPrefix(s, "//") || strings.HasPrefix(s, "/*")
}

// dump runs a dump program (dump.rs) over file and gives each input's tree,
// or "" for one with a syntax error.
func dump(t *testing.T, prog, file string) []string {
	t.Helper()
	cmd := exec.Command(corpus.Locate(prog), file)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", prog, err)
	}
	trees, err := parseDump(out)
	if err != nil {
		t.Fatalf("%s: %v", prog, err)
	}
	return trees
}

// parseDump reads a dump program's output without --recover.
func parseDump(out []byte) ([]string, error) {
	r := bufio.NewReader(bytes.NewReader(out))
	var trees []string
	for {
		line, err := r.ReadString('\n')
		if line == "" && err != nil {
			return trees, nil
		}
		line = strings.TrimSuffix(line, "\n")
		if line == "X" {
			trees = append(trees, "")
			continue
		}
		n, err := strconv.Atoi(strings.TrimPrefix(line, "T "))
		if err != nil || !strings.HasPrefix(line, "T ") {
			return nil, fmt.Errorf("malformed dump line %q", line)
		}
		tree := make([]byte, n+1)
		if _, err := io.ReadFull(r, tree); err != nil {
			return nil, err
		}
		trees = append(trees, string(tree[:n]))
	}
}
