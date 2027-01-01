// Package reuse checks galop's parsers for Reuse.g4 against ANTLR's where the
// answer depends on which sets of configurations are one DFA state.
package reuse

import (
	"fmt"
	"slices"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	ra "github.com/martianoff/galop/differential/reuse/antlr"
	rn "github.com/martianoff/galop/differential/reuse/native"
)

// entry is one of Reuse.g4's entry rules in ANTLR's parser, galop's antlr
// flavor (ANTLR's API and galop's first-error parse) and the native flavor.
type entry struct {
	name   string
	antlr  func(*ra.ReuseParser) antlr.Tree
	galop  func(*ra.ReuseGalopParser) antlr.Tree
	first  func(*ra.ReuseGalopParser) (antlr.Tree, error)
	native func(string) (string, error)
}

var entries = []entry{
	{
		"e",
		func(p *ra.ReuseParser) antlr.Tree { return p.E() },
		func(p *ra.ReuseGalopParser) antlr.Tree { return p.E() },
		func(p *ra.ReuseGalopParser) (antlr.Tree, error) { return p.ParseE() },
		func(src string) (string, error) { n, err := rn.ParseE(rn.ReuseLex(src)); return treeOf(n, err) },
	},
	{
		"ee",
		func(p *ra.ReuseParser) antlr.Tree { return p.Ee() },
		func(p *ra.ReuseGalopParser) antlr.Tree { return p.Ee() },
		func(p *ra.ReuseGalopParser) (antlr.Tree, error) { return p.ParseEe() },
		func(src string) (string, error) { n, err := rn.ParseEe(rn.ReuseLex(src)); return treeOf(n, err) },
	},
}

func treeOf(n interface{ ToStringTree() string }, err error) (string, error) {
	if err != nil {
		return "", err
	}
	return n.ToStringTree(), nil
}

// TestFallsBackAsANTLR pins ANTLR's answer on the input Reuse.g4 is about.
func TestFallsBackAsANTLR(t *testing.T) {
	e, src, want := entries[0], "baac", "(e (e b) a)"
	if errs, tree := parseANTLR(e, src); len(errs) > 0 || tree != want {
		t.Errorf("%s %q: ANTLR gives %s %q, want %s", e.name, src, tree, errs, want)
	}
	compare(t, e, src)
}

// TestShortInputsMatchANTLR compares the parsers on every input of up to six
// tokens.
func TestShortInputsMatchANTLR(t *testing.T) {
	words := []string{""}
	for i := 0; len(words[i]) < 6; i++ {
		for _, l := range "abc" {
			words = append(words, words[i]+string(l))
		}
	}
	for _, e := range entries {
		for _, w := range words {
			compare(t, e, w)
		}
	}
}

// compare checks galop's parsers on src against ANTLR's: the errors and the
// tree of the antlr flavor's ANTLR API, and the tree of both flavors' own
// parse or, from an entry rule without EOF, which is parsed in LL mode as
// ANTLR's parser does, its first error.
func compare(t *testing.T, e entry, src string) {
	t.Helper()
	wantErrs, wantTree := parseANTLR(e, src)
	errs := &errorList{}
	p := galopParser(src)
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	gotTree := antlr.TreesStringTree(e.galop(p), nil, p)
	if !slices.Equal(errs.msgs, wantErrs) || gotTree != wantTree {
		t.Errorf("%s %q, antlr flavor:\n galop %q\n %s\n ANTLR %q\n %s", e.name, src, errs.msgs, gotTree, wantErrs, wantTree)
	}
	nativeTree, nativeErr := e.native(src)
	gp := galopParser(src)
	tree, err := e.first(gp)
	first := ""
	if err == nil {
		first = antlr.TreesStringTree(tree, nil, gp)
	}
	for _, got := range []struct {
		flavor, tree string
		err          error
	}{{"native", nativeTree, nativeErr}, {"antlr", first, err}} {
		switch {
		case (got.err != nil) != (len(wantErrs) > 0), got.err == nil && got.tree != wantTree:
			t.Errorf("%s %q, %s flavor's own parse:\n galop %s %v\n ANTLR %s %q", e.name, src, got.flavor, got.tree, got.err, wantTree, wantErrs)
		case got.err != nil && e.name == "e" && got.err.Error() != wantErrs[0]:
			t.Errorf("%s %q, %s flavor's first error:\n galop %s\n ANTLR %s", e.name, src, got.flavor, got.err, wantErrs[0])
		}
	}
}

func galopParser(src string) *ra.ReuseGalopParser {
	return ra.NewReuseGalopParser(antlr.NewCommonTokenStream(ra.NewReuseGalopLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
}

// parseANTLR is ANTLR's errors and tree for src, parsed with an empty DFA, as
// in a fresh process.
func parseANTLR(e entry, src string) ([]string, string) {
	errs := &errorList{}
	p := ra.NewReuseParser(antlr.NewCommonTokenStream(ra.NewReuseLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	atn := p.GetATN()
	dfa := make([]*antlr.DFA, len(atn.DecisionToState))
	for i, s := range atn.DecisionToState {
		dfa[i] = antlr.NewDFA(s, i)
	}
	p.Interpreter = antlr.NewParserATNSimulator(p, atn, dfa, antlr.NewPredictionContextCache())
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	tree := e.antlr(p)
	return errs.msgs, antlr.TreesStringTree(tree, nil, p)
}

type errorList struct {
	antlr.DefaultErrorListener
	msgs []string
}

func (e *errorList) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	e.msgs = append(e.msgs, fmt.Sprintf("line %d:%d %s", line, column, msg))
}
