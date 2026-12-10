// Package lexerrors checks how galop's Go native lexer ends lexing: at a
// popMode with no saved mode, where ANTLR's lexer panics with "Empty Stack",
// and, with LexStopAtError, at the first token recognition error.
package lexerrors

import (
	"fmt"
	"strings"
	"testing"

	ln "github.com/martianoff/galop/differential/lexerrors/native"
)

// describe renders ts: its tokens as type@line:column[start,end), its errors,
// where each is read, and Stopped.
func describe(ts *ln.LexErrorsTokens) string {
	var parts []string
	for _, t := range ts.Tokens {
		parts = append(parts, fmt.Sprintf("%d@%d:%d[%d,%d)", t.Type, t.Line, t.Column, t.Start, t.End))
	}
	var errs []string
	for _, e := range ts.Errors {
		errs = append(errs, e.Error())
	}
	return fmt.Sprintf("tokens %s; errors %q; at %v; stopped %v", strings.Join(parts, " "), errs, ts.ErrorAt, ts.Stopped)
}

func TestLexEndsAtPopModeWithNoSavedMode(t *testing.T) {
	eof := ln.LexErrorsEOF
	word := ln.LexErrorsWORD
	for _, c := range []struct{ in, want string }{
		// '}' in the default mode pops a mode no pushMode saved: lexing ends
		// there, with EOF where the '}' starts.
		{"a } b", fmt.Sprintf("tokens %d@1:0[0,1) %d@1:2[2,2); errors [\"line 1:2 popMode with no saved mode at: '}'\"]; at [1]; stopped true", word, eof)},
		// The token recognition errors before it are kept, in input order.
		{"a ! }", fmt.Sprintf("tokens %d@1:0[0,1) %d@1:4[4,4); errors [\"line 1:2 token recognition error at: '!'\" \"line 1:4 popMode with no saved mode at: '}'\"]; at [1 1]; stopped true", word, eof)},
		// A pushed mode pops back as in ANTLR; only the extra '}' fails.
		{"{a}\n}", fmt.Sprintf("tokens %d@1:0[0,1) %d@1:1[1,2) %d@1:2[2,3) %d@2:0[4,4); errors [\"line 2:0 popMode with no saved mode at: '}'\"]; at [3]; stopped true", ln.LexErrorsOPEN, ln.LexErrorsINNER_WORD, ln.LexErrorsINNER_CLOSE, eof)},
	} {
		if got := describe(ln.LexErrorsLex(c.in)); got != c.want {
			t.Errorf("%q:\n got %s\nwant %s", c.in, got, c.want)
		}
	}
}

func TestLexStopAtError(t *testing.T) {
	eof := ln.LexErrorsEOF
	word := ln.LexErrorsWORD
	in := "a ! b ! c"
	// By default lexing goes on after each error, as ANTLR's does.
	want := fmt.Sprintf("tokens %d@1:0[0,1) %d@1:4[4,5) %d@1:8[8,9) %d@1:9[9,9); errors [\"line 1:2 token recognition error at: '!'\" \"line 1:6 token recognition error at: '!'\"]; at [1 2]; stopped false", word, word, word, eof)
	if got := describe(ln.LexErrorsLex(in)); got != want {
		t.Errorf("LexErrorsLex(%q):\n got %s\nwant %s", in, got, want)
	}
	// LexStopAtError stops at the first: EOF where it starts.
	want = fmt.Sprintf("tokens %d@1:0[0,1) %d@1:2[2,2); errors [\"line 1:2 token recognition error at: '!'\"]; at [1]; stopped true", word, eof)
	if got := describe(ln.LexErrorsLexStopAtError(in, 1, 0)); got != want {
		t.Errorf("LexErrorsLexStopAtError(%q):\n got %s\nwant %s", in, got, want)
	}
	// Valid input lexes the same either way.
	valid := "a {b} c"
	if a, b := describe(ln.LexErrorsLex(valid)), describe(ln.LexErrorsLexStopAtError(valid, 1, 0)); a != b {
		t.Errorf("%q: LexErrorsLex gives %s, LexErrorsLexStopAtError %s", valid, a, b)
	}
}

// A long run of invalid characters: lexing it to the end records an error per
// character; stopping at the first records one.
func BenchmarkLongInvalidRun(b *testing.B) {
	in := "a " + strings.Repeat("!", 131072) + " b"
	b.Run("Lex", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			ln.LexErrorsLex(in)
		}
	})
	b.Run("LexStopAtError", func(b *testing.B) {
		b.ReportAllocs()
		for i := 0; i < b.N; i++ {
			ln.LexErrorsLexStopAtError(in, 1, 0)
		}
	})
}
