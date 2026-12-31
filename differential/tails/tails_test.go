// Package tails checks galop's parsers for Tails.g4 against ANTLR's where
// full-context prediction meets alternatives that end in a call: whether
// such a call returns to the end of the alternatives' block decides where
// prediction stops.
package tails

import (
	"fmt"
	"math/rand"
	"slices"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	ta "github.com/martianoff/galop/differential/tails/antlr"
	tn "github.com/martianoff/galop/differential/tails/native"
)

// entry is one of Tails.g4's entry rules in ANTLR's parser, galop's antlr
// flavor (ANTLR's API and galop's first-error parse) and the native flavor.
type entry struct {
	name   string
	antlr  func(*ta.TailsParser) antlr.Tree
	galop  func(*ta.TailsGalopParser) antlr.Tree
	first  func(*ta.TailsGalopParser) error
	native func(string) error
	seeds  []string
}

var entries = []entry{
	{
		"s1",
		func(p *ta.TailsParser) antlr.Tree { return p.S1() },
		func(p *ta.TailsGalopParser) antlr.Tree { return p.S1() },
		func(p *ta.TailsGalopParser) error { _, err := p.ParseS1(); return err },
		func(src string) error { _, err := tn.ParseS1(tn.TailsLex(src)); return err },
		[]string{"l(a) = b + c.d; a + l(b) = c + d; l(a) = l(b) = c.d;", "l(a) = b;"},
	},
	{
		"s2",
		func(p *ta.TailsParser) antlr.Tree { return p.S2() },
		func(p *ta.TailsGalopParser) antlr.Tree { return p.S2() },
		func(p *ta.TailsGalopParser) error { _, err := p.ParseS2(); return err },
		func(src string) error { _, err := tn.ParseS2(tn.TailsLex(src)); return err },
		[]string{"k = b + c.d; a + k = c; k = k = c + d;", "k = b;"},
	},
	{
		"s3",
		func(p *ta.TailsParser) antlr.Tree { return p.S3() },
		func(p *ta.TailsGalopParser) antlr.Tree { return p.S3() },
		func(p *ta.TailsGalopParser) error { _, err := p.ParseS3(); return err },
		func(src string) error { _, err := tn.ParseS3(tn.TailsLex(src)); return err },
		[]string{"a - -b - -(c) - d", "-(a)"},
	},
	{
		"s4",
		func(p *ta.TailsParser) antlr.Tree { return p.S4() },
		func(p *ta.TailsGalopParser) antlr.Tree { return p.S4() },
		func(p *ta.TailsGalopParser) error { _, err := p.ParseS4(); return err },
		func(src string) error { _, err := tn.ParseS4(tn.TailsLex(src)); return err },
		[]string{"C D a a a * a a B D a;", "a a a B D a * a a;", "C D a * a a;", "a a a a B D a a * a;"},
	},
}

// TestPredictionStopsAsANTLRs pins ANTLR's answers on inputs whose error
// comes right after two alternatives' common prefix. Where the alternatives'
// last calls keep return states of their own (s1), full-context prediction
// reads on to the error and fails at the decision; where they return to the
// block's end (s2), it takes the first alternative in the calls, and the
// error is found after them. Where the paths of an alternative's tokens meet
// at the block's end (s4), it fails at the decision too.
func TestPredictionStopsAsANTLRs(t *testing.T) {
	for _, c := range []struct{ entry, src, want string }{
		{"s1", "l(a) = b c;", "line 1:0 no viable alternative at input 'l'"},
		{"s1", "l(a) = b.c d;", "line 1:0 no viable alternative at input 'l'"},
		{"s2", "k = b c;", "line 1:6 extraneous input 'c' expecting ';'"},
		{"s4", "C D a a a * a a D a;", "line 1:4 no viable alternative at input 'a'"},
	} {
		e := entryNamed(c.entry)
		errs, _ := parseANTLR(e, c.src)
		if len(errs) == 0 || errs[0] != c.want {
			t.Errorf("%s %q: ANTLR reports %q, want %s first", c.entry, c.src, errs, c.want)
		}
		compare(t, e, c.src)
	}
}

// TestRecursionAtTheInputsStart checks the antlr flavor's recovery where a
// left-recursive rule's loop starts an iteration before any token was read:
// its first element failed at the first token and recovered without reading
// one. The context so far then ends at no token, as in ANTLR's tree.
func TestRecursionAtTheInputsStart(t *testing.T) {
	e := entryNamed("s3")
	src := "- ) - a"
	want := "line 1:2 no viable alternative at input '-)'"
	if errs, _ := parseANTLR(e, src); len(errs) == 0 || errs[0] != want {
		t.Errorf("%q: ANTLR reports %q, want %s first", src, errs, want)
	}
	compare(t, e, src)
}

// TestMutantsMatchANTLR compares the parsers on mutants of each entry's
// programs: insertions, deletions and duplications of a token.
func TestMutantsMatchANTLR(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	for _, e := range entries {
		failing := 0
		for i := 0; i < 1500; i++ {
			src := mutate(r, e.seeds[r.Intn(len(e.seeds))])
			if errs, _ := parseANTLR(e, src); len(errs) > 0 {
				failing++
			}
			compare(t, e, src)
		}
		if failing < 700 {
			t.Errorf("%s: only %d mutants have a syntax error, want at least 700", e.name, failing)
		}
	}
}

func entryNamed(name string) entry {
	for _, e := range entries {
		if e.name == name {
			return e
		}
	}
	panic(name)
}

// compare checks galop's parsers on src against ANTLR's: the errors and the
// tree of the antlr flavor's ANTLR API, and the first error of both flavors'
// own parse.
func compare(t *testing.T, e entry, src string) {
	t.Helper()
	wantErrs, wantTree := parseANTLR(e, src)
	errs := &errorList{}
	p := ta.NewTailsGalopParser(antlr.NewCommonTokenStream(ta.NewTailsGalopLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	gotTree := antlr.TreesStringTree(e.galop(p), nil, p)
	if !slices.Equal(errs.msgs, wantErrs) || gotTree != wantTree {
		t.Errorf("%s %q, antlr flavor:\n galop %q\n %s\n ANTLR %q\n %s", e.name, src, errs.msgs, gotTree, wantErrs, wantTree)
	}
	want := firstErrorSLLThenLL(e, src)
	gp := ta.NewTailsGalopParser(antlr.NewCommonTokenStream(ta.NewTailsGalopLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	for _, got := range []struct {
		flavor string
		err    error
	}{{"native", e.native(src)}, {"antlr", e.first(gp)}} {
		if text(got.err) != want {
			t.Errorf("%s %q, %s flavor's first error:\n galop %s\n ANTLR %s", e.name, src, got.flavor, text(got.err), want)
		}
	}
}

// parseANTLR is ANTLR's errors and tree for src, parsed in LL mode.
func parseANTLR(e entry, src string) ([]string, string) {
	errs := &errorList{}
	p := ta.NewTailsParser(antlr.NewCommonTokenStream(ta.NewTailsLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	return errs.msgs, antlr.TreesStringTree(e.antlr(p), nil, p)
}

// firstErrorSLLThenLL is the first syntax error of ANTLR's two-stage parse:
// SLL mode, then LL mode where that fails.
func firstErrorSLLThenLL(e entry, src string) string {
	var msg string
	for _, mode := range []int{antlr.PredictionModeSLL, antlr.PredictionModeLL} {
		errs := &errorList{}
		p := ta.NewTailsParser(antlr.NewCommonTokenStream(ta.NewTailsLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
		p.RemoveErrorListeners()
		p.AddErrorListener(errs)
		p.GetInterpreter().SetPredictionMode(mode)
		e.antlr(p)
		if len(errs.msgs) == 0 {
			return ""
		}
		msg = errs.msgs[0]
	}
	return msg
}

type errorList struct {
	antlr.DefaultErrorListener
	msgs []string
}

func (e *errorList) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	e.msgs = append(e.msgs, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

func text(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

var insertions = []string{"l", "k", "(", ")", "=", "+", "-", ".", ";", "a"}

func mutate(r *rand.Rand, src string) string {
	lexer := ta.NewTailsLexer(antlr.NewInputStream(src))
	var toks []antlr.Token
	for t := lexer.NextToken(); t.GetTokenType() != antlr.TokenEOF; t = lexer.NextToken() {
		toks = append(toks, t)
	}
	tok := toks[r.Intn(len(toks))]
	start, stop := tok.GetStart(), tok.GetStop()+1
	switch r.Intn(3) {
	case 0:
		return src[:start] + src[stop:]
	case 1:
		return src[:stop] + " " + src[start:]
	default:
		return src[:start] + insertions[r.Intn(len(insertions))] + " " + src[start:]
	}
}
