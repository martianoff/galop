// Package rulenames checks galop's antlr and native flavors against ANTLR's
// Go target on Names.g4, whose rules are named like methods of the parsers'
// runtimes (Root, Errors, GetNumberOfSyntaxErrors, ...): the rules' methods
// must parse as ANTLR's do, and galop's own entry points must still reach the
// parser's tree and errors, running the grammar's actions once.
package rulenames

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	na "github.com/martianoff/galop/differential/rulenames/antlr"
	nn "github.com/martianoff/galop/differential/rulenames/native"
)

// programs are valid inputs; the test mutates them.
var programs = []string{
	`N a W b ; ( c N d ( ) ) e P f B g`,
	`( ( ( x ) ) ) W y ; N z q`,
	`a b c`,
	``,
}

// insertions are text the test puts between tokens.
var insertions = []string{"N", "W", "P", "B", ";", "(", ")", "x"}

// listener records the syntax errors a parser reports, and how long Trace
// was at the first.
type listener struct {
	antlr.DefaultErrorListener
	msgs  []string
	trace int
}

func (l *listener) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	if len(l.msgs) == 0 {
		l.trace = len(na.Trace)
	}
	l.msgs = append(l.msgs, fmt.Sprintf("line %d:%d %s", line, column, msg))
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
	na.Trace = nil
	p := na.NewNamesParser(antlr.NewCommonTokenStream(na.NewNamesLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	l := &listener{}
	p.AddErrorListener(l)
	ctx := p.Root()
	return result{na.Trace, ctx.ToStringTree(nil, p), l.msgs, l.trace}
}

// galopParse parses src with galop's antlr flavor.
func galopParse(src string) result {
	na.Trace = nil
	p := na.NewNamesGalopParser(antlr.NewCommonTokenStream(na.NewNamesGalopLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	l := &listener{}
	p.AddErrorListener(l)
	ctx := p.Root()
	return result{na.Trace, ctx.ToStringTree(nil, p), l.msgs, l.trace}
}

// nativeParse parses src with the native parser's Root method, the rule's:
// the result and the native tree, which the parser's base gives. The rule
// namesBaseParser takes the base's name, so the parser embeds it as
// NamesBaseParser_.
func nativeParse(src string) (result, string) {
	nn.Trace = nil
	p := nn.NewNamesParser(nn.NamesLex(src))
	ctx := p.Root()
	return result{nn.Trace, ctx.ToStringTree(nil, p), messages(p.NamesBaseParser_.Errors()), 0}, p.NamesBaseParser_.Root().ToStringTree()
}

func messages(errs []nn.NamesParseError) []string {
	var msgs []string
	for _, e := range errs {
		msgs = append(msgs, e.Error())
	}
	return msgs
}

// firstError is what a parse that stops at the first syntax error gave:
// the actions that ran, the error ("" for none) and the tree without one.
type firstError struct {
	trace []string
	err   string
	tree  string
}

func (f firstError) String() string { return fmt.Sprintf("%q %q %s", f.err, f.trace, f.tree) }

// wantFirst is the firstError ANTLR's parse implies: its first error, once
// the actions before it ran, or its tree.
func wantFirst(want result) firstError {
	if len(want.errors) > 0 {
		return firstError{want.trace[:want.first], want.errors[0], ""}
	}
	return firstError{want.trace, "", want.tree}
}

func galopFirst(src string) firstError {
	na.Trace = nil
	p := na.NewNamesGalopParser(antlr.NewCommonTokenStream(na.NewNamesGalopLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	ctx, err := p.ParseRoot()
	if err != nil {
		return firstError{na.Trace, err.Error(), ""}
	}
	return firstError{na.Trace, "", ctx.ToStringTree(nil, p)}
}

// nativeFirst parses src with the package's ParseRoot, which returns the
// native tree.
func nativeFirst(src string) firstError {
	nn.Trace = nil
	root, err := nn.ParseRoot(nn.NamesLex(src))
	if err != nil {
		return firstError{nn.Trace, err.Error(), ""}
	}
	return firstError{nn.Trace, "", root.ToStringTree()}
}

// check compares both flavors' parses of src with ANTLR's.
func check(t *testing.T, name, src string) bool {
	t.Helper()
	want := antlrParse(src)
	ok := true
	compare := func(what string, got result, trees ...string) {
		t.Helper()
		if !slices.Equal(got.trace, want.trace) {
			t.Errorf("%s: %s: trace\n galop %q\n ANTLR %q\n%s", name, what, got.trace, want.trace, src)
			ok = false
		}
		for _, tree := range append(trees, got.tree) {
			if tree != want.tree {
				t.Errorf("%s: %s: tree\n galop %s\n ANTLR %s\n%s", name, what, tree, want.tree, src)
				ok = false
			}
		}
		if !slices.Equal(got.errors, want.errors) {
			t.Errorf("%s: %s: errors\n galop %q\n ANTLR %q\n%s", name, what, got.errors, want.errors, src)
			ok = false
		}
	}
	compare("antlr flavor", galopParse(src))
	native, tree := nativeParse(src)
	compare("native Root", native, tree)
	// ParseRootWithRecovery runs the rule once, as ANTLR's parser does, and
	// returns the parser's tree and errors.
	nn.Trace = nil
	root, errs := nn.ParseRootWithRecovery(nn.NamesLex(src))
	compare("native ParseRootWithRecovery", result{nn.Trace, root.ToStringTree(), messages(errs), 0})
	first := wantFirst(want)
	for what, got := range map[string]firstError{"antlr flavor ParseRoot": galopFirst(src), "native ParseRoot": nativeFirst(src)} {
		if !slices.Equal(got.trace, first.trace) || got.err != first.err || got.tree != first.tree {
			t.Errorf("%s: %s\n galop %s\n ANTLR %s\n%s", name, what, got, first, src)
			ok = false
		}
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
	lexer := na.NewNamesLexer(antlr.NewInputStream(src))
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
