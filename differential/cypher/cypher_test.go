package cypher

import (
	"fmt"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"
)

// recorder records the errors the error listeners get.
type recorder struct {
	*antlr.DefaultErrorListener
	out *[]string
}

func (r recorder) SyntaxError(_ antlr.Recognizer, _ any, line, col int, msg string, e antlr.RecognitionException) {
	*r.out = append(*r.out, fmt.Sprintf("%d:%d %s %T", line, col, msg, e))
}

// parse parses q with ANTLR's parser or galop's antlr flavor and returns the
// tree as ANTLR prints it after the errors the listeners got.
func parse(q string, galop bool) string {
	var out []string
	var lexer antlr.Lexer = NewCypherLexer(antlr.NewInputStream(q))
	if galop {
		lexer = NewCypherGalopLexer(antlr.NewInputStream(q))
	}
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(recorder{out: &out})
	tokens := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	var tree antlr.Tree
	var p antlr.Parser
	if galop {
		gp := NewCypherGalopParser(tokens)
		gp.RemoveErrorListeners()
		gp.AddErrorListener(recorder{out: &out})
		tree, p = gp.OC_Cypher(), gp
	} else {
		ap := NewCypherParser(tokens)
		ap.RemoveErrorListeners()
		ap.AddErrorListener(recorder{out: &out})
		tree, p = ap.OC_Cypher(), ap
	}
	return strings.Join(out, "\n") + "\n" + antlr.TreesStringTree(tree, nil, p)
}

// TestInputParsesAsANTLR parses the performance gate's queries, and each
// one cut short, with galop's antlr flavor and with ANTLR's parser: every
// query parses, and the trees and errors are the same.
func TestInputParsesAsANTLR(t *testing.T) {
	for i, q := range Input(Queries) {
		if !LL(q) {
			t.Errorf("query %d: ANTLR reports a syntax error\n%s", i, q)
		}
		for _, src := range []string{q, q[:len(q)*2/3]} {
			if got, want := parse(src, true), parse(src, false); got != want {
				t.Errorf("query %d: galop's antlr flavor differs from ANTLR\n got: %.400s\nwant: %.400s\n%s", i, got, want, src)
			}
		}
	}
}
