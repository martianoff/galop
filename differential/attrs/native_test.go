package attrs

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"

	na "github.com/martianoff/galop/differential/attrs/native"
)

// nativeParse parses src with galop's native parser, whose code runs on
// contexts shaped like ANTLR's: what the actions saw, the contexts' tree, the
// native tree, the count and the syntax errors.
func nativeParse(src string) (result, string) {
	na.Trace = nil
	p := na.NewAttrsParser(na.AttrsLex(src))
	ctx := p.Prog(5)
	var msgs []string
	for _, e := range p.Errors() {
		msgs = append(msgs, e.Error())
	}
	return result{na.Trace, ctx.ToStringTree(nil, p), ctx.GetCount(), msgs, 0}, p.Root().ToStringTree()
}

// nativeFirstError parses src with ParseProg, which stops at the first error.
func nativeFirstError(src string) ([]string, string, int) {
	na.Trace = nil
	ctx, err := na.NewAttrsParser(na.AttrsLex(src)).ParseProg(5)
	if err != nil {
		return na.Trace, err.Error(), 0
	}
	return na.Trace, "", ctx.GetCount()
}

// checkNative compares the native parser's parses of src with ANTLR's.
func checkNative(t *testing.T, name, src string) bool {
	t.Helper()
	want := antlrParse(src)
	got, tree := nativeParse(src)
	ok := true
	if !slices.Equal(got.trace, want.trace) {
		t.Errorf("%s: trace\n native %q\n ANTLR  %q\n%s", name, got.trace, want.trace, src)
		ok = false
	}
	if got.tree != want.tree || tree != want.tree || got.count != want.count {
		t.Errorf("%s: tree\n native %d %s\n tree   %s\n ANTLR  %d %s\n%s", name, got.count, got.tree, tree, want.count, want.tree, src)
		ok = false
	}
	if !slices.Equal(got.errors, want.errors) {
		t.Errorf("%s: errors\n native %q\n ANTLR  %q\n%s", name, got.errors, want.errors, src)
		ok = false
	}
	trace, firstErr, count := nativeFirstError(src)
	wantErr, wantTrace := "", want.trace
	if len(want.errors) > 0 {
		wantErr, wantTrace = want.errors[0], want.trace[:want.first]
	}
	if firstErr != wantErr || !slices.Equal(trace, wantTrace) || (wantErr == "" && count != want.count) {
		t.Errorf("%s: ParseProg\n native %q %q\n ANTLR  %q %q\n%s", name, firstErr, trace, wantErr, wantTrace, src)
		ok = false
	}
	return ok
}

func TestNativeValidProgramsMatchANTLR(t *testing.T) {
	for i, src := range programs {
		checkNative(t, fmt.Sprintf("program %d", i), src)
	}
}

func TestNativeMutantsMatchANTLR(t *testing.T) {
	r := rand.New(rand.NewSource(2))
	withErrors, failed := 0, 0
	for i := 0; i < 3000 && failed < 10; i++ {
		src := programs[r.Intn(len(programs)-1)]
		for k := r.Intn(3); k >= 0; k-- {
			src = mutate(r, src)
		}
		if !checkNative(t, fmt.Sprintf("mutant %d", i), src) {
			failed++
		}
		if len(antlrParse(src).errors) > 0 {
			withErrors++
		}
	}
	if failed == 0 && withErrors < 1500 {
		t.Errorf("only %d mutants have a syntax error, want at least 1500", withErrors)
	}
}

func BenchmarkNative(b *testing.B) {
	ts := na.AttrsLex(benchInput)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		na.Trace = na.Trace[:0]
		if na.NewAttrsParser(ts).Prog(5).GetCount() != 31*500 {
			b.Fatal("not the whole program")
		}
	}
}
