// Package codepass checks the first pass of galop's native Go parser on a
// grammar with code, Pass.g4, against ANTLR's Go target. A parse that wants
// the native tree alone first runs without the code, and goes on with the walk
// that runs it where it meets some: whatever the input, the tree, the errors
// and what the actions saw, in order, must be ANTLR's.
package codepass

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	pa "github.com/martianoff/galop/differential/codepass/antlr"
	pn "github.com/martianoff/galop/differential/codepass/native"
)

// result is what a parse gave: the actions' trace, the tree and the errors.
// first is the length of the trace at the first error.
type result struct {
	trace  []string
	tree   string
	errors []string
	first  int
}

func (r result) equal(o result) bool {
	return slices.Equal(r.trace, o.trace) && r.tree == o.tree && slices.Equal(r.errors, o.errors)
}

type recorder struct {
	*antlr.DefaultErrorListener
	r *result
}

func (l recorder) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	if len(l.r.errors) == 0 {
		l.r.first = len(pa.Trace)
	}
	l.r.errors = append(l.r.errors, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

// antlrParse is ANTLR's parse of src in prediction mode mode.
func antlrParse(src string, mode int) (r result) {
	pa.Trace, pa.On = nil, true
	l := recorder{antlr.NewDefaultErrorListener(), &r}
	lexer := pa.NewPassLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(l)
	p := pa.NewPassParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(l)
	p.GetInterpreter().SetPredictionMode(mode)
	r.tree = p.Prog().ToStringTree(nil, p)
	r.trace = pa.Trace
	return r
}

// recovering and strict are galop's parses for the native tree alone, which
// take a first pass; contexts is the one that returns ANTLR's contexts, which
// does not.
func recovering(src string) result {
	pn.Trace, pn.On = nil, true
	ts := pn.PassLex(src)
	root, errs := pn.ParseProgWithRecovery(ts)
	return result{pn.Trace, root.ToStringTree(), merged(ts, root.PassNodeRef, errs), 0}
}

func merged(ts *pn.PassTokens, root pn.PassNodeRef, errs []pn.PassParseError) (out []string) {
	for _, e := range pn.PassMergeErrors(ts, root, errs) {
		out = append(out, e.Error())
	}
	return out
}

func strict(src string) result {
	pn.Trace, pn.On = nil, true
	root, err := pn.ParseProg(pn.PassLex(src))
	if err != nil {
		return result{pn.Trace, "", []string{err.Error()}, 0}
	}
	return result{pn.Trace, root.ToStringTree(), nil, 0}
}

func contexts(src string) result {
	pn.Trace, pn.On = nil, true
	ts := pn.PassLex(src)
	p := pn.NewPassParser(ts)
	tree := p.Prog().ToStringTree(nil, p)
	return result{pn.Trace, tree, merged(ts, p.Root(), p.Errors()), 0}
}

func check(t *testing.T, src string) (want result) {
	t.Helper()
	want = antlrParse(src, antlr.PredictionModeLL)
	for _, way := range []struct {
		name  string
		parse func(string) result
	}{{"ParseProgWithRecovery", recovering}, {"Prog", contexts}} {
		if got := way.parse(src); !got.equal(want) {
			t.Errorf("%s of %q:\n galop %q\n   %s\n   %q\n ANTLR %q\n   %s\n   %q", way.name, src, got.trace, got.tree, got.errors, want.trace, want.tree, want.errors)
		}
	}
	if strings.Contains(strings.Join(want.errors, "\n"), "token recognition") {
		return want
	}
	first := want
	if len(want.errors) > 0 {
		first = result{want.trace[:want.first], "", want.errors[:1], 0}
	}
	if got := strict(src); !got.equal(first) {
		t.Errorf("ParseProg of %q:\n galop %q\n   %s\n   %q\n ANTLR %q\n   %s\n   %q", src, got.trace, got.tree, got.errors, first.trace, first.tree, first.errors)
	}
	return want
}

// reads is how far the parse of src, a new or a pooled parser's, had read at
// each syntax error and at its end.
func reads(src string) []int {
	pn.Trace, pn.On = nil, true
	root, errs := pn.ParseProgWithRecovery(pn.PassLex(src))
	out := []int{pn.TreeRead(root.PassNodeRef)}
	for _, e := range errs {
		out = append(out, e.Read)
	}
	return out
}

// checkReads checks that a first pass leaves ParseError.Read as it is without
// one.
func checkReads(t *testing.T, src string) {
	t.Helper()
	pn.Reset()
	with := reads(src)
	pn.Skip()
	without := reads(src)
	pn.Reset()
	if !slices.Equal(with, without) {
		t.Errorf("%q: read up to %v with a first pass, %v without", src, with, without)
	}
}

// TestReadsAhead is a syntax error before the furthest token a predicate that
// the first pass evaluates has read, and errors before and after one. In the
// last ones the walk reports an error before it evaluates the predicate, which
// the pass has, so its read mark must not outlive it.
func TestReadsAhead(t *testing.T) {
	for _, src := range []string{
		"ahead ; a a;", "ahead a a a;", "ahead a a b;", "ahead a ; a;", "row (x; ahead a a a;", "ahead a a a; row (x;",
		"row (x, y); ahead ; a a;", "ahead a a a; row (x, y); row x y; ahead a a a;", "ahead ; a a; if a a;", "ahead a a", "ahead",
		"scan [a a a a a a];", "scan [a); row x; row x;", "row x; scan [a a a; row x; row x;",
	} {
		check(t, src)
		checkReads(t, src)
	}
	if got := reads("ahead ; a a;"); len(got) < 2 || got[1] != 3 {
		t.Errorf("the first error of %q is at token 1, and the parse had read up to %v, want 3", "ahead ; a a;", got)
	}
}

// needsLL says that ANTLR's SLL mode rejects src, which its LL mode accepts.
func needsLL(src string) bool {
	return len(antlrParse(src, antlr.PredictionModeLL).errors) == 0 && len(antlrParse(src, antlr.PredictionModeSLL).errors) > 0
}

// TestRowNeedsLL is a list in a row, which SLL prediction reads one element too
// far: `(x, y) NOT IN (SELECT ...)` in PostgreSQL's grammar. The first pass
// parses it in LL mode alone; an answer of its SLL mode used after that, in a
// parse that then ran code, rejected it.
func TestRowNeedsLL(t *testing.T) {
	for _, src := range []string{
		"row (x, y);", "row (x, y) in (z);", "row (x, (y, z), f(u, v));",
		"row (x, y); on;", "on; row (x, y) in (z);", "row (x, y); must a a;",
		"row (x, y); if a a;", "row (x, y); sum a - a - a;", "row (x, y); call a;",
	} {
		if !needsLL(src) {
			t.Errorf("%q does not need LL mode", src)
		}
		check(t, src)
	}
}

// TestPredicatesAndState are the cases a first pass could get wrong one by one.
func TestPredicatesAndState(t *testing.T) {
	for _, src := range []string{
		// Actions change what a later predicate reads, in a prediction and in the parse.
		"if a a;", "off; if a a;", "off; on; if a a; off; if a a;", "must a a;", "off; must a a;", "off; must a a; on; must a a;", "off; row (x, y); must a a;",
		// A false predicate no prediction evaluates, after a statement without code.
		"row (x); off; must a a; row (x);", "at a b;", "at a a;", "set a = a;", "set b = a;", "row x; at a b; row y;",
		// Arguments and locals.
		"arg a;", "arg [[a]];", "arg ];", "call a;", "call [a];", "many a;", "many a a;", "many a a a;", "many a a b;", "many b b b a;",
		"loc a;", "loc a b a;", "loc b;", "loc a a;",
		// A predicate that only full-context prediction evaluates.
		"gap a a;", "gap a;", "gap;", "gap a a a;", "gap a a b;", "row x; gap a a; row y;",
		// Beside precedence predicates, in a left-recursive rule.
		"sum a + a;", "off; sum a + a;", "sum a * a + a * a;", "off; sum a * a + a;", "sum a + +;", "off; sum a + + + a;", "sum a - a - a * a;", "off; sum a - a + a - a;",
		"sum b;", "sum b + a;", "sum (b);", "sum (a - (a + a)) * a;",
		"", ";", "row", "row (x, );", "row (x, y", "on", "row x; row", "row x # ; must a a;", "off # ; must a a # ;",
	} {
		check(t, src)
	}
}

// TestPrograms checks random programs and mutants of them, from one to eight
// statements, most without code in some and with it in others.
func TestPrograms(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	free := []string{"row (x, y);", "row x in (y);", "row f(x, y);", "row ((x), y);", "arg a;", "arg [a];", "at a a;", "set a = a;", "row (f(x, y), z) in (u);", "ahead a a a;", "scan [a a];", "scan [a];", "scan (a a a);"}
	code := []string{"on;", "off;", "if a a;", "must a a;", "call a;", "many a a;", "loc a b;", "sum a + a * a;", "sum a - a;", "sum a + +;", "sum (a + a);", "gap a a;"}
	words := strings.Fields("row on off if must set at ahead scan gap arg call many loc sum x a b ( ) , ; + - * [ ] = in #")
	parses, valid, ll, llCode, ranCode := 0, 0, 0, 0, 0
	for i := 0; i < 8000 && !t.Failed(); i++ {
		var w []string
		for n := 1 + r.Intn(8); n > 0; n-- {
			from := free
			if r.Intn(4) == 0 && i%3 != 0 {
				from = code
			}
			w = append(w, from[r.Intn(len(from))])
		}
		src := strings.Join(w, " ")
		if i%2 == 1 {
			rs := strings.Fields(strings.NewReplacer("(", " ( ", ")", " ) ", ",", " , ", ";", " ; ", "[", " [ ", "]", " ] ").Replace(src))
			for n := 1 + r.Intn(2); n > 0; n-- {
				k := r.Intn(len(rs))
				if r.Intn(2) == 0 {
					rs[k] = words[r.Intn(len(words))]
				} else {
					rs = slices.Insert(rs, k, words[r.Intn(len(words))])
				}
			}
			src = strings.Join(rs, " ")
		}
		if i%50 == 0 {
			pn.Reset()
		}
		want := check(t, src)
		if i%4 < 2 {
			checkReads(t, src)
		}
		parses++
		if len(want.trace) > 0 {
			ranCode++
		}
		if len(want.errors) == 0 {
			valid++
			if needsLL(src) {
				ll++
				if len(want.trace) > 0 {
					llCode++
				}
			}
		}
	}
	t.Logf("%d inputs: %d valid, %d ran an action, %d valid only in LL mode, %d of those ran an action", parses, valid, ranCode, ll, llCode)
	if ll < 1000 || llCode < 300 {
		t.Errorf("only %d inputs need LL mode, %d of them with an action", ll, llCode)
	}
}

// TestSkippedPasses checks that inputs that all run code make the parser skip
// most first passes, that others bring them back, and that neither changes a
// result.
func TestSkippedPasses(t *testing.T) {
	pn.Reset()
	for i := 0; i < 100; i++ {
		check(t, "row (x, y); on;")
	}
	if !pn.Skips() {
		t.Error("the first passes are not skipped after 100 parses that ran code")
	}
	for i := 0; i < 100; i++ {
		check(t, "row (x, y);")
	}
	if pn.Skips() {
		t.Error("the first passes are still skipped after 100 parses that ran no code")
	}
}

// TestParallelParses parses on several goroutines inputs whose code only reads
// On, some of which waste the first pass.
func TestParallelParses(t *testing.T) {
	inputs := []string{"row (x, y);", "row (x, y); must a a;", "must a a; row f(x, y);", "sum a + a * a;", "row (x, ;", "must a b;", "arg [[a]]; set a = a;"}
	want := make([]result, len(inputs))
	for i, src := range inputs {
		want[i] = antlrParse(src, antlr.PredictionModeLL)
	}
	pn.Trace, pn.On = nil, true
	pn.Reset()
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 700; i++ {
				k := (i + g) % len(inputs)
				ts := pn.PassLex(inputs[k])
				root, errs := pn.ParseProgWithRecovery(ts)
				if got := merged(ts, root.PassNodeRef, errs); root.ToStringTree() != want[k].tree || !slices.Equal(got, want[k].errors) {
					t.Errorf("%q: galop %s %q, ANTLR %s %q", inputs[k], root.ToStringTree(), got, want[k].tree, want[k].errors)
					return
				}
			}
		}()
	}
	wg.Wait()
}
