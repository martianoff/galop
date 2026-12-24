package preds

import (
	"flag"
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/martianoff/galop/differential/preds/flip"
)

// flipInputs is how many programs TestFlipMatchesANTLR parses, and the
// concurrent test a fifth of them on each goroutine.
var flipInputs = flag.Int("flip_inputs", 4000, "how many Flip.g4 programs to check")

// flipIDs are the identifiers the programs use: the predicates hold for
// some and fail for others ("a" takes cc's first alternative and "b" its
// third, "a" makes f's argument true and g's false, "z" takes cn's third).
var flipIDs = []string{"a", "b", "c", "z", "ab"}

// flipStmt is a random statement of Flip.g4, valid or not, with the
// predicates' values left to its identifiers.
func flipStmt(r *rand.Rand) string {
	id := func() string { return flipIDs[r.Intn(len(flipIDs))] }
	tail := ""
	if r.Intn(4) == 0 {
		tail = " e"
	}
	switch r.Intn(8) {
	case 0:
		return "c " + id() + tail + " e ;"
	case 1:
		return "h " + id() + tail + " ;"
	case 2:
		return "f " + id() + " " + id() + tail + " e ;"
	case 3:
		return "g " + id() + " " + id() + tail + " ;"
	case 4:
		return "k " + id() + tail + " e ;"
	case 5:
		return "m " + id() + tail + " ;"
	case 6:
		return "q " + id() + tail + " e ;"
	default:
		return "r " + id() + tail + " ;"
	}
}

// flipProgram is one to four statements, the predicates' values changing
// from one to the next, and now and then a token dropped, doubled or
// inserted.
func flipProgram(r *rand.Rand) string {
	stmts := make([]string, 1+r.Intn(4))
	for i := range stmts {
		stmts[i] = flipStmt(r)
	}
	toks := strings.Fields(strings.Join(stmts, " "))
	if r.Intn(6) == 0 {
		i := r.Intn(len(toks))
		switch r.Intn(3) {
		case 0:
			toks = slices.Delete(toks, i, i+1)
		case 1:
			toks = slices.Insert(toks, i, toks[i])
		default:
			toks = slices.Insert(toks, i, []string{"c", "h", "f", "e", ";", "a", "z"}[r.Intn(7)])
		}
	}
	return strings.Join(toks, " ")
}

// flipResult is a parse's syntax errors and tree, and the tokens where
// cg2's predicate ran unguarded, a bit each (on one goroutine only).
type flipResult struct {
	errors    []string
	tree      string
	unguarded uint64
}

// parseFlip parses with prog, recording where cg2's predicate runs
// unguarded.
func parseFlip(errs *flipErrors, prog func() string) flipResult {
	flip.Unguarded.Store(0)
	tree := prog()
	return flipResult{errs.msgs, tree, flip.Unguarded.Load()}
}

type flipErrors struct {
	antlr.DefaultErrorListener
	msgs []string
}

func (e *flipErrors) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	e.msgs = append(e.msgs, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

// flipANTLR parses src with ANTLR's parser and a DFA of its own, as a fresh
// process would.
func flipANTLR(src string) flipResult {
	lexer := flip.NewFlipLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	p := flip.NewFlipParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	atn := p.GetATN()
	dfa := make([]*antlr.DFA, len(atn.DecisionToState))
	for i, ds := range atn.DecisionToState {
		dfa[i] = antlr.NewDFA(ds, i)
	}
	p.Interpreter = antlr.NewParserATNSimulator(p, atn, dfa, antlr.NewPredictionContextCache())
	p.RemoveErrorListeners()
	errs := &flipErrors{}
	p.AddErrorListener(errs)
	return parseFlip(errs, func() string { return p.Prog().ToStringTree(nil, p) })
}

// flipGalop parses src with galop's antlr flavor, whose prediction caches
// the process shares.
func flipGalop(src string) flipResult {
	lexer := flip.NewFlipGalopLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	p := flip.NewFlipGalopParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	errs := &flipErrors{}
	p.AddErrorListener(errs)
	return parseFlip(errs, func() string { return p.Prog().ToStringTree(nil, p) })
}

func (a flipResult) equal(b flipResult) bool {
	return a.tree == b.tree && slices.Equal(a.errors, b.errors)
}

// TestFlipMatchesANTLR parses programs whose predicates' values change from
// statement to statement, within a program and between programs, all in
// one process, and checks each parse against ANTLR's.
func TestFlipMatchesANTLR(t *testing.T) {
	flip.FlipGalopFullReset()
	checkFlip(t, 1, *flipInputs)
	// Every decision of Flip.g4 that full-context prediction settles meets a
	// predicate, so these states are the cache keyed by predicate values.
	if states, _, _ := flip.FlipGalopFullStats(); states == 0 {
		t.Error("the full-context cache holds no state")
	}
}

// TestFlipSmallCache checks as TestFlipMatchesANTLR does with the
// full-context cache bounded to four states, so that it starts over all the
// time and predictions walking a replaced generation finish uncached, with
// the predicates' values the cache's lookup evaluated.
func TestFlipSmallCache(t *testing.T) {
	defer func(n int) { flip.FlipGalopFullMaxStates = n }(flip.FlipGalopFullMaxStates)
	flip.FlipGalopFullMaxStates = 4
	flip.FlipGalopFullReset()
	_, _, before := flip.FlipGalopFullStats()
	checkFlip(t, 3, *flipInputs/4)
	if _, _, resets := flip.FlipGalopFullStats(); resets-before < *flipInputs/40 {
		t.Errorf("the full-context cache started over %d times, want at least %d", resets-before, *flipInputs/40)
	}
	flip.FlipGalopFullReset()
}

// checkFlip checks n programs from seed against ANTLR: the tree and errors,
// and that cg2's predicate runs unguarded only where ANTLR's does.
func checkFlip(t *testing.T, seed int64, n int) {
	t.Helper()
	r := rand.New(rand.NewSource(seed))
	failed, withErrors, unguarded := 0, 0, 0
	for i := 0; i < n && failed < 10; i++ {
		src := flipProgram(r)
		want, got := flipANTLR(src), flipGalop(src)
		if !got.equal(want) {
			failed++
			t.Errorf("program %d %q:\n galop %q %s\n ANTLR %q %s", i, src, got.errors, got.tree, want.errors, want.tree)
		}
		if len(want.errors) > 0 {
			withErrors++
		}
		// ANTLR runs cg2's predicate unguarded too, where SLL prediction
		// evaluates the two predicates of a path together; galop may not at
		// a decision where ANTLR doesn't.
		if extra := got.unguarded &^ want.unguarded; extra != 0 {
			if unguarded++; unguarded <= 10 {
				t.Errorf("program %d %q: galop ran cg2's predicate unguarded at tokens %b (a bit each), ANTLR didn't", i, src, extra)
			}
		}
	}
	if failed == 0 && (withErrors < n/5 || withErrors > n*4/5) {
		t.Errorf("%d of %d programs have a syntax error, want a fifth to four fifths", withErrors, n)
	}
}

// TestFlipConcurrent parses the same programs on several goroutines at
// once, each in its own order, with the prediction caches shared and the
// predicates giving each parser its own values, and checks every parse
// against ANTLR's.
func TestFlipConcurrent(t *testing.T) {
	flip.FlipGalopFullReset()
	r := rand.New(rand.NewSource(2))
	srcs := make([]string, *flipInputs/5)
	want := make([]flipResult, len(srcs))
	for i := range srcs {
		srcs[i] = flipProgram(r)
		want[i] = flipANTLR(srcs[i])
	}
	const workers = 8
	var wg sync.WaitGroup
	var mu sync.Mutex
	var diffs []string
	for w := range workers {
		order := rand.New(rand.NewSource(int64(w))).Perm(len(srcs))
		wg.Go(func() {
			for _, i := range order {
				if got := flipGalop(srcs[i]); !got.equal(want[i]) {
					mu.Lock()
					diffs = append(diffs, fmt.Sprintf("worker %d, program %d %q:\n galop %q %s\n ANTLR %q %s", w, i, srcs[i], got.errors, got.tree, want[i].errors, want[i].tree))
					mu.Unlock()
				}
			}
		})
	}
	wg.Wait()
	for _, d := range diffs[:min(len(diffs), 10)] {
		t.Error(d)
	}
	if len(diffs) > 10 {
		t.Errorf("and %d more", len(diffs)-10)
	}
}
