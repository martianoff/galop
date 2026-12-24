package postgres

import (
	"fmt"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	pg "github.com/martianoff/galop/differential/postgres/parser"
)

type errorList struct {
	*antlr.DefaultErrorListener
	msgs []string
}

func (e *errorList) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	e.msgs = append(e.msgs, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

func tokens(l antlr.Lexer) []string {
	var out []string
	for t := l.NextToken(); ; t = l.NextToken() {
		out = append(out, fmt.Sprintf("%d %d %d:%d %q", t.GetTokenType(), t.GetChannel(), t.GetStart(), t.GetStop(), t.GetText()))
		if t.GetTokenType() == antlr.TokenEOF {
			return out
		}
	}
}

// TestLexerMatchesANTLR checks that galop's lexer gives ANTLR's tokens on
// every script the gate parses.
func TestLexerMatchesANTLR(t *testing.T) {
	for i, src := range Input() {
		want := pg.NewPostgreSQLLexer(antlr.NewInputStream(src))
		want.RemoveErrorListeners()
		got := pg.NewPostgreSQLGalopLexer(antlr.NewInputStream(src))
		got.RemoveErrorListeners()
		if w, g := tokens(want), tokens(got); fmt.Sprint(w) != fmt.Sprint(g) {
			t.Errorf("script %d: galop's lexer gives %d tokens, ANTLR's %d, or different ones", i, len(g), len(w))
		}
	}
}

// TestParserMatchesANTLR checks that galop's antlr flavor builds ANTLR's
// tree and reports ANTLR's errors on every script the gate parses, and that
// each parses, so the gate compares parsers doing the same work.
func TestParserMatchesANTLR(t *testing.T) {
	srcs := Input()
	if len(srcs) < 20 {
		t.Fatalf("%d scripts, want at least 20", len(srcs))
	}
	for i, src := range srcs {
		lexer := pg.NewPostgreSQLLexer(antlr.NewInputStream(src))
		lexer.RemoveErrorListeners()
		ap := pg.NewPostgreSQLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
		ap.RemoveErrorListeners()
		aerrs := &errorList{DefaultErrorListener: antlr.NewDefaultErrorListener()}
		ap.AddErrorListener(aerrs)
		want := ap.Root().ToStringTree(nil, ap)

		glexer := pg.NewPostgreSQLLexer(antlr.NewInputStream(src))
		glexer.RemoveErrorListeners()
		gp := pg.NewPostgreSQLGalopParser(antlr.NewCommonTokenStream(glexer, antlr.TokenDefaultChannel))
		gp.RemoveErrorListeners()
		gerrs := &errorList{DefaultErrorListener: antlr.NewDefaultErrorListener()}
		gp.AddErrorListener(gerrs)
		got := gp.Root().ToStringTree(nil, gp)

		if got != want {
			t.Errorf("script %d: galop's tree differs from ANTLR's", i)
		}
		if fmt.Sprint(gerrs.msgs) != fmt.Sprint(aerrs.msgs) {
			t.Errorf("script %d: errors\n galop %q\n ANTLR %q", i, gerrs.msgs, aerrs.msgs)
		}
		if len(aerrs.msgs) > 0 {
			t.Errorf("script %d: ANTLR reports %q", i, aerrs.msgs)
		}
	}
}

// TestEveryRouteParses checks that the routes the gate times accept every
// script.
func TestEveryRouteParses(t *testing.T) {
	for i, src := range Input() {
		for name, parse := range map[string]func(string) bool{"galop": Galop, "SLL first": SLLFirst, "LL": LL} {
			if !parse(src) {
				t.Errorf("%s rejects script %d", name, i)
			}
		}
	}
}
