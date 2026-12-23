package flow

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// errorList records the syntax errors reported to it.
type errorList struct {
	*antlr.DefaultErrorListener
	msgs []string
}

func (e *errorList) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	e.msgs = append(e.msgs, fmt.Sprintf("%d:%d %s", line, column, msg))
}

// antlrParse parses src with ANTLR's parser in LL mode, as a fresh process
// would, with a DFA of its own: the tree and every syntax error. ANTLR's
// DFA outlives a parse, so its tree for an input can depend on the parses
// before it, which galop matches only in a fresh process (see docs/DESIGN.md,
// "Reporting syntax errors as ANTLR does"); one of the mutants meets that
// once the test runs past 8,000 of them.
func antlrParse(src string) (string, []string) {
	errs := &errorList{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := NewFlowLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := NewFlowParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	atn := p.GetATN()
	dfa := make([]*antlr.DFA, len(atn.DecisionToState))
	for i, ds := range atn.DecisionToState {
		dfa[i] = antlr.NewDFA(ds, i)
	}
	p.Interpreter = antlr.NewParserATNSimulator(p, atn, dfa, antlr.NewPredictionContextCache())
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	return p.Program().ToStringTree(nil, p), errs.msgs
}

// galopParse parses src with galop's antlr flavor: the tree and every
// syntax error of Program, the first error ParseProgram returns, and the
// parse's work.
func galopParse(src string) (string, []string, string, Stats) {
	errs := &errorList{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := NewFlowGalopLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := NewFlowGalopParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	tree := p.Program().ToStringTree(nil, p)
	stats := p.stats

	lexer = NewFlowGalopLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	q := NewFlowGalopParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	q.RemoveErrorListeners()
	first := ""
	if _, err := q.ParseProgram(); err != nil {
		first = err.Error()
	}
	return tree, errs.msgs, first, stats
}

// mutant is src with a few tokens deleted, duplicated or swapped for one of
// words.
func mutant(r *rand.Rand, src string) string {
	toks := strings.Fields(src)
	words := []string{"(", ")", "{", "}", "->", "=>", ",", ":=", "=", "x", "f(", "1", "stage", "inline", "next", "."}
	for k := 1 + r.Intn(3); k > 0 && len(toks) > 1; k-- {
		i := r.Intn(len(toks))
		switch r.Intn(3) {
		case 0:
			toks = append(toks[:i], toks[i+1:]...)
		case 1:
			toks = append(toks[:i+1], toks[i:]...)
		default:
			toks[i] = words[r.Intn(len(words))]
		}
	}
	return strings.Join(toks, " ")
}

// TestGalopMatchesANTLR checks galop's antlr flavor against ANTLR's parser
// on the performance gate's input and on mutants of short programs: the
// tree, every syntax error, and the first. Every program of the gate's
// input is valid, and galop's SLL walk settles each in one pass.
func TestGalopMatchesANTLR(t *testing.T) {
	check := func(name, src string, valid bool) int {
		t.Helper()
		want, wantErrs := antlrParse(src)
		got, gotErrs, first, stats := galopParse(src)
		if got != want {
			t.Fatalf("%s: tree\n got %s\nwant %s\nsrc %s", name, got, want, src)
		}
		if strings.Join(gotErrs, "\n") != strings.Join(wantErrs, "\n") {
			t.Fatalf("%s: errors\n got %q\nwant %q\nsrc %s", name, gotErrs, wantErrs, src)
		}
		wantFirst := ""
		if len(wantErrs) > 0 {
			wantFirst = "line " + wantErrs[0]
		}
		if first != wantFirst {
			t.Fatalf("%s: first error %q, want %q\nsrc %s", name, first, wantFirst, src)
		}
		if valid && (len(wantErrs) > 0 || stats.Passes != 1) {
			t.Fatalf("%s: %d errors, %d passes; want a valid program parsed in one pass\nsrc %s", name, len(wantErrs), stats.Passes, src)
		}
		return len(wantErrs)
	}
	for i, src := range Input(Files, Items) {
		check(fmt.Sprintf("input %d", i), src, true)
	}
	r := rand.New(rand.NewSource(1))
	invalid := 0
	for i := 0; i < 3000; i++ {
		if check(fmt.Sprintf("mutant %d", i), mutant(r, Source(int64(1000+i), 3)), false) > 0 {
			invalid++
		}
	}
	t.Logf("3000 mutants, %d with syntax errors", invalid)
}

// benchmark parses the performance gate's input with parse, once per
// iteration (see the README's table for grammars with predicates):
//
//	bazel run -c opt //differential/flow:flow_test -- -test.run='^$' -test.bench=.
func benchmark(b *testing.B, parse func(string)) {
	srcs := Input(Files, Items)
	size := 0
	for _, src := range srcs {
		size += len(src)
	}
	b.SetBytes(int64(size))
	for b.Loop() {
		for _, src := range srcs {
			parse(src)
		}
	}
}

func BenchmarkGalop(b *testing.B) { benchmark(b, func(src string) { Galop(src) }) }

func BenchmarkANTLRSLLFirst(b *testing.B) { benchmark(b, func(src string) { SLLFirst(src) }) }

// BenchmarkANTLRLL times ANTLR's parser as it comes, in its default LL mode.
func BenchmarkANTLRLL(b *testing.B) {
	benchmark(b, func(src string) {
		lexer := NewFlowLexer(antlr.NewInputStream(src))
		lexer.RemoveErrorListeners()
		p := NewFlowParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
		p.RemoveErrorListeners()
		p.Program()
	})
}
