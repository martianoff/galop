package milvus

import (
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	plan "github.com/martianoff/galop/differential/convert/plan/antlr"
)

// antlrFlavor parses q with galop's antlr flavor, a fresh lexer and parser
// as ANTLR's generated parser is used, and reports whether it parsed.
func antlrFlavor(q string) bool {
	errs := &errorCount{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := plan.NewPlanGalopLexer(antlr.NewInputStream(q))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := plan.NewPlanGalopParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	p.Expr()
	return errs.n == 0
}

// retained is how many bytes of heap parse leaves reachable after a GC.
func retained(parse func()) int64 {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	parse()
	runtime.GC()
	runtime.ReadMemStats(&after)
	return int64(after.HeapAlloc) - int64(before.HeapAlloc)
}

// nested is a valid expression nested depth levels deep, each level a
// chained range, as in galop#118.
func nested(depth int) string {
	return strings.Repeat("(10 < a < 100 and ", depth) + "a > 1" + strings.Repeat(")", depth)
}

// TestDeepInputLeavesLittleInTheFullContextCache parses a deeply nested
// expression. Plan.g4's entry rule doesn't end with EOF, so its conflicts go
// through full-context prediction under call stacks as deep as the input.
// The cache keeps only predictions under stacks of at most
// PlanGalopFullMaxDepth frames, so deep input leaves little in it (galop#118:
// 350 MB at depth 8,000).
func TestDeepInputLeavesLittleInTheFullContextCache(t *testing.T) {
	plan.PlanGalopFullReset()
	q := nested(2000)
	var ok bool
	kept := retained(func() { ok = antlrFlavor(q) })
	if !ok {
		t.Fatal("galop rejects the nested expression")
	}
	if kept > 2<<20 {
		t.Errorf("parsing a 2,000-deep expression keeps %d KB, want at most 2 MB", kept>>10)
	}
	if states, _, _ := plan.PlanGalopFullStats(); states == 0 {
		t.Error("the full-context cache holds no states: the test no longer exercises it")
	}
}

// TestFullContextCacheStartsOver bounds the cache to a few states: it starts
// over instead of growing past them or keeping its first inputs for good, and
// every answer stays ANTLR's.
func TestFullContextCacheStartsOver(t *testing.T) {
	defer func(n int) { plan.PlanGalopFullMaxStates = n }(plan.PlanGalopFullMaxStates)
	plan.PlanGalopFullMaxStates = 4
	plan.PlanGalopFullReset()
	_, _, before := plan.PlanGalopFullStats()
	for depth := 1; depth <= 20; depth++ {
		q := nested(depth)
		if antlrFlavor(q) != LL(q) {
			t.Fatalf("galop and ANTLR disagree on %q", q)
		}
	}
	for _, q := range load(t) {
		if !antlrFlavor(q) {
			t.Errorf("galop rejects %q", q)
		}
	}
	states, _, resets := plan.PlanGalopFullStats()
	if resets == before {
		t.Error("the bounded cache never started over")
	}
	if states > 4 {
		t.Errorf("the cache holds %d states, bound 4", states)
	}
}

// fallbackShape is an expression whose parse ANTLR's prediction finishes by
// falling back on an alternative (see antlrError), so galop caches the answer
// by token types.
const fallbackShape = "1 < a < b"

// TestFallbackCacheCountsWhatItStores parses one new shape on many
// goroutines at once: the cache stores it once and counts it once
// (galop#120 counted each goroutine's attempt).
func TestFallbackCacheCountsWhatItStores(t *testing.T) {
	plan.PlanGalopFallbackReset()
	var wg sync.WaitGroup
	for range 64 {
		wg.Go(func() { antlrFlavor(fallbackShape) })
	}
	wg.Wait()
	if entries, _, _ := plan.PlanGalopFallbackStats(); entries != 1 {
		t.Errorf("the fallback cache counts %d entries for one shape, want 1", entries)
	}
}

// TestFallbackCacheStartsOver bounds the cache to a few answers: it starts
// over instead of keeping its first shapes for good.
func TestFallbackCacheStartsOver(t *testing.T) {
	defer func(n int64) { plan.PlanGalopFallbackMax = n }(plan.PlanGalopFallbackMax)
	plan.PlanGalopFallbackMax = 3
	plan.PlanGalopFallbackReset()
	_, _, before := plan.PlanGalopFallbackStats()
	for n := 1; n <= 10; n++ {
		// Each length is a new shape of token types.
		q := strings.Repeat("x == 1 and ", n) + fallbackShape
		if antlrFlavor(q) != LL(q) {
			t.Fatalf("galop and ANTLR disagree on %q", q)
		}
	}
	entries, _, resets := plan.PlanGalopFallbackStats()
	if resets == before {
		t.Error("the bounded fallback cache never started over")
	}
	if entries >= 3 {
		t.Errorf("the fallback cache holds %d entries, bound 3", entries)
	}
}
