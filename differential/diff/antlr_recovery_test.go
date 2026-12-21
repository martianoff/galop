package diff

import (
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/martianoff/galop/differential/antlrgala"
	"github.com/martianoff/galop/differential/gala"
	"github.com/martianoff/galop/differential/mutate"
)

// observed is everything an error listener sees of a parser, ANTLR's or the
// antlr flavor's: the recognizer's type (ANTLR's *antlr.BaseParser), each
// error's position, message, offending token and
// exception, and the parser's expected tokens (also within the current rule,
// and whether EOF is), rule stack and context (its type and number of
// children) when the error is reported, with the parser's state and the
// exception's offending state (ANTLR's ATN state numbers).
type observed struct {
	*antlr.DefaultErrorListener
	reports []string
}

func (l *observed) SyntaxError(rec antlr.Recognizer, offending interface{}, line, column int, msg string, e antlr.RecognitionException) {
	p := rec.(antlr.Parser)
	ctx := p.GetParserRuleContext()
	var offendingOfE string
	// A NoViableAltException's GetOffendingToken is nil in ANTLR's Go runtime.
	if e != nil && e.GetOffendingToken() != nil {
		offendingOfE = fmt.Sprint(e.GetOffendingToken().GetTokenIndex())
	}
	l.reports = append(l.reports, fmt.Sprintf("%T %d:%d: %s | token %d | %T %s at %d | state %d | expected %v | within rule %v | expects EOF %v | stack %v | %T with %d children",
		rec, line, column, msg, offending.(antlr.Token).GetTokenIndex(), e, offendingOfE, offendingState(reflect.ValueOf(e)), p.GetState(), types(p.GetExpectedTokens()),
		types(rec.(withinRule).GetExpectedTokensWithinCurrentRule()), rec.(withinRule).IsExpectedToken(antlr.TokenEOF),
		p.GetRuleInvocationStack(nil), ctx, ctx.GetChildCount()))
}

// withinRule is what a parser answers beyond antlr.Parser: BaseParser's
// methods, which both parsers have.
type withinRule interface {
	IsExpectedToken(int) bool
	GetExpectedTokensWithinCurrentRule() *antlr.IntervalSet
}

// types lists the token types in s.
func types(s *antlr.IntervalSet) []int {
	var out []int
	for _, iv := range s.GetIntervals() {
		for t := iv.Start; t < iv.Stop; t++ {
			out = append(out, t)
		}
	}
	return out
}

// dumpTree prints every node of an ANTLR tree: each context's type, start
// and stop tokens, invoking state and exception (with its offending state), each token's index and text, error nodes
// marked.
func dumpTree(t antlr.Tree) string {
	var b strings.Builder
	var walk func(antlr.Tree, string)
	walk = func(t antlr.Tree, ind string) {
		switch n := t.(type) {
		case antlr.ErrorNode:
			fmt.Fprintf(&b, "%serror %d %q\n", ind, n.GetSymbol().GetTokenIndex(), n.GetText())
		case antlr.TerminalNode:
			fmt.Fprintf(&b, "%stoken %d %q\n", ind, n.GetSymbol().GetTokenIndex(), n.GetText())
		case antlr.ParserRuleContext:
			stop := -2
			if n.GetStop() != nil {
				stop = n.GetStop().GetTokenIndex()
			}
			fmt.Fprintf(&b, "%s%T %d..%d invoked at %d exception %s\n", ind, n, n.GetStart().GetTokenIndex(), stop, n.GetInvokingState(), exceptionType(n))
			for _, c := range n.GetChildren() {
				walk(c, ind+"  ")
			}
		}
	}
	walk(t, "")
	return b.String()
}

// exceptionType is the type of a context's exception field, which ANTLR's
// Go runtime sets but has no getter for, or "<nil>".
func exceptionType(ctx antlr.ParserRuleContext) string {
	v := reflect.ValueOf(ctx)
	for v.Kind() == reflect.Pointer || v.Kind() == reflect.Interface {
		v = v.Elem()
	}
	f := v.FieldByName("exception")
	if !f.IsValid() || f.IsNil() {
		return "<nil>"
	}
	return fmt.Sprintf("%s at %d", f.Elem().Type(), offendingState(f.Elem()))
}

// offendingState is the state a RecognitionException records the parser was
// in when it arose, which ANTLR's Go runtime keeps unexported; -2 for none.
func offendingState(e reflect.Value) int64 {
	for e.Kind() == reflect.Pointer || e.Kind() == reflect.Interface {
		if e.IsNil() {
			return -2
		}
		e = e.Elem()
	}
	if !e.IsValid() {
		return -2
	}
	return e.FieldByName("offendingState").Int()
}

// flavorOutcome is what one parse gave: the listener's reports and the tree.
type flavorOutcome struct {
	reports []string
	tree    string
}

// recoverByANTLR parses src with ANTLR's parser as the GALA compiler does on
// a file with an error; recoverByFlavor with the antlr flavor's SourceFile,
// as a drop-in for it.
func recoverByANTLR(src string) flavorOutcome {
	l := &observed{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	ctx, stream := gala.ParseRecoveredWith(src, l)
	return flavorOutcome{l.reports, dumpTree(ctx) + fmt.Sprintf("stream at %d\n", stream.Index())}
}

func recoverByFlavor(src string) flavorOutcome {
	l := &observed{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	stream := gala.GalopTokens(src)
	p := antlrgala.NewgalaGalopParser(stream)
	p.RemoveErrorListeners()
	p.AddErrorListener(l)
	ctx := p.SourceFile()
	return flavorOutcome{l.reports, dumpTree(ctx) + fmt.Sprintf("stream at %d\n", stream.Index())}
}

// TestANTLRFlavorRecoversAsANTLR compares the antlr flavor's SourceFile with
// ANTLR's on the corpus's rejected mutants and editor-style edits: every call
// of the error listener, with what it reads of the parser, and the
// error-recovered tree, node by node.
func TestANTLRFlavorRecoversAsANTLR(t *testing.T) {
	srcs := mutationSources(t)
	for _, kind := range []struct {
		name   string
		n      int
		change func(*rand.Rand, string) string
	}{
		{"mutants", *recoveryMutants, mutate.Mutate},
		{"edits", *recoveryEdits, editLike},
	} {
		inputs := rejectedCopies(rand.New(rand.NewSource(*mutantSeed)), srcs, kind.change, kind.n)
		want := make([]flavorOutcome, len(inputs))
		parallel(inputs, func(i int, src string) { want[i] = recoverByANTLR(src) })
		same, errors, shown := 0, 0, 0
		for i, src := range inputs {
			got := recoverByFlavor(src)
			errors += len(want[i].reports)
			if strings.Join(got.reports, "\n") == strings.Join(want[i].reports, "\n") && got.tree == want[i].tree {
				same++
				continue
			}
			if shown < 5 {
				t.Errorf("%s %d:\n the listener sees\n  %s\n ANTLR's sees\n  %s\n tree same: %v\n%s", kind.name, i,
					strings.Join(got.reports, "\n  "), strings.Join(want[i].reports, "\n  "), got.tree == want[i].tree, src)
			}
			shown++
		}
		if len(inputs) == 0 {
			t.Fatalf("%s: no rejected input was compared", kind.name)
		}
		t.Logf("%s: %d inputs (%d errors), %d recovered as ANTLR recovers", kind.name, len(inputs), errors, same)
	}
}
