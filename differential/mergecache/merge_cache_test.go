// Package mergecache pins the one place where ANTLR parses valid input in two
// ways: what its cache of merged contexts does to the first parse in a process
// (see MergeCache.g4).
package mergecache

import (
	"testing"

	"github.com/antlr4-go/antlr/v4"

	ma "github.com/martianoff/galop/differential/mergecache/antlr"
	mn "github.com/martianoff/galop/differential/mergecache/native"
)

// failed is the answer of a parse that reports a syntax error.
const failed = "error"

var cases = []struct {
	rule, src string
	// ANTLR's first parse, and its second, which is galop's.
	first, second string
}{
	// Here ANTLR's Go runtime gives the second answer at once, where its Java,
	// Python and JavaScript runtimes do not.
	{"x", "ababbb", "(x a b (x a b b) b)", "(x a b (x a b b) b)"},
	{"y3", "aabcb", "(y3 (y0 a (y3 a b c) b))", "(y3 (y0 a (y3 a b c) b))"},
	{"y3", "aabcba", failed, failed},
	{"z0", "bbbababb", "(z0 (z1 b b) (z0 b) a b)", "(z0 (z1 b) (z0 (z1 b) (z0 b) a b) a b)"},
}

type parser interface {
	X() ma.IXContext
	Y3() ma.IY3Context
	Z0() ma.IZ0Context
	RemoveErrorListeners()
	AddErrorListener(antlr.ErrorListener)
}

func answer(p parser, rule string) string {
	e := &counter{}
	p.RemoveErrorListeners()
	p.AddErrorListener(e)
	var t antlr.Tree
	switch rule {
	case "x":
		t = p.X()
	case "y3":
		t = p.Y3()
	default:
		t = p.Z0()
	}
	if e.n > 0 {
		return failed
	}
	return antlr.TreesStringTree(t, ma.MergeCacheParserStaticData.RuleNames, nil)
}

type counter struct {
	antlr.DefaultErrorListener
	n int
}

func (c *counter) SyntaxError(antlr.Recognizer, any, int, int, string, antlr.RecognitionException) {
	c.n++
}

func tokens(src string) antlr.TokenStream {
	return antlr.NewCommonTokenStream(ma.NewMergeCacheLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel)
}

func native(rule, src string) string {
	var n interface{ ToStringTree() string }
	var err error
	switch rule {
	case "x":
		n, err = mn.ParseXString(src)
	case "y3":
		n, err = mn.ParseY3String(src)
	default:
		n, err = mn.ParseZ0String(src)
	}
	if err != nil {
		return failed
	}
	return n.ToStringTree()
}

func TestMergeCache(t *testing.T) {
	for _, c := range cases {
		atn := ma.NewMergeCacheParser(tokens("")).GetATN()
		dfa := make([]*antlr.DFA, len(atn.DecisionToState))
		for i, s := range atn.DecisionToState {
			dfa[i] = antlr.NewDFA(s, i)
		}
		contexts := antlr.NewPredictionContextCache()
		for i, want := range []string{c.first, c.second} {
			p := ma.NewMergeCacheParser(tokens(c.src))
			p.Interpreter = antlr.NewParserATNSimulator(p, atn, dfa, contexts)
			if got := answer(p, c.rule); got != want {
				t.Errorf("%s %q: ANTLR's parse %d gives %s, want %s", c.rule, c.src, i+1, got, want)
			}
			if got := answer(ma.NewMergeCacheGalopParser(tokens(c.src)), c.rule); got != c.second {
				t.Errorf("%s %q: galop's antlr flavor gives %s, want %s", c.rule, c.src, got, c.second)
			}
			if got := native(c.rule, c.src); got != c.second {
				t.Errorf("%s %q: galop's native flavor gives %s, want %s", c.rule, c.src, got, c.second)
			}
		}
	}
}
