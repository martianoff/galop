// Package preds checks galop's antlr and native flavors against ANTLR's Go
// target on Preds.g4, a grammar whose semantic predicates decide alternatives
// and fail with their own messages: on each program, the actions must see
// what ANTLR's see, in the same order, and the parse must build ANTLR's tree
// and report ANTLR's syntax errors.
package preds

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	pa "github.com/martianoff/galop/differential/preds/antlr"
)

// programs are inputs whose parses take the predicates' every way; the
// test mutates them.
var programs = []string{
	`kw go; go 1; go; x; go + 2; x + y * 3; plus; x + y; a z; plus; a z; x.y; x . y; x. y z;`,
	`n 3; n 1; m 4; m 5; w a b stop 1 c; w stop; w a 1 2 b; g k 1; g 1 k; g k k 2;`,
	`p a, b; p a, b c; plus; p a, b c; p a; if x y; else z; { kw q; q (1); q; } q 2;`,
	`kw x; x; x x; plus; x + 1 + 2; ((a)) * b / c + d; if (a) { w s t; } else n 9;`,
	`g a b 1; g 1 2 3; w 1 stop; m 10; n 2; a b; p x, y, z w;`,
	`c k; d k e; c k e; plus; d k e; c k e; c k; d k e e;`,
	`c3 k; d4 k e; c3 k e; d4 k e e; c3 e; d4 e e; plus; c3 k e;`,
	`d6 b x e ; c5 b x ; d6 b x e e ; c5 b x e ;`,
	`a * b * c + d; plus; e * (f + g) / h;`,
	`h7 a b; h7 a; x;`,
	``,
}

// insertions are text the test puts between tokens.
var insertions = []string{
	"kw", "plus", ";", "if", "else", "{", "}", "n", "m", "w", "g", "a", "p", ".",
	",", "(", ")", "+", "*", "/", "x", "stop", "go", "1", "4", "c", "d", "e",
	"c3", "d4", "c5", "d6", "h7",
}

// errors records the syntax errors a parser reports, and how long Trace was
// at the first.
type errors struct {
	antlr.DefaultErrorListener
	msgs  []string
	trace int
}

func (e *errors) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	if len(e.msgs) == 0 {
		e.trace = len(pa.Trace)
	}
	e.msgs = append(e.msgs, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

// result is what a parse of a program gave.
type result struct {
	trace  []string
	tree   string
	errors []string
	// first is how long the trace was at the first error.
	first int
}

// reset clears what the grammar's actions keep between statements.
func reset() {
	pa.Trace = nil
	pa.Keywords = map[string]bool{}
	pa.Plus = true
}

func antlrParse(src string) result {
	reset()
	p := pa.NewPredsParser(antlr.NewCommonTokenStream(pa.NewPredsLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	errs := &errors{}
	p.AddErrorListener(errs)
	ctx := p.Prog()
	return result{pa.Trace, ctx.ToStringTree(nil, p), errs.msgs, errs.trace}
}

func galopParse(src string) result {
	reset()
	p := pa.NewPredsGalopParser(antlr.NewCommonTokenStream(pa.NewPredsGalopLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	errs := &errors{}
	p.AddErrorListener(errs)
	ctx := p.Prog()
	return result{pa.Trace, ctx.ToStringTree(nil, p), errs.msgs, errs.trace}
}

// galopFirstError parses src with ParseProg, which stops at the first error.
func galopFirstError(src string) ([]string, string) {
	reset()
	p := pa.NewPredsGalopParser(antlr.NewCommonTokenStream(pa.NewPredsGalopLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	if _, err := p.ParseProg(); err != nil {
		return pa.Trace, err.Error()
	}
	return pa.Trace, ""
}

// check compares galop's parses of src with ANTLR's.
func check(t *testing.T, name, src string) bool {
	t.Helper()
	want := antlrParse(src)
	got := galopParse(src)
	ok := true
	if !slices.Equal(got.trace, want.trace) {
		t.Errorf("%s: trace\n galop %q\n ANTLR %q\n%s", name, got.trace, want.trace, src)
		ok = false
	}
	if got.tree != want.tree {
		t.Errorf("%s: tree\n galop %s\n ANTLR %s\n%s", name, got.tree, want.tree, src)
		ok = false
	}
	if !slices.Equal(got.errors, want.errors) {
		t.Errorf("%s: errors\n galop %q\n ANTLR %q\n%s", name, got.errors, want.errors, src)
		ok = false
	}
	// ParseProg stops at the first error, once the actions before it ran.
	trace, firstErr := galopFirstError(src)
	wantErr, wantTrace := "", want.trace
	if len(want.errors) > 0 {
		wantErr, wantTrace = want.errors[0], want.trace[:want.first]
	}
	if firstErr != wantErr || !slices.Equal(trace, wantTrace) {
		t.Errorf("%s: ParseProg\n galop %q %q\n ANTLR %q %q\n%s", name, firstErr, trace, wantErr, wantTrace, src)
		ok = false
	}
	return ok
}

func TestProgramsMatchANTLR(t *testing.T) {
	for i, src := range programs {
		check(t, fmt.Sprintf("program %d", i), src)
	}
}

// decideCases are programs whose parse turns on a predicate.
var decideCases = []string{
	// Cmd or ExprStmt, by the keywords declared so far.
	`go 1;`, `kw go; go 1;`, `kw go; go;`, `kw go; go + 1;`,
	// A failed predicate with a fail option, a string or code.
	`n 1;`, `n 3;`, `m 3;`, `m 2;`,
	// A predicate in a called rule, and a context-dependent one.
	`g k k;`, `g k 1 k;`, `g 1 k;`,
	// A predicate past an action is not one prediction evaluates.
	`plus; a z;`,
	// A predicate after the decision's first token.
	`x.y;`, `x. y;`, `x. y z;`,
	// A predicate in a loop, and one in a left-recursive rule.
	`w a stop;`, `w stop;`, `plus; x + y;`, `plus; x * y;`,
	// A predicate past a rule's end, in the caller's follow.
	`p a, b;`, `p a, b c;`, `plus; p a, b c;`,
	// A predicate full-context prediction evaluates.
	`c k;`, `d k e;`, `c k e;`, `plus; d k e;`, `plus; c k e;`, `plus; d k e e;`,
}

// TestPredicatesDecide checks decideCases, each against what ANTLR gives.
func TestPredicatesDecide(t *testing.T) {
	for i, src := range decideCases {
		check(t, fmt.Sprintf("case %d", i), src)
	}
}

func TestMutantsMatchANTLR(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	withErrors, failed := 0, 0
	for i := 0; i < 3000 && failed < 10; i++ {
		src := programs[r.Intn(len(programs)-1)]
		for k := r.Intn(3); k >= 0; k-- {
			src = mutate(r, src)
		}
		if !check(t, fmt.Sprintf("mutant %d", i), src) {
			failed++
		}
		if len(antlrParse(src).errors) > 0 {
			withErrors++
		}
	}
	if failed == 0 && withErrors < 1000 {
		t.Errorf("only %d mutants have a syntax error, want at least 1000", withErrors)
	}
}

// mutate drops, doubles or inserts text at a random token of src.
func mutate(r *rand.Rand, src string) string {
	lexer := pa.NewPredsLexer(antlr.NewInputStream(src))
	var toks []antlr.Token
	for t := lexer.NextToken(); t.GetTokenType() != antlr.TokenEOF; t = lexer.NextToken() {
		toks = append(toks, t)
	}
	if len(toks) == 0 {
		return insertions[r.Intn(len(insertions))]
	}
	tok := toks[r.Intn(len(toks))]
	start, stop := tok.GetStart(), tok.GetStop()+1
	switch r.Intn(3) {
	case 0:
		return src[:start] + src[stop:]
	case 1:
		return src[:stop] + " " + src[start:]
	default:
		return src[:start] + strings.TrimSpace(insertions[r.Intn(len(insertions))]) + " " + src[start:]
	}
}

// benchInput is the first two programs, many times over.
var benchInput = strings.Repeat(programs[0]+"\n"+programs[3]+"\n", 300)

func benchParse(b *testing.B, parse func(antlr.TokenStream)) {
	lexer := pa.NewPredsLexer(antlr.NewInputStream(benchInput))
	toks := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	toks.Fill()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		toks.Seek(0)
		reset()
		parse(toks)
	}
}

func BenchmarkANTLR(b *testing.B) {
	benchParse(b, func(toks antlr.TokenStream) {
		p := pa.NewPredsParser(toks)
		p.RemoveErrorListeners()
		p.Prog()
	})
}

func BenchmarkGalop(b *testing.B) {
	benchParse(b, func(toks antlr.TokenStream) {
		p := pa.NewPredsGalopParser(toks)
		p.RemoveErrorListeners()
		p.Prog()
	})
}
