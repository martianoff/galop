// Package prefix checks galop's parse of an entry rule that does not end with
// EOF against ANTLR's default LL parse, on Prefix.g4, and that a parse of
// nested input runs no full-context prediction (see "Entry rules that do not
// end with EOF" in docs/DESIGN.md).
package prefix

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	pa "github.com/martianoff/galop/differential/prefix/antlr"
	pn "github.com/martianoff/galop/differential/prefix/native"
)

// nested nests depth CASE expressions; tail follows them.
func nested(depth int, tail string) string {
	return strings.Repeat("CASE ", depth) + "1" + strings.Repeat(" END", depth) + tail
}

// inputs are the statements the tests parse: every sequence of up to four
// tokens, and nested expressions that read to EOF, that something follows and
// that are cut short.
func inputs() []string {
	tokens := []string{"CASE", "ELSE", "END", "PICK", "TAKE", "a", "1", "{", "}", ";"}
	out := []string{""}
	for last := out; len(last[0]) == 0 || strings.Count(last[0], " ") < 3; {
		var next []string
		for _, s := range last {
			for _, t := range tokens {
				next = append(next, strings.TrimSpace(s+" "+t))
			}
		}
		out = append(out, next...)
		last = next
	}
	for _, depth := range []int{1, 2, 5, 40} {
		for _, tail := range []string{"", " END", " ELSE 1 END", " ; 1", " { }", " 1", " CASE", " PICK"} {
			out = append(out, nested(depth, tail))
		}
		out = append(out, strings.TrimSuffix(nested(depth, ""), " END"), strings.Repeat("CASE ", depth)+"1 ELSE 2"+strings.Repeat(" END", depth))
	}
	return out
}

// errorList collects the syntax errors a parser reports.
type errorList struct {
	*antlr.DefaultErrorListener
	msgs []string
}

func (e *errorList) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	e.msgs = append(e.msgs, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

// result is what a parse of stat gave: its tree, the errors it reported, the
// token stream's index after it and how many tokens the stream had read.
type result struct {
	tree        string
	errs        []string
	index, read int
}

func (r result) equal(o result) bool {
	return r.tree == o.tree && slices.Equal(r.errs, o.errs) && r.index == o.index && r.read == o.read
}

// run parses with p, whose token stream is stream, by its method rule.
func run(p pa.Parser, stream *antlr.CommonTokenStream, rule func(pa.Parser) antlr.Tree) result {
	errs := &errorList{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	tree := antlr.TreesStringTree(rule(p), p.GetRuleNames(), nil)
	return result{tree, errs.msgs, stream.Index(), len(stream.GetAllTokens())}
}

func stat(p pa.Parser) antlr.Tree  { return p.Stat() }
func again(p pa.Parser) antlr.Tree { return p.Again() }

// antlrParse parses src with ANTLR's parser in a prediction mode, from empty
// DFAs, as in a fresh process.
func antlrParse(src string, rule func(pa.Parser) antlr.Tree, mode int) result {
	stream := antlr.NewCommonTokenStream(pa.NewPrefixLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel)
	p := pa.NewPrefixParser(stream)
	atn := p.GetATN()
	dfas := make([]*antlr.DFA, len(atn.DecisionToState))
	for i, s := range atn.DecisionToState {
		dfas[i] = antlr.NewDFA(s, i)
	}
	p.Interpreter = antlr.NewParserATNSimulator(p, atn, dfas, antlr.NewPredictionContextCache())
	p.Interpreter.SetPredictionMode(mode)
	return run(p, stream, rule)
}

// galopParse parses src with galop's antlr flavor, and returns the parse's
// work.
func galopParse(src string, rule func(pa.Parser) antlr.Tree) (result, pa.PrefixGalopStats) {
	stream := antlr.NewCommonTokenStream(pa.NewPrefixGalopLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel)
	p := pa.NewPrefixGalopParser(stream)
	r := run(p, stream, rule)
	return r, p.GalopStats()
}

func TestMatchesANTLR(t *testing.T) {
	kept, again := 0, 0
	for _, src := range inputs() {
		want := antlrParse(src, stat, antlr.PredictionModeLL)
		if got, _ := galopParse(src, stat); !got.equal(want) {
			t.Errorf("%q, antlr flavor:\n got  %+v\n want %+v", src, got, want)
		}
		got, err := pn.ParseWithStats(src)
		switch {
		case (err == nil) != (len(want.errs) == 0):
			t.Errorf("%q, native flavor: error %v, ANTLR's are %q", src, err, want.errs)
		case err != nil && err.Error() != want.errs[0]:
			t.Errorf("%q, native flavor: error %v, ANTLR's first is %s", src, err, want.errs[0])
		case err == nil && (got.Tree != want.tree || got.Next != want.index):
			t.Errorf("%q, native flavor:\n got  %s, to %d\n want %s, to %d", src, got.Tree, got.Next, want.tree, want.index)
		case err == nil && got.Stats.Passes == 1:
			kept++
		case err == nil:
			again++
		}
	}
	if kept == 0 || again == 0 {
		t.Errorf("%d parses kept their SLL pass and %d ran again in LL mode, want some of both", kept, again)
	}
}

// TestNestedInputTakesNoFullContextPrediction counts work, not time: a parse
// in LL mode runs a full-context prediction at every level but the innermost,
// each over all the levels inside it, and a parse that keeps its SLL pass runs
// none.
func TestNestedInputTakesNoFullContextPrediction(t *testing.T) {
	for _, depth := range []int{10, 50, 100, 200} {
		src := nested(depth, "")
		ll, err := pn.ParseLL(src)
		if err != nil {
			t.Fatal(err)
		}
		if ll.Stats.FullContext < depth-1 {
			t.Errorf("depth %d: LL mode ran %d full-context predictions, want one at every level but the innermost: the grammar no longer shows the growth", depth, ll.Stats.FullContext)
		}
		got, err := pn.ParseWithStats(src)
		if err != nil {
			t.Fatal(err)
		}
		if got.Tree != ll.Tree {
			t.Errorf("depth %d: the tree is not LL mode's", depth)
		}
		if got.Stats.FullContext != 0 || got.Stats.Passes != 1 {
			t.Errorf("depth %d, native flavor: %d passes and %d full-context predictions, want 1 and 0", depth, got.Stats.Passes, got.Stats.FullContext)
		}
		if _, stats := galopParse(src, stat); stats.FullContext != 0 || stats.Passes != 1 {
			t.Errorf("depth %d, antlr flavor: %d passes and %d full-context predictions, want 1 and 0", depth, stats.Passes, stats.FullContext)
		}
	}
}

// TestSelfCallingEntryStaysInLLMode pins that an entry rule that can call
// itself is parsed in LL mode, with full-context prediction, though its SLL
// pass would read the whole input: here ANTLR's Go runtime builds another tree
// in LL mode, its default (see "Entry rules that do not end with EOF" in
// docs/DESIGN.md). A change that gives such entries an SLL pass has to change
// this test on purpose.
func TestSelfCallingEntryStaysInLLMode(t *testing.T) {
	const src = "OPEN OPEN LEAF LEAF LEAF"
	want, sll := antlrParse(src, again, antlr.PredictionModeLL), antlrParse(src, again, antlr.PredictionModeSLL)
	if want.tree == sll.tree || sll.index != 5 || len(sll.errs) != 0 {
		t.Errorf("ANTLR in LL mode gives %+v and in SLL mode %+v, want another tree in SLL mode, of the whole input", want, sll)
	}
	native, err := pn.ParseAgainWithStats(src)
	if err != nil {
		t.Fatal(err)
	}
	flavor, stats := galopParse(src, again)
	if native.Tree != want.tree || native.Next != want.index || !flavor.equal(want) {
		t.Errorf("native %s, to %d\nantlr flavor %+v\nwant %+v", native.Tree, native.Next, flavor, want)
	}
	if native.Stats.FullContext == 0 || native.Stats.Passes != 1 || stats.FullContext == 0 || stats.Passes != 1 {
		t.Errorf("work: native %+v, antlr flavor %+v, want one pass with full-context predictions in both", native.Stats, stats)
	}
}
