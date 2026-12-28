// Package literals checks galop's literal names for Lit.g4 against ANTLR's:
// the lexers' and parsers' lists, and the syntax errors that show them.
package literals

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	la "github.com/martianoff/galop/differential/literals/antlr"
	ln "github.com/martianoff/galop/differential/literals/native"
)

// tokens are the text of Lit.g4's tokens.
var tokens = []string{`\`, `a\b`, `'`, `"`, "é", "éx", `\n`, "→"}

func TestLiteralNamesMatchANTLR(t *testing.T) {
	want := la.NewLitLexer(nil).LiteralNames
	for _, got := range []struct {
		what  string
		names []string
	}{
		{"antlr flavor lexer", la.NewLitGalopLexer(nil).LiteralNames},
		{"native lexer", ln.LitLiteralNames},
		{"ANTLR's parser", la.NewLitParser(nil).GetLiteralNames()},
	} {
		if !reflect.DeepEqual(byType(got.names), byType(want)) {
			t.Errorf("%s: galop %q, ANTLR %q", got.what, got.names, want)
		}
	}
}

// TestLexerNamesMatchANTLR checks the antlr flavor's lexers' name lists
// against those of ANTLR's Go lexers, as they are: a combined grammar's
// lexer leaves out the token types only its parser defines (Only.g4), and
// each list ends at its last name.
func TestLexerNamesMatchANTLR(t *testing.T) {
	lit, litWant := la.NewLitGalopLexer(nil), la.NewLitLexer(nil)
	only, onlyWant := la.NewOnlyGalopLexer(nil), la.NewOnlyLexer(nil)
	for _, c := range []struct {
		what      string
		got, want []string
	}{
		{"Lit literal names", lit.LiteralNames, litWant.LiteralNames},
		{"Lit symbolic names", lit.SymbolicNames, litWant.SymbolicNames},
		{"Only literal names", only.LiteralNames, onlyWant.LiteralNames},
		{"Only symbolic names", only.SymbolicNames, onlyWant.SymbolicNames},
	} {
		if !reflect.DeepEqual(c.got, c.want) {
			t.Errorf("%s: galop %q, ANTLR %q", c.what, c.got, c.want)
		}
	}
}

// TestSyntaxErrorsMatchANTLR parses every sequence of up to three tokens:
// the errors' "expecting" shows the literal names.
func TestSyntaxErrorsMatchANTLR(t *testing.T) {
	inputs := []string{""}
	for n := 0; n < 3; n++ {
		for _, in := range inputs {
			if strings.Count(in, " ") == n-1 || (n == 0 && in == "") {
				for _, tok := range tokens {
					inputs = append(inputs, strings.TrimPrefix(in+" "+tok, " "))
				}
			}
		}
	}
	checked := 0
	for _, src := range inputs {
		want := antlrFirstError(src)
		_, nerr := ln.ParseS(ln.LitLex(src))
		stream := antlr.NewCommonTokenStream(la.NewLitGalopLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel)
		_, aerr := la.NewLitGalopParser(stream).ParseS()
		for _, got := range []struct {
			flavor string
			err    error
		}{{"native", nerr}, {"antlr", aerr}} {
			if text(got.err) != want {
				t.Errorf("%q, %s flavor:\n galop %s\n ANTLR %s", src, got.flavor, text(got.err), want)
			}
		}
		if want != "" {
			checked++
		}
	}
	if checked < 400 {
		t.Errorf("only %d inputs have a syntax error, want at least 400", checked)
	}
}

// byType is names without the empty names that end it: ANTLR's lexer lists
// the literal names up to the last type that has one, galop's lists every
// type's.
func byType(names []string) []string {
	for len(names) > 0 && names[len(names)-1] == "" {
		names = names[:len(names)-1]
	}
	return names
}

func text(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

type firstError struct {
	antlr.DefaultErrorListener
	msg string
}

func (e *firstError) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	if e.msg == "" {
		e.msg = fmt.Sprintf("line %d:%d %s", line, column, msg)
	}
}

// antlrFirstError is the first syntax error ANTLR reports for src, or "".
func antlrFirstError(src string) string {
	errs := &firstError{}
	lexer := la.NewLitLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := la.NewLitParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	p.S()
	return errs.msg
}
