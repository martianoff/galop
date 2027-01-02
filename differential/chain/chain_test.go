package chain

import (
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/martianoff/galop/differential/chain/input"
	ga "github.com/martianoff/galop/differential/convert/chain/antlr"
)

// fresh empties the process's prediction caches.
func fresh() {
	chainGalopDFA.mu.Lock()
	chainGalopDFA.gen.Store(chainGalopNewDFAGen())
	chainGalopDFA.peak, chainGalopDFA.resets = 0, 0
	chainGalopDFA.mu.Unlock()
	chainGalopFullReset()
	chainGalopFull.mu.Lock()
	chainGalopFull.peak, chainGalopFull.resets = 0, 0
	chainGalopFull.mu.Unlock()
}

// trees parses srcs with galop and returns each tree as ANTLR prints it.
func trees(t *testing.T, srcs []string) []string {
	out := make([]string, len(srcs))
	for i, src := range srcs {
		ts := ChainLex(src)
		root, err := ParseProg(ts)
		if err != nil {
			t.Fatalf("input %d: galop reports %v", i, err)
		}
		out[i] = root.ToStringTree()
	}
	return out
}

// TestInputParsesAsANTLR parses the performance gate's input with galop and
// with ANTLR's parser: the trees must be the same.
func TestInputParsesAsANTLR(t *testing.T) {
	fresh()
	srcs := input.Input(input.Files, input.Statements)
	got := trees(t, srcs)
	for i, src := range srcs {
		p := ga.NewChainParser(antlr.NewCommonTokenStream(ga.NewChainLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
		p.RemoveErrorListeners()
		if want := p.Prog().ToStringTree(nil, p); got[i] != want {
			t.Errorf("input %d: galop's tree differs from ANTLR's\n got: %.300s\nwant: %.300s", i, got[i], want)
		}
	}
}

// live counts the contexts of pool that the configurations of states reach,
// their parents included, and the stacks' contexts outer.
func live(pool *chainGalopCtxPool, states map[string]*chainGalopDFAState, outer []int32) int {
	seen := make([]bool, len(pool.kind))
	var stack []int32
	mark := func(c int32) {
		if c >= 0 && !seen[c] {
			seen[c] = true
			stack = append(stack, c)
		}
	}
	mark(0)
	for _, st := range states {
		for _, c := range st.configs {
			mark(c.ctx)
		}
	}
	for _, c := range outer {
		mark(c)
	}
	n := 0
	for len(stack) > 0 {
		c := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n++
		for i := pool.start[c]; i < pool.start[c]+pool.length[c]; i++ {
			mark(pool.parents[i])
		}
	}
	return n
}

// TestCachesKeepOnlyTheirStatesContexts parses the gate's input with empty
// caches: neither starts over, and every context in their pools is one a
// cached state or a cached stack holds. Building a state makes many more
// contexts (galop#132: 98% of an SLL DFA's pool on a Java grammar).
func TestCachesKeepOnlyTheirStatesContexts(t *testing.T) {
	fresh()
	trees(t, input.Input(input.Files, input.Statements))
	c := CachesNow()
	if c.SLLResets > 0 || c.FullResets > 0 {
		t.Errorf("the caches started over (SLL %d times, full-context %d times)", c.SLLResets, c.FullResets)
	}
	sll := chainGalopDFA.gen.Load()
	if n := live(&sll.pr.pool, sll.states, nil); n != c.SLLContexts {
		t.Errorf("the SLL DFA's states hold %d of its %d contexts", n, c.SLLContexts)
	}
	full := chainGalopFull.gen.Load()
	var outer []int32
	for _, e := range full.startList {
		outer = append(outer, e.outer)
	}
	if n := live(&full.pr.pool, full.states, outer); n != c.FullContexts {
		t.Errorf("the full-context cache's states hold %d of its %d contexts", n, c.FullContexts)
	}
	t.Logf("%+v", c)
}

// TestBoundedCachesGiveTheSameTrees bounds both caches' contexts far below
// what the input needs: they start over, no generation passes its bound by
// more than a step's contexts, and the trees stay the same.
func TestBoundedCachesGiveTheSameTrees(t *testing.T) {
	fresh()
	srcs := input.Input(input.Files, input.Statements)
	want := trees(t, srcs)
	defer func(sll, full int) {
		chainGalopDFAMaxContexts, chainGalopFullMaxContexts = sll, full
		fresh()
	}(chainGalopDFAMaxContexts, chainGalopFullMaxContexts)
	const bound = 1 << 12
	chainGalopDFAMaxContexts, chainGalopFullMaxContexts = bound, bound
	fresh()
	got := trees(t, srcs)
	for i := range srcs {
		if got[i] != want[i] {
			t.Errorf("input %d: the tree changed with bounded caches", i)
		}
	}
	c := CachesNow()
	if c.SLLResets == 0 || c.FullResets == 0 {
		t.Errorf("the bounded caches did not start over (SLL %d times, full-context %d times)", c.SLLResets, c.FullResets)
	}
	if c.SLLContexts > 2*bound || c.FullContexts > 2*bound {
		t.Errorf("a generation holds %d SLL and %d full-context contexts, bound %d", c.SLLContexts, c.FullContexts, bound)
	}
}
