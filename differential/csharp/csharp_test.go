// Package csharp checks galop's Go antlr flavor against ANTLR's Go target on
// grammars-v4's C# grammar (csharp/v8-spec), whose parser rules call its
// superclass in predicates and actions. Both parsers read ANTLR's lexer's
// tokens. On each example and on mutants of them, galop's parser must build
// ANTLR's tree and report ANTLR's syntax errors.
//
// ANTLR's Go runtime orders a combined predicate's operands by map iteration,
// so with some grammars the same input gets different results from run to run
// (see docs/DESIGN.md, "Semantic predicates"). On this grammar it gives one
// result, so the test compares with it exactly.
package csharp

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/martianoff/galop/differential/corpus"
	cs "github.com/martianoff/galop/differential/csharp/parser"
)

// mutants is how many mutated examples the test parses.
var mutants = flag.Int("mutants", 150, "how many mutants to check")

// examples reads the example programs the test's arguments name.
func examples(t *testing.T) map[string]string {
	t.Helper()
	srcs := map[string]string{}
	for _, p := range flag.Args() {
		b, err := os.ReadFile(corpus.Locate(p))
		if err != nil {
			t.Fatal(err)
		}
		srcs[filepath.Base(p)] = string(b)
	}
	if len(srcs) < 20 {
		t.Fatalf("%d examples, want at least 20", len(srcs))
	}
	return srcs
}

// insertions are text the test puts between tokens.
var insertions = []string{";", ",", "(", ")", "{", "}", "[", "]", "<", ">", "=", "=>", "?", ".", "x", "int", "var", "new", "class", "return", "$\"a{b}\"", "@\"s\""}

type errors struct {
	antlr.DefaultErrorListener
	msgs []string
}

func (e *errors) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	e.msgs = append(e.msgs, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

// result is what a parse gave: the syntax errors and the tree.
type result struct {
	errors []string
	tree   string
}

func tokens(src string) *antlr.CommonTokenStream {
	lexer := cs.NewCSharpLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	return antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
}

// antlrParse parses src with ANTLR's parser and a DFA of its own, as a fresh
// process would.
func antlrParse(src string) result {
	p := cs.NewCSharpParser(tokens(src))
	atn := p.GetATN()
	dfa := make([]*antlr.DFA, len(atn.DecisionToState))
	for i, ds := range atn.DecisionToState {
		dfa[i] = antlr.NewDFA(ds, i)
	}
	p.Interpreter = antlr.NewParserATNSimulator(p, atn, dfa, antlr.NewPredictionContextCache())
	p.RemoveErrorListeners()
	errs := &errors{}
	p.AddErrorListener(errs)
	return result{errs.msgs, p.Prog().ToStringTree(nil, p)}
}

func galopParse(src string) result {
	p := cs.NewCSharpGalopParser(tokens(src))
	p.RemoveErrorListeners()
	errs := &errors{}
	p.AddErrorListener(errs)
	return result{errs.msgs, p.Prog().ToStringTree(nil, p)}
}

// check compares galop's parse of src with ANTLR's; it reports whether they
// agree and whether ANTLR reported an error.
func check(t *testing.T, name, src string) (ok, failed bool) {
	t.Helper()
	want, got := antlrParse(src), galopParse(src)
	ok = true
	if !slices.Equal(got.errors, want.errors) {
		t.Errorf("%s: errors\n galop %q\n ANTLR %q", name, got.errors, want.errors)
		ok = false
	}
	if got.tree != want.tree {
		t.Errorf("%s: tree\n galop %s\n ANTLR %s", name, got.tree, want.tree)
		ok = false
	}
	return ok, len(want.errors) > 0
}

func TestExamplesMatchANTLR(t *testing.T) {
	for name, src := range examples(t) {
		check(t, name, src)
	}
}

func TestMutantsMatchANTLR(t *testing.T) {
	srcs := examples(t)
	names := make([]string, 0, len(srcs))
	for name := range srcs {
		names = append(names, name)
	}
	slices.Sort(names)
	r := rand.New(rand.NewSource(1))
	withErrors, failed := 0, 0
	for i := 0; i < *mutants && failed < 10; i++ {
		name := names[r.Intn(len(names))]
		src := srcs[name]
		for k := r.Intn(3); k >= 0; k-- {
			src = mutate(r, src)
		}
		ok, hasErrors := check(t, fmt.Sprintf("mutant %d of %s\n%s", i, name, src), src)
		if !ok {
			failed++
		}
		if hasErrors {
			withErrors++
		}
	}
	if failed == 0 && withErrors < *mutants/2 {
		t.Errorf("only %d of %d mutants have a syntax error, want at least half", withErrors, *mutants)
	}
}

// mutate drops, doubles or inserts text at a random token of src. Token
// positions count code points, so it cuts src as runes.
func mutate(r *rand.Rand, src string) string {
	ts := tokens(src)
	ts.Fill()
	var toks []antlr.Token
	for _, tok := range ts.GetAllTokens() {
		if tok.GetTokenType() != antlr.TokenEOF && tok.GetChannel() == antlr.TokenDefaultChannel {
			toks = append(toks, tok)
		}
	}
	if len(toks) == 0 {
		return insertions[r.Intn(len(insertions))]
	}
	runes := []rune(src)
	tok := toks[r.Intn(len(toks))]
	start, stop := tok.GetStart(), tok.GetStop()+1
	if start < 0 || stop > len(runes) || start >= stop {
		return src
	}
	before, text, after := string(runes[:start]), string(runes[start:stop]), string(runes[stop:])
	switch r.Intn(3) {
	case 0:
		return before + after
	case 1:
		return before + text + " " + text + after
	default:
		return before + strings.TrimSpace(insertions[r.Intn(len(insertions))]) + " " + text + after
	}
}
