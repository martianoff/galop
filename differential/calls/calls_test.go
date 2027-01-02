// Package calls checks a program's second and later calls of rule methods on
// one parser.
package calls

import (
	"fmt"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	gen "github.com/martianoff/galop/differential/calls/antlr"
)

// parser is what ANTLR's parser and galop's antlr flavor have in common.
type parser interface {
	antlr.Parser
	Stat() gen.IStatContext
	List() gen.IListContext
	SetErrorHandler(antlr.ErrorStrategy)
	SetTokenStream(antlr.TokenStream)
}

type errors struct {
	*antlr.DefaultErrorListener
	strings.Builder
}

func (e *errors) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	fmt.Fprintf(e, "%d:%d %s; ", line, column, msg)
}

func tokens(text string) antlr.TokenStream {
	return antlr.NewCommonTokenStream(gen.NewCallsLexer(antlr.NewInputStream(text)), antlr.TokenDefaultChannel)
}

// between is what the program does after call i.
var between = map[string]func(p parser, i int, text string, first, other antlr.ErrorStrategy){
	"nothing":    func(parser, int, string, antlr.ErrorStrategy, antlr.ErrorStrategy) {},
	"list":       func(parser, int, string, antlr.ErrorStrategy, antlr.ErrorStrategy) {},
	"new stream": func(p parser, _ int, text string, _, _ antlr.ErrorStrategy) { p.SetTokenStream(tokens(text)) },
	"new strategy": func(p parser, _ int, _ string, _, _ antlr.ErrorStrategy) {
		p.SetErrorHandler(antlr.NewDefaultErrorStrategy())
	},
	"two strategies in turn": func(p parser, i int, _ string, first, other antlr.ErrorStrategy) {
		if i%2 == 0 {
			p.SetErrorHandler(other)
		} else {
			p.SetErrorHandler(first)
		}
	},
}

// run calls three rule methods and returns each one's errors and tree. For
// "list" the second is list, else all are stat.
func run(p parser, name, text string) string {
	e := &errors{}
	p.RemoveErrorListeners()
	p.AddErrorListener(e)
	first, other := p.GetErrorHandler(), antlr.ErrorStrategy(antlr.NewDefaultErrorStrategy())
	for i := 0; i < 3; i++ {
		var tree antlr.ParserRuleContext
		if name == "list" && i == 1 {
			tree = p.List()
		} else {
			tree = p.Stat()
		}
		e.WriteString(tree.ToStringTree(nil, p) + " | ")
		between[name](p, i, text, first, other)
	}
	return e.String()
}

// TestNewStrategyForEachCall checks a program that sets a new error strategy for
// every call: the errors and trees are ANTLR's, and the parser does not grow.
func TestNewStrategyForEachCall(t *testing.T) {
	const text = "b)b"
	want, got := gen.NewCallsParser(tokens(text)), gen.NewCallsGalopParser(tokens(text))
	call := func(p parser) string {
		e := &errors{}
		p.RemoveErrorListeners()
		p.AddErrorListener(e)
		p.SetErrorHandler(antlr.NewDefaultErrorStrategy())
		e.WriteString(p.Stat().ToStringTree(nil, p))
		return e.String()
	}
	for i := 0; i < 10000; i++ {
		if w, g := call(want), call(got); g != w {
			t.Fatalf("call %d:\n got %s\nwant %s", i, g, w)
		}
		if n := gen.Kept(got); n > gen.MaxKept {
			t.Fatalf("call %d: the parser keeps the state of %d strategies", i, n)
		}
	}
	if n := gen.Kept(got); n != gen.MaxKept {
		t.Errorf("the parser keeps the state of %d strategies, want %d: does the input still fail?", n, gen.MaxKept)
	}
}

// inputs are all the inputs of up to n tokens.
func inputs(n int) []string {
	all := []string{""}
	for from := 0; n > 0; n-- {
		to := len(all)
		for _, s := range all[from:to] {
			for _, t := range []string{"a", "b", "c", "(", ")"} {
				all = append(all, s+t)
			}
		}
		from = to
	}
	return all
}

func TestCalls(t *testing.T) {
	for name := range between {
		t.Run(name, func(t *testing.T) {
			failed := 0
			for _, text := range inputs(5) {
				want := run(gen.NewCallsParser(tokens(text)), name, text)
				got := run(gen.NewCallsGalopParser(tokens(text)), name, text)
				if got != want {
					if failed++; failed <= 5 {
						t.Errorf("%q:\n got %s\nwant %s", text, got, want)
					}
				}
			}
			if failed > 0 {
				t.Errorf("%d inputs differ", failed)
			}
		})
	}
}
