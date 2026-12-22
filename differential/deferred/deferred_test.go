package deferred

import (
	"encoding/json"
	"flag"
	"os"
	"strings"
	"testing"

	"github.com/martianoff/galop/differential/corpus"
)

var (
	manifest = flag.String("manifest", "", "corpus_manifest of the GALA corpus")
	exprs    = flag.String("exprs", "", "Milvus's exprs.json, by runfiles location or path")
)

// check holds galop's parses of each input to ANTLR's LL parse, which
// recovers from syntax errors: the recovering parse must run as many actions
// and find an error where ANTLR does, and the parse that stops at the first
// error must parse the same inputs, running the same actions when there is
// none. A parser that ran an action in a pass it then threw away runs too
// many; one that skipped a pass's actions, too few.
func check(t *testing.T, name string, inputs []string, native, recover, ll func(string) (bool, int)) {
	t.Helper()
	failed, total := 0, 0
	for i, src := range inputs {
		gotOK, got := recover(src)
		wantOK, want := ll(src)
		firstOK, first := native(src)
		total += want
		if gotOK != wantOK || got != want || firstOK != wantOK || (firstOK && first != want) {
			failed++
			if failed <= 10 {
				t.Errorf("%s %d: native parsed %v and ran %d actions (%v and %d stopping at the first error); ANTLR %v and %d", name, i, gotOK, got, firstOK, first, wantOK, want)
			}
		}
	}
	if total == 0 {
		t.Errorf("%s: no action ran", name)
	}
	t.Logf("%s: %d inputs, %d actions, %d differ", name, len(inputs), total, failed)
}

func TestGalaActionsRunAsANTLRs(t *testing.T) {
	files, err := corpus.Source{Manifest: *manifest}.Load()
	if err != nil {
		t.Fatal(err)
	}
	srcs := make([]string, len(files))
	for i, f := range files {
		srcs[i] = strings.TrimPrefix(f.Src, "\ufeff")
	}
	check(t, "gala", srcs, GalaNative, GalaRecover, GalaLL)
}

func TestPlanActionsRunAsANTLRs(t *testing.T) {
	data, err := os.ReadFile(corpus.Locate(*exprs))
	if err != nil {
		t.Fatal(err)
	}
	var qs []string
	if err := json.Unmarshal(data, &qs); err != nil {
		t.Fatal(err)
	}
	check(t, "plan", qs, PlanNative, PlanRecover, PlanLL)
}
