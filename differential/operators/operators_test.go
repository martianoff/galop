// Package operators checks galop's parsers for Operators.g4 against ANTLR's:
// operators of a left-recursive rule that start with the same rule, where what
// ANTLR's precedence filter leaves of a loop's start state decides whether the
// parse goes into an operator that it cannot finish, or leaves the loop.
package operators

import (
	_ "embed"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	oa "github.com/martianoff/galop/differential/operators/antlr"
	on "github.com/martianoff/galop/differential/operators/native"
	ra "github.com/martianoff/galop/differential/operators/randomantlr"
	rn "github.com/martianoff/galop/differential/operators/randomnative"
)

// operatorsInputs and randomInputs have each input's length in bytes, a newline, the
// input and a newline; randomInputs are //differential/operators/random's.
var (
	//go:embed operators_inputs.txt
	operatorsInputs string
	//go:embed random_inputs.txt
	randomInputs string
)

// entry is an entry rule of one of the grammars, in ANTLR's parser with empty DFAs,
// as in a fresh process, in galop's antlr flavor (ANTLR's API and galop's
// first-error parse) and in the native flavor.
type entry struct {
	name   string
	antlr  func(src string, mode int) ([]string, string)
	galop  func(src string) ([]string, string)
	first  func(src string) error
	native func(src string) error
}

// operators and random are the entries of Operators.g4 and RandomOperators.g4:
// prog, which ends with EOF, and part, which does not. There ANTLR accepts an input
// whose operator is unfinished, if it leaves the loop before it.
var (
	operators = map[string]entry{
		"prog": {
			"prog",
			func(src string, mode int) ([]string, string) {
				return parse(oa.NewOperatorsParser(stream(oa.NewOperatorsLexer(antlr.NewInputStream(src)))), mode, func(p *oa.OperatorsParser) antlr.Tree { return p.Prog() })
			},
			func(src string) ([]string, string) {
				return parse(oa.NewOperatorsGalopParser(stream(oa.NewOperatorsGalopLexer(antlr.NewInputStream(src)))), -1, func(p *oa.OperatorsGalopParser) antlr.Tree { return p.Prog() })
			},
			func(src string) error {
				_, err := oa.NewOperatorsGalopParser(stream(oa.NewOperatorsGalopLexer(antlr.NewInputStream(src)))).ParseProg()
				return err
			},
			func(src string) error { _, err := on.ParseProg(on.OperatorsLex(src)); return err },
		},
		"part": {
			"part",
			func(src string, mode int) ([]string, string) {
				return parse(oa.NewOperatorsParser(stream(oa.NewOperatorsLexer(antlr.NewInputStream(src)))), mode, func(p *oa.OperatorsParser) antlr.Tree { return p.Part() })
			},
			func(src string) ([]string, string) {
				return parse(oa.NewOperatorsGalopParser(stream(oa.NewOperatorsGalopLexer(antlr.NewInputStream(src)))), -1, func(p *oa.OperatorsGalopParser) antlr.Tree { return p.Part() })
			},
			func(src string) error {
				_, err := oa.NewOperatorsGalopParser(stream(oa.NewOperatorsGalopLexer(antlr.NewInputStream(src)))).ParsePart()
				return err
			},
			func(src string) error { _, err := on.ParsePart(on.OperatorsLex(src)); return err },
		},
	}
	random = map[string]entry{
		"prog": {
			"prog",
			func(src string, mode int) ([]string, string) {
				return parse(ra.NewRandomOperatorsParser(stream(ra.NewRandomOperatorsLexer(antlr.NewInputStream(src)))), mode, func(p *ra.RandomOperatorsParser) antlr.Tree { return p.Prog() })
			},
			func(src string) ([]string, string) {
				return parse(ra.NewRandomOperatorsGalopParser(stream(ra.NewRandomOperatorsGalopLexer(antlr.NewInputStream(src)))), -1, func(p *ra.RandomOperatorsGalopParser) antlr.Tree { return p.Prog() })
			},
			func(src string) error {
				_, err := ra.NewRandomOperatorsGalopParser(stream(ra.NewRandomOperatorsGalopLexer(antlr.NewInputStream(src)))).ParseProg()
				return err
			},
			func(src string) error { _, err := rn.ParseProg(rn.RandomOperatorsLex(src)); return err },
		},
		"part": {
			"part",
			func(src string, mode int) ([]string, string) {
				return parse(ra.NewRandomOperatorsParser(stream(ra.NewRandomOperatorsLexer(antlr.NewInputStream(src)))), mode, func(p *ra.RandomOperatorsParser) antlr.Tree { return p.Part() })
			},
			func(src string) ([]string, string) {
				return parse(ra.NewRandomOperatorsGalopParser(stream(ra.NewRandomOperatorsGalopLexer(antlr.NewInputStream(src)))), -1, func(p *ra.RandomOperatorsGalopParser) antlr.Tree { return p.Part() })
			},
			func(src string) error {
				_, err := ra.NewRandomOperatorsGalopParser(stream(ra.NewRandomOperatorsGalopLexer(antlr.NewInputStream(src)))).ParsePart()
				return err
			},
			func(src string) error { _, err := rn.ParsePart(rn.RandomOperatorsLex(src)); return err },
		},
	}
)

// stream is the token stream ANTLR's parsers read from lexer.
func stream(lexer antlr.Lexer) antlr.TokenStream {
	lexer.RemoveErrorListeners()
	return antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
}

// parse is the errors and the tree of rule with p, in prediction mode, with empty
// DFAs; mode -1 leaves p, galop's, as it is.
func parse[P antlr.Parser](p P, mode int, rule func(P) antlr.Tree) ([]string, string) {
	errs := &errorList{}
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	if mode >= 0 {
		atn := p.GetATN()
		dfas := make([]*antlr.DFA, len(atn.DecisionToState))
		for i, s := range atn.DecisionToState {
			dfas[i] = antlr.NewDFA(s, i)
		}
		sim := antlr.NewParserATNSimulator(p, atn, dfas, antlr.NewPredictionContextCache())
		sim.SetPredictionMode(mode)
		*p.GetInterpreter() = *sim
	}
	tree := antlr.TreesStringTree(rule(p), nil, p)
	return errs.msgs, tree
}

// TestUnfinishedOperators pins ANTLR's answers where an operator is unfinished.
// With one operator that starts with a rule (1) the parse is in it. Where two share
// one (2, 3, 5), the parse can have left the loop before it: part accepts what came
// before, and prog's error is another, or after another tree.
func TestUnfinishedOperators(t *testing.T) {
	for _, c := range []struct{ entry, src, want string }{
		{"prog", "1 a <", "line 1:5 missing ID at '<EOF>'"},
		{"part", "1 a <", "line 1:5 missing ID at '<EOF>'"},
		{"prog", "5 a <", "line 1:4 extraneous input '<' expecting <EOF>"},
		{"part", "5 a <", ""},
		{"prog", "3 a and a < any", "line 1:15 no viable alternative at input '<any'; line 1:15 missing ID at '<EOF>'"},
		{"part", "2 a < b <", ""},
	} {
		e := operators[c.entry]
		errs, _ := e.antlr(c.src, antlr.PredictionModeLL)
		if strings.Join(errs, "; ") != c.want {
			t.Errorf("%s %q: ANTLR reports %q, want %q", c.entry, c.src, errs, c.want)
		}
		compare(t, e, c.src)
	}
}

// TestInputsMatchANTLR compares the parsers on every short input of each rule of
// both grammars and on longer random ones.
func TestInputsMatchANTLR(t *testing.T) {
	check(t, operators, operatorsInputs, 2000, 500)
	check(t, random, randomInputs, 4000, 2000)
}

// check compares the parsers of entries on inputs, of which there must be atLeast,
// and accepted that ANTLR accepts from an entry.
func check(t *testing.T, entries map[string]entry, inputs string, atLeast, accepted int) {
	t.Helper()
	n, ok := 0, 0
	for rest := inputs; rest != ""; n++ {
		size, after, _ := strings.Cut(rest, "\n")
		k, err := strconv.Atoi(size)
		if err != nil {
			t.Fatal(err)
		}
		src := after[:k]
		rest = after[k+1:]
		for _, e := range entries {
			if errs, _ := e.antlr(src, antlr.PredictionModeLL); len(errs) == 0 {
				ok++
			}
			compare(t, e, src)
		}
	}
	if n < atLeast || ok < accepted {
		t.Errorf("%d inputs, ANTLR accepts %d, want at least %d and %d", n, ok, atLeast, accepted)
	}
}

// compare checks galop's parsers on src against ANTLR's: the errors and the
// tree of the antlr flavor's ANTLR API, and the first error of both flavors'
// own parse.
func compare(t *testing.T, e entry, src string) {
	t.Helper()
	wantErrs, wantTree := e.antlr(src, antlr.PredictionModeLL)
	errs, tree := e.galop(src)
	if !slices.Equal(errs, wantErrs) || tree != wantTree {
		t.Errorf("%s %q, antlr flavor:\n galop %q\n %s\n ANTLR %q\n %s", e.name, src, errs, tree, wantErrs, wantTree)
	}
	want := ""
	if len(wantErrs) > 0 {
		want = wantErrs[0]
	}
	for _, got := range []struct {
		flavor string
		err    error
	}{{"native", e.native(src)}, {"antlr", e.first(src)}} {
		if text(got.err) != want {
			t.Errorf("%s %q, %s flavor's first error:\n galop %s\n ANTLR %s", e.name, src, got.flavor, text(got.err), want)
		}
	}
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
