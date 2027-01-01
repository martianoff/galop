// Package predpaths checks that both flavors of galop's Go parser collect the
// semantic predicates ANTLR's prediction collects where paths past an action
// and paths without one leave a rule at the same place, on Paths.g4, against
// ANTLR's Go target.
package predpaths

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	pa "github.com/martianoff/galop/differential/predpaths/antlr"
	pn "github.com/martianoff/galop/differential/predpaths/native"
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
	Prog() pa.IProgContext
}

// parse is what the actions ran, the tree and the syntax errors of a parse of
// src with the parser make makes.
func parse(src string, make func(antlr.TokenStream) parser) string {
	pa.Trace, pa.On = nil, true
	r := &recorder{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	p := make(antlr.NewCommonTokenStream(pa.NewPathsLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(r)
	tree := p.Prog().ToStringTree(nil, p)
	return fmt.Sprintf("%q\n %s\n %q", pa.Trace, tree, r.errors)
}

func antlrParse(src string) string {
	return parse(src, func(s antlr.TokenStream) parser { return pa.NewPathsParser(s) })
}

func flavorParse(src string) string {
	return parse(src, func(s antlr.TokenStream) parser { return pa.NewPathsGalopParser(s) })
}

func nativeParse(src string) string {
	pn.Trace, pn.On = nil, true
	root, errs := pn.ParseProgWithRecovery(pn.PathsLex(src))
	var msgs []string
	for _, e := range errs {
		msgs = append(msgs, e.Error())
	}
	return fmt.Sprintf("%q\n %s\n %q", pn.Trace, root.ToStringTree(), msgs)
}

func check(t *testing.T, src string) string {
	t.Helper()
	want := antlrParse(src)
	if got := nativeParse(src); got != want {
		t.Errorf("native flavor, %q:\n galop %s\n ANTLR %s", src, got, want)
	}
	if got := flavorParse(src); got != want {
		t.Errorf("antlr flavor, %q:\n galop %s\n ANTLR %s", src, got, want)
	}
	return want
}

// TestFirstPathOut checks the two orders on their own: with On false,
// prediction in late has only the path whose predicate fails, and in early
// only the one past the action, so the parse goes on and meets the predicate.
// In inner, where the paths meet before a call, not at the end of a rule, it has
// both.
func TestFirstPathOut(t *testing.T) {
	for src, says := range map[string]string{
		"off; plain a !;": "no viable alternative",
		"off; late a !;":  "no viable alternative",
		"off; early a !;": "failed predicate",
		"off; in a !;":    "failed predicate",
		"held a b;":       "failed predicate",
	} {
		if want := check(t, src); !strings.Contains(want, says) {
			t.Errorf("ANTLR's parse of %q does not say %q:\n %s", src, says, want)
		}
	}
	for _, src := range []string{"late a !;", "early a !;", "late a b ?;", "off; early ?;", "in a !;", "in a ?;", "off; in a ?;", "off; late ?;",
		"off; sum a !;", "off; sum a * b !;", "off; sum (a) !;", "sum a * b + c !;", "off; sum a + b * c ?;", "off; mul a !;", "off; mul a * b !;", "off; mul a + b !;"} {
		check(t, src)
	}
}

// TestMutants checks random programs and mutants of them.
func TestMutants(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	stmts := []string{"on ;", "off ;", "plain a b ! ;", "late a ! ;", "early a b ! ;", "late a ? ;", "early ? ;", "sum a * b + c ! ;", "sum ( a + b ) * c ? ;", "mul a + b * c ! ;", "mul a * b ! ;", "held a b ;", "in a ! ;", "in a ? ;"}
	words := strings.Fields("on off plain late early in sum mul held a b * + ( ) ! ? ; ;")
	failed := 0
	for i := 0; i < 6000 && !t.Failed(); i++ {
		var w []string
		for n := 1 + r.Intn(5); n > 0; n-- {
			w = append(w, strings.Fields(stmts[r.Intn(len(stmts))])...)
		}
		for n := r.Intn(3); n > 0; n-- {
			if k := r.Intn(len(w)); r.Intn(2) == 0 {
				w[k] = words[r.Intn(len(words))]
			} else {
				w = slices.Insert(w, k, words[r.Intn(len(words))])
			}
		}
		if strings.Contains(check(t, strings.Join(w, " ")), "failed predicate") {
			failed++
		}
	}
	if failed < 100 {
		t.Errorf("only %d inputs have a failed predicate", failed)
	}
}
