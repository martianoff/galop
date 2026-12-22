// Package attrs checks galop's antlr and native flavors against ANTLR's Go
// target on Attrs.g4, a grammar with rule arguments, return values, locals,
// @init, @after, embedded actions and attribute references: on each program,
// the actions must see what ANTLR's see, in the same order, and the parse
// must build ANTLR's tree and report ANTLR's syntax errors.
package attrs

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	aa "github.com/martianoff/galop/differential/attrs/antlr"
)

// programs are valid inputs; the test mutates them.
var programs = []string{
	`x = 1 + 2 * 3; print a, b, c; { y = (4 + 5) / 3; 7; { call a.b.c; } } call z; 12;`,
	`q = (1 + 2) * (3 + 4) / 2; print zz; { } call k.l;`,
	`a = b; { { { 1; } } } print x, y; z = ((7)) + q * 0;`,
	`pass 3 a.b; twice a, b, c q.r; pass 0 z; twice x y;`,
	``,
}

// insertions are text the test puts between tokens.
var insertions = []string{
	"=", ";", "print", ",", "{", "}", "call", ".", "(", ")", "+", "*", "/", "x", "1",
	"pass", "twice",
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
		e.trace = len(aa.Trace)
	}
	e.msgs = append(e.msgs, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

// result is what a parse of a program gave.
type result struct {
	trace  []string
	tree   string
	count  int
	errors []string
	// first is how long the trace was at the first error.
	first int
}

func antlrParse(src string) result {
	aa.Trace = nil
	p := aa.NewAttrsParser(antlr.NewCommonTokenStream(aa.NewAttrsLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	errs := &errors{}
	p.AddErrorListener(errs)
	ctx := p.Prog(5)
	return result{aa.Trace, ctx.ToStringTree(nil, p), ctx.GetCount(), errs.msgs, errs.trace}
}

func galopParse(src string) result {
	aa.Trace = nil
	p := aa.NewAttrsGalopParser(antlr.NewCommonTokenStream(aa.NewAttrsGalopLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	errs := &errors{}
	p.AddErrorListener(errs)
	ctx := p.Prog(5)
	return result{aa.Trace, ctx.ToStringTree(nil, p), ctx.GetCount(), errs.msgs, errs.trace}
}

// galopFirstError parses src with ParseProg, which stops at the first error.
func galopFirstError(src string) ([]string, string, int) {
	aa.Trace = nil
	p := aa.NewAttrsGalopParser(antlr.NewCommonTokenStream(aa.NewAttrsGalopLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	ctx, err := p.ParseProg(5)
	if err != nil {
		return aa.Trace, err.Error(), 0
	}
	return aa.Trace, "", ctx.GetCount()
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
	if got.tree != want.tree || got.count != want.count {
		t.Errorf("%s: tree\n galop %d %s\n ANTLR %d %s\n%s", name, got.count, got.tree, want.count, want.tree, src)
		ok = false
	}
	if !slices.Equal(got.errors, want.errors) {
		t.Errorf("%s: errors\n galop %q\n ANTLR %q\n%s", name, got.errors, want.errors, src)
		ok = false
	}
	// ParseProg stops at the first error, once the actions before it ran.
	trace, firstErr, count := galopFirstError(src)
	wantErr, wantTrace := "", want.trace
	if len(want.errors) > 0 {
		wantErr, wantTrace = want.errors[0], want.trace[:want.first]
	}
	if firstErr != wantErr || !slices.Equal(trace, wantTrace) || (wantErr == "" && count != want.count) {
		t.Errorf("%s: ParseProg\n galop %q %q\n ANTLR %q %q\n%s", name, firstErr, trace, wantErr, wantTrace, src)
		ok = false
	}
	return ok
}

func TestValidProgramsMatchANTLR(t *testing.T) {
	for i, src := range programs {
		check(t, fmt.Sprintf("program %d", i), src)
	}
}

func TestMutantsMatchANTLR(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	withErrors, failed := 0, 0
	for i := 0; i < 2000 && failed < 10; i++ {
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
	lexer := aa.NewAttrsLexer(antlr.NewInputStream(src))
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

// benchInput is the first program, many times over.
var benchInput = strings.Repeat(programs[0]+"\n", 500)

func benchParse(b *testing.B, parse func(antlr.TokenStream) int) {
	lexer := aa.NewAttrsLexer(antlr.NewInputStream(benchInput))
	toks := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	toks.Fill()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		toks.Seek(0)
		aa.Trace = aa.Trace[:0]
		if parse(toks) != 31*500 {
			b.Fatal("not the whole program")
		}
	}
}

func BenchmarkANTLR(b *testing.B) {
	benchParse(b, func(toks antlr.TokenStream) int {
		return aa.NewAttrsParser(toks).Prog(5).GetCount()
	})
}

func BenchmarkGalop(b *testing.B) {
	benchParse(b, func(toks antlr.TokenStream) int {
		return aa.NewAttrsGalopParser(toks).Prog(5).GetCount()
	})
}
