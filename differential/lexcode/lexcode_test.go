// Package lexcode checks galop's native flavor against ANTLR's Go target on
// LexCode.g4, a grammar with code in its lexer and its parser rules: on each
// program, the parser's actions must see what ANTLR's see, in the same
// order, with the tokens as the lexer's actions left them, and the parse
// must build ANTLR's tree and report ANTLR's syntax errors.
package lexcode

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	la "github.com/martianoff/galop/differential/lexcode/antlr"
	ln "github.com/martianoff/galop/differential/lexcode/native"
)

// programs are valid inputs; the test mutates them.
var programs = []string{
	`a = "x y"; loud "hi"; Loud 7; b = -3; c = d; e; LOUD z; f = 12;`,
	`x = "" ; y; loud -1; q = w; LOUD "a b c";`,
	``,
}

// insertions are text the test puts between tokens.
var insertions = []string{"=", ";", `"s"`, "-4", "5", "loud", "x"}

// errors records the syntax errors a parser reports, and how long Trace was
// at the first.
type errors struct {
	antlr.DefaultErrorListener
	msgs  []string
	trace int
}

func (e *errors) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	if len(e.msgs) == 0 {
		e.trace = len(la.Trace)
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

func antlrParse(src string) result {
	la.Trace = nil
	lexer := la.NewLexCodeLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	p := la.NewLexCodeParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	errs := &errors{}
	p.AddErrorListener(errs)
	ctx := p.Prog()
	return result{la.Trace, ctx.ToStringTree(nil, p), errs.msgs, errs.trace}
}

// nativeParse parses src with galop's native parser: the result and the
// native tree.
func nativeParse(src string) (result, string) {
	ln.Trace = nil
	p := ln.NewLexCodeParser(ln.LexCodeLex(src))
	ctx := p.Prog()
	var msgs []string
	for _, e := range p.Errors() {
		msgs = append(msgs, e.Error())
	}
	return result{ln.Trace, ctx.ToStringTree(nil, p), msgs, 0}, p.Root().ToStringTree()
}

// check compares the native parser's parses of src with ANTLR's.
func check(t *testing.T, name, src string) bool {
	t.Helper()
	want := antlrParse(src)
	got, tree := nativeParse(src)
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
	// ParseProg stops at the first error, once the actions before it ran.
	ln.Trace = nil
	_, err := ln.NewLexCodeParser(ln.LexCodeLex(src)).ParseProg()
	firstErr := ""
	if err != nil {
		firstErr = err.Error()
	}
	wantErr, wantTrace := "", want.trace
	if len(want.errors) > 0 {
		wantErr, wantTrace = want.errors[0], want.trace[:want.first]
	}
	if firstErr != wantErr || !slices.Equal(ln.Trace, wantTrace) {
		t.Errorf("%s: ParseProg\n native %q %q\n ANTLR  %q %q\n%s", name, firstErr, ln.Trace, wantErr, wantTrace, src)
		ok = false
	}
	return ok
}

func TestProgramsMatchANTLR(t *testing.T) {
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
	lexer := la.NewLexCodeLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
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
