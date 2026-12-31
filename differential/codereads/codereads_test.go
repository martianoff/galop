// Package codereads checks galop's Go parsers, both flavors, on a grammar whose code
// reads tokens ahead of the parse, Reads.g4, against ANTLR's Go target.
// ANTLR's token stream lexes as it is read, by code too, so the lexer's errors
// come out before the syntax errors reported after the code read past them.
package codereads

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	ra "github.com/martianoff/galop/differential/codereads/antlr"
	rn "github.com/martianoff/galop/differential/codereads/native"
)

type recorder struct {
	*antlr.DefaultErrorListener
	errors []string
}

func (r *recorder) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	r.errors = append(r.errors, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

// antlrParse is the actions' trace, the tree and the lexer's and parser's
// errors, in order, of ANTLR's parse of src.
func antlrParse(src string) (trace []string, tree string, errors []string) {
	return parse(ra.NewReadsLexer(antlr.NewInputStream(src)), func(s antlr.TokenStream) parser { return ra.NewReadsParser(s) })
}

// flavorParse is antlrParse with galop's antlr flavor.
func flavorParse(src string) (trace []string, tree string, errors []string) {
	return parse(ra.NewReadsGalopLexer(antlr.NewInputStream(src)), func(s antlr.TokenStream) parser { return ra.NewReadsGalopParser(s) })
}

type parser interface {
	antlr.Parser
	Prog() ra.IProgContext
}

func parse(lexer antlr.Lexer, make func(antlr.TokenStream) parser) (trace []string, tree string, errors []string) {
	ra.Trace = nil
	r := &recorder{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(r)
	p := make(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(r)
	t := p.Prog().ToStringTree(nil, p)
	return ra.Trace, t, r.errors
}

// nativeParse is antlrParse with galop's native flavor.
func nativeParse(src string) (trace []string, tree string, errors []string) {
	rn.Trace = nil
	ts := rn.ReadsLex(src)
	root, errs := rn.ParseProgWithRecovery(ts)
	for _, e := range rn.ReadsMergeErrors(ts, root.ReadsNodeRef, errs) {
		errors = append(errors, e.Error())
	}
	return rn.Trace, root.ToStringTree(), errors
}

// TestCodeReadsAhead checks the statements one by one, with an invalid
// character between the tokens the code reads and a syntax error before it,
// and mutants of programs of them.
func TestCodeReadsAhead(t *testing.T) {
	inputs := []string{
		"p a b ;", "l a b ;", "t a b ;", "h a b ;",
		"p ; # b", "p a # a", "p ; ; # b", "l ; ; # b", "l b # b ;", "t ; ; # ;", "t ; # b ;", "h ; # b", "h # ; b",
	}
	r := rand.New(rand.NewSource(1))
	words := strings.Fields("p l t h a b ; # a b ;")
	for i := 0; i < 5000; i++ {
		w := strings.Fields("p a b ; l a b ; t a b ; h a b ; p b ;")
		from := 4 * r.Intn(4)
		w = slices.Clone(w[from:])
		for k := 1 + r.Intn(3); k > 0; k-- {
			at := r.Intn(len(w))
			if r.Intn(2) == 0 {
				w[at] = words[r.Intn(len(words))]
			} else {
				w = slices.Insert(w, at, words[r.Intn(len(words))])
			}
		}
		inputs = append(inputs, strings.Join(w, " "))
	}
	mixed := 0
	for _, src := range inputs {
		trace, tree, errs := antlrParse(src)
		for name, galop := range map[string]func(string) ([]string, string, []string){"native": nativeParse, "antlr": flavorParse} {
			gotTrace, gotTree, got := galop(src)
			if !slices.Equal(gotTrace, trace) || gotTree != tree || !slices.Equal(got, errs) {
				t.Fatalf("%s flavor, %q:\n galop %q %s\n   %q\n ANTLR %q %s\n   %q", name, src, gotTrace, gotTree, got, trace, tree, errs)
			}
		}
		if n := len(errs); n > 1 && strings.Contains(strings.Join(errs, "\n"), "token recognition") {
			mixed++
		}
	}
	if mixed < 500 {
		t.Errorf("only %d inputs have a lexer error among other errors", mixed)
	}
}
