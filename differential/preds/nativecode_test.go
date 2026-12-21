package preds

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"

	nc "github.com/martianoff/galop/differential/preds/nativecode"
)

// nativeReset clears what the native parser's actions keep between
// statements.
func nativeReset() {
	nc.Trace, nc.Keywords, nc.Plus = nil, map[string]bool{}, true
}

// nativeCodeParse parses src with galop's native parser, whose actions and
// predicates run on contexts shaped like ANTLR's.
func nativeCodeParse(src string) (result, string) {
	nativeReset()
	p := nc.NewPredsParser(nc.PredsLex(src))
	ctx := p.Prog()
	var msgs []string
	for _, e := range p.Errors() {
		msgs = append(msgs, e.Error())
	}
	return result{nc.Trace, ctx.ToStringTree(nil, p), msgs, 0}, p.Root().ToStringTree()
}

// checkNativeCode compares the native parser's parses of src with ANTLR's.
func checkNativeCode(t *testing.T, name, src string) bool {
	t.Helper()
	want := antlrParse(src)
	got, tree := nativeCodeParse(src)
	ok := true
	if !slices.Equal(got.trace, want.trace) {
		t.Errorf("%s: trace\n native %q\n ANTLR  %q\n%s", name, got.trace, want.trace, src)
		ok = false
	}
	if got.tree != want.tree || tree != want.tree {
		t.Errorf("%s: tree\n native %s\n tree   %s\n ANTLR  %s\n%s", name, got.tree, tree, want.tree, src)
		ok = false
	}
	if !slices.Equal(got.errors, want.errors) {
		t.Errorf("%s: errors\n native %q\n ANTLR  %q\n%s", name, got.errors, want.errors, src)
		ok = false
	}
	nativeReset()
	_, err := nc.NewPredsParser(nc.PredsLex(src)).ParseProg()
	firstErr := ""
	if err != nil {
		firstErr = err.Error()
	}
	wantErr, wantTrace := "", want.trace
	if len(want.errors) > 0 {
		wantErr, wantTrace = want.errors[0], want.trace[:want.first]
	}
	if firstErr != wantErr || !slices.Equal(nc.Trace, wantTrace) {
		t.Errorf("%s: ParseProg\n native %q %q\n ANTLR  %q %q\n%s", name, firstErr, nc.Trace, wantErr, wantTrace, src)
		ok = false
	}
	return ok
}

func TestNativeCodeProgramsMatchANTLR(t *testing.T) {
	for i, src := range programs {
		checkNativeCode(t, fmt.Sprintf("program %d", i), src)
	}
}

func TestNativeCodeMutantsMatchANTLR(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	withErrors, failed := 0, 0
	for i := 0; i < 5000 && failed < 10; i++ {
		src := programs[r.Intn(len(programs)-1)]
		for k := r.Intn(3); k >= 0; k-- {
			src = mutate(r, src)
		}
		if !checkNativeCode(t, fmt.Sprintf("mutant %d", i), src) {
			failed++
		}
		if len(antlrParse(src).errors) > 0 {
			withErrors++
		}
	}
	if failed == 0 && withErrors < 2500 {
		t.Errorf("only %d mutants have a syntax error, want at least 2500", withErrors)
	}
}

func TestNativeCodePredicatesDecide(t *testing.T) {
	for i, src := range decideCases {
		checkNativeCode(t, fmt.Sprintf("case %d", i), src)
	}
}
