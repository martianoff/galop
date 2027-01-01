// Package predparser checks galop's Go parsers, both flavors, against ANTLR's
// Go target on Ahead.g4, whose only code is predicates that use the parser. That
// its native parser compiles is half the test.
package predparser

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	aa "github.com/martianoff/galop/differential/predparser/antlr"
	an "github.com/martianoff/galop/differential/predparser/native"
)

type recorder struct {
	*antlr.DefaultErrorListener
	errors []string
}

func (r *recorder) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	r.errors = append(r.errors, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

type parser interface {
	antlr.Parser
	SetTokenStream(antlr.TokenStream)
	Prog() aa.IProgContext
}

// parse is the tree and the errors of p's parse of lexer's tokens.
func parse(lexer antlr.Lexer, p parser) (tree string, errors []string) {
	r := &recorder{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	p.RemoveErrorListeners()
	p.AddErrorListener(r)
	p.SetTokenStream(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	tree = p.Prog().ToStringTree(nil, p)
	return tree, r.errors
}

// native is the tree and the errors of the native flavor's parse of src, and the
// first error of the parse that stops there, "" without one.
func native(src string) (tree string, errors []string, first string) {
	ts := an.AheadLex(src)
	root, errs := an.ParseProgWithRecovery(ts)
	for _, e := range errs {
		errors = append(errors, e.Error())
	}
	if _, err := an.ParseProg(an.AheadLex(src)); err != nil {
		first = err.Error()
	}
	return root.ToStringTree(), errors, first
}

func TestPredicatesUseTheParser(t *testing.T) {
	words := []string{"a", "b", "c", "cc", "x", "y", "z", "w", "(", ")", ";"}
	// Every input of up to four words, then programs, half of them with a word
	// changed.
	inputs := []string{""}
	for length, from := 1, 0; length <= 4; length++ {
		shorter := inputs[from:]
		from = len(inputs)
		for _, s := range shorter {
			for _, w := range words {
				inputs = append(inputs, s+w+" ")
			}
		}
	}
	stmts := []string{"a ;", "a a a ;", "a b ;", "x c ;", "x cc cc ;", "y cc ;", "z b ;", "w ( a ) ;"}
	r := rand.New(rand.NewSource(1))
	for range 3000 {
		var w []string
		for range 1 + r.Intn(5) {
			w = append(w, strings.Fields(stmts[r.Intn(len(stmts))])...)
		}
		if r.Intn(2) == 0 {
			w[r.Intn(len(w))] = words[r.Intn(len(words))]
		}
		inputs = append(inputs, strings.Join(w, " "))
	}
	valid, failed := 0, 0
	for _, src := range inputs {
		tree, errs := parse(aa.NewAheadLexer(antlr.NewInputStream(src)), aa.NewAheadParser(nil))
		first := ""
		if len(errs) == 0 {
			valid++
		} else {
			first = errs[0]
			if strings.Contains(first, " after ") {
				failed++
			}
		}
		if got, gotErrs := parse(aa.NewAheadGalopLexer(antlr.NewInputStream(src)), aa.NewAheadGalopParser(nil)); got != tree || !slices.Equal(gotErrs, errs) {
			t.Fatalf("antlr flavor, %q:\n galop %s\n   %q\n ANTLR %s\n   %q", src, got, gotErrs, tree, errs)
		}
		if got, gotErrs, gotFirst := native(src); got != tree || !slices.Equal(gotErrs, errs) || gotFirst != first {
			t.Fatalf("native flavor, %q:\n galop %s\n   %q, first %q\n ANTLR %s\n   %q", src, got, gotErrs, gotFirst, tree, errs)
		}
	}
	if valid < 1000 || failed < 20 {
		t.Errorf("%d inputs are valid and %d fail a predicate with its own message, want at least 1000 and 20", valid, failed)
	}
}
