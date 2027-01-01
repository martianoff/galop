// Package gosets pins two faults of ANTLR 4.13.1's Go runtime in the token sets it
// recovers from syntax errors with and reports as expected, and galop's answers on the
// same inputs, which are those of ANTLR's Java runtime (see "Known exceptions: token
// sets in ANTLR's Go runtime" in docs/DESIGN.md). If a later release of the runtime
// fixes one, its answer here becomes galop's.
package gosets

import (
	"fmt"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	ga "github.com/martianoff/galop/differential/gosets/antlr"
	gn "github.com/martianoff/galop/differential/gosets/native"
)

type recorder struct {
	*antlr.DefaultErrorListener
	errs []string
}

func (r *recorder) SyntaxError(_ antlr.Recognizer, _ any, line, col int, msg string, _ antlr.RecognitionException) {
	r.errs = append(r.errs, fmt.Sprintf("line %d:%d %s", line, col, msg))
}

type parser interface {
	antlr.Parser
	One() ga.IOneContext
	Two() ga.ITwoContext
	Near() ga.INearContext
	Edge() ga.IEdgeContext
	List() ga.IListContext
}

// answer is a parse's tree and errors, a line each.
func answer(tree string, errs []string) string {
	return strings.Join(append([]string{tree}, errs...), "\n")
}

func withANTLR(rule, src string, make func(antlr.TokenStream) parser) string {
	p := make(antlr.NewCommonTokenStream(ga.NewGoSetsLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	r := &recorder{}
	p.RemoveErrorListeners()
	p.AddErrorListener(r)
	tree := map[string]func() antlr.ParserRuleContext{
		"one":  func() antlr.ParserRuleContext { return p.One() },
		"two":  func() antlr.ParserRuleContext { return p.Two() },
		"near": func() antlr.ParserRuleContext { return p.Near() },
		"edge": func() antlr.ParserRuleContext { return p.Edge() },
		"list": func() antlr.ParserRuleContext { return p.List() },
	}[rule]()
	return answer(tree.ToStringTree(nil, p), r.errs)
}

func native[N interface{ ToStringTree() string }](parse func(*gn.GoSetsTokens) (N, []gn.GoSetsParseError)) func(string) string {
	return func(src string) string {
		root, errs := parse(gn.GoSetsLex(src))
		var got []string
		for _, e := range errs {
			got = append(got, e.Error())
		}
		return answer(root.ToStringTree(), got)
	}
}

var natives = map[string]func(string) string{
	"one":  native(gn.ParseOneWithRecovery),
	"two":  native(gn.ParseTwoWithRecovery),
	"near": native(gn.ParseNearWithRecovery),
	"edge": native(gn.ParseEdgeWithRecovery),
	"list": native(gn.ParseListWithRecovery),
}

func TestTokenSets(t *testing.T) {
	const names = "'a', 'b', 'c', 'd', 'e', 'f', 'g'"
	for _, c := range []struct{ rule, src, antlr, galop string }{
		// The excluded token counts as one that can follow name, so recovery in name
		// stops before it, where the error is at it.
		{"one", "( id", "(one name ( id)\nline 1:0 mismatched input '(' expecting 'use'", "(one (name () id <EOF>)\nline 1:0 mismatched input '(' expecting 'use'"},
		{"two", "( id", "(two name ( id)\nline 1:0 mismatched input '(' expecting 'use'", "(two (name () id <EOF>)\nline 1:0 mismatched input '(' expecting 'use'"},
		{"two", ". id", "(two name . id)\nline 1:0 mismatched input '.' expecting 'use'", "(two (name .) id <EOF>)\nline 1:0 mismatched input '.' expecting 'use'"},
		// The error is at the excluded token.
		{"two", "use id ( id", "(two (name use id) ( id)\nline 1:7 mismatched input '(' expecting <EOF>", "(two (name use id) ( id <EOF>)\nline 1:7 extraneous input '(' expecting {<EOF>, " + names + ", 'x', 'y', 'use', ')', 'id', WS}"},
		// Sets it gets right.
		{"near", "x id", "(near (name x) id <EOF>)\nline 1:0 mismatched input 'x' expecting 'use'", ""},
		{"edge", "a id", "(edge (name a) id <EOF>)\nline 1:0 mismatched input 'a' expecting 'use'", ""},
		// A token named twice.
		{"list", "x", "(list x)\nline 1:0 mismatched input 'x' expecting {" + names + ", 'f'}", "(list x)\nline 1:0 mismatched input 'x' expecting {" + names + "}"},
	} {
		if c.galop == "" {
			c.galop = c.antlr
		}
		if got := withANTLR(c.rule, c.src, func(s antlr.TokenStream) parser { return ga.NewGoSetsParser(s) }); got != c.antlr {
			t.Errorf("%s, %q: ANTLR's answer is now\n%s\nit was\n%s", c.rule, c.src, got, c.antlr)
		}
		if got := withANTLR(c.rule, c.src, func(s antlr.TokenStream) parser { return ga.NewGoSetsGalopParser(s) }); got != c.galop {
			t.Errorf("%s, %q, antlr flavor:\n%s\nwant\n%s", c.rule, c.src, got, c.galop)
		}
		if got := natives[c.rule](c.src); got != c.galop {
			t.Errorf("%s, %q, native flavor:\n%s\nwant\n%s", c.rule, c.src, got, c.galop)
		}
	}
}
