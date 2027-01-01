// Package endless checks that a parse of Endless.g4, which has rules no input ends,
// ends where ANTLR's overflows its stack: with the syntax errors up to there, one that
// names the rule, and the tree built so far.
package endless

import (
	"fmt"
	"slices"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	ea "github.com/martianoff/galop/differential/endless/antlr"
	en "github.com/martianoff/galop/differential/endless/native"
)

// cases are the inputs, with the tree and the errors, the same in every target.
var cases = []struct {
	src, tree string
	errs      []string
}{
	{"", "s", []string{"line 1:0 mismatched input '<EOF>' expecting {'k', 'm', 'x'}"}},
	{"x", "(s (a (b x) (a b (a (b <EOF>)))))", []string{"line 1:1 mismatched input '<EOF>' expecting 'x'", "line 1:1 parse stopped: rule a can never end, it calls itself again without reading a token"}},
	{"x x", "(s (a (b x) (a (b x) (a b (a (b <EOF>))))))", []string{"line 1:3 mismatched input '<EOF>' expecting 'x'", "line 1:3 parse stopped: rule a can never end, it calls itself again without reading a token"}},
	{"x y", "(s (a (b x) (a (b y) (a b (a (b <EOF>))))))", []string{"line 1:2 mismatched input 'y' expecting 'x'", "line 1:3 parse stopped: rule a can never end, it calls itself again without reading a token"}},
	{"y", "(s y)", []string{"line 1:0 mismatched input 'y' expecting {'k', 'm', 'x'}"}},
	{"k", "(s k (t u) <EOF>)", []string{"line 1:1 mismatched input '<EOF>' expecting 'y'"}},
	{"k y", "(s k (t (u y (t u))) <EOF>)", []string{"line 1:3 mismatched input '<EOF>' expecting 'y'"}},
	{"k y y x", "(s k (t (u y (t (u y (t (t u) x))))) <EOF>)", []string{"line 1:6 mismatched input 'x' expecting 'y'"}},
	{"k x", "(s k (t (t u) x) <EOF>)", []string{"line 1:2 mismatched input 'x' expecting 'y'"}},
	{"m", "(s m (l b (l (b <EOF>))))", []string{"line 1:1 mismatched input '<EOF>' expecting 'x'", "line 1:1 parse stopped: rule l can never end, it calls itself again without reading a token"}},
	{"m x", "(s m (l (b x) (l b (l (b <EOF>)))))", []string{"line 1:3 mismatched input '<EOF>' expecting 'x'", "line 1:3 parse stopped: rule l can never end, it calls itself again without reading a token"}},
	{"m x y", "(s m (l (b x) (l b (l (b y) (l (b <EOF>))))))", []string{"line 1:4 mismatched input 'y' expecting 'x'", "line 1:5 parse stopped: rule l can never end, it calls itself again without reading a token"}},
	{"m y x y", "(s m (l (b y x) (l b (l (b y) (l (b <EOF>))))))", []string{"line 1:2 extraneous input 'y' expecting 'x'", "line 1:6 mismatched input 'y' expecting 'x'", "line 1:7 parse stopped: rule l can never end, it calls itself again without reading a token"}},
}

type recorder struct {
	*antlr.DefaultErrorListener
	errs []string
}

func (r *recorder) SyntaxError(_ antlr.Recognizer, _ any, line, col int, msg string, _ antlr.RecognitionException) {
	r.errs = append(r.errs, fmt.Sprintf("line %d:%d %s", line, col, msg))
}

func TestAntlrFlavor(t *testing.T) {
	for _, c := range cases {
		p := ea.NewEndlessGalopParser(antlr.NewCommonTokenStream(ea.NewEndlessGalopLexer(antlr.NewInputStream(c.src)), antlr.TokenDefaultChannel))
		r := &recorder{}
		p.RemoveErrorListeners()
		p.AddErrorListener(r)
		if tree := p.S().ToStringTree(nil, p); tree != c.tree || !slices.Equal(r.errs, c.errs) {
			t.Errorf("%q gives %s %q, want %s %q", c.src, tree, r.errs, c.tree, c.errs)
		}
	}
}

func TestNativeFlavor(t *testing.T) {
	for _, c := range cases {
		root, errs := en.ParseSWithRecovery(en.EndlessLex(c.src))
		var got []string
		for _, e := range errs {
			got = append(got, e.Error())
		}
		if tree := root.ToStringTree(); tree != c.tree || !slices.Equal(got, c.errs) {
			t.Errorf("%q gives %s %q, want %s %q", c.src, tree, got, c.tree, c.errs)
		}
	}
}
