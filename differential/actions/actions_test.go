// Package actions checks galop's Go lexers for Actions.g4, a lexer grammar
// with embedded actions and predicates, against ANTLR's Go lexer: the
// tokens, the errors, and what the grammar's actions logged.
package actions

import (
	"bufio"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	aa "github.com/martianoff/galop/differential/actions/antlr"
	ag "github.com/martianoff/galop/differential/actions/galop"
	an "github.com/martianoff/galop/differential/actions/native"
	"github.com/martianoff/galop/differential/streams"
)

var inputsFile = flag.String("inputs", "actions_inputs.txt", "the inputs file: one per line, with Python's backslash escapes (see unescape)")

// inputs are the lines of the inputs file and mutants of each: characters
// inserted, removed or swapped.
func inputs(t *testing.T) []string {
	f, err := os.Open(*inputsFile)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		lines = append(lines, unescape(sc.Text()))
	}
	r := rand.New(rand.NewSource(1))
	alphabet := []rune("#<>/[]{}()\"!~%^*+@.$=az09A \né😀")
	out := append([]string(nil), lines...)
	for k := 0; k < 40; k++ {
		for _, s := range lines {
			rs := []rune(s)
			for n := 1 + r.Intn(3); n > 0; n-- {
				i := r.Intn(len(rs) + 1)
				switch r.Intn(3) {
				case 0:
					rs = append(rs[:i], append([]rune{alphabet[r.Intn(len(alphabet))]}, rs[i:]...)...)
				case 1:
					if i < len(rs) {
						rs = append(rs[:i], rs[i+1:]...)
					}
				default:
					if i+1 < len(rs) {
						rs[i], rs[i+1] = rs[i+1], rs[i]
					}
				}
			}
			out = append(out, string(rs))
		}
	}
	return out
}

// unescape decodes the backslash escapes \n, \t and \\, as the Python and
// TypeScript tests read the file; any other backslash stays.
func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch s[i+1] {
			case 'n':
				b.WriteByte('\n')
				i++
				continue
			case 't':
				b.WriteByte('\t')
				i++
				continue
			case '\\':
				b.WriteByte('\\')
				i++
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

type recorder struct {
	*antlr.DefaultErrorListener
	errors []string
}

func (r *recorder) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	r.errors = append(r.errors, fmt.Sprintf("%d:%d %s", line, column, msg))
}

// lex runs an ANTLR lexer to EOF, or to a panic (popMode with no saved
// mode): every token, on every channel, as long or short form, and the
// errors it reports.
func lex(l antlr.Lexer, long bool) (tokens, errors []string, panicked string) {
	rec := &recorder{}
	l.RemoveErrorListeners()
	l.AddErrorListener(rec)
	defer func() {
		if r := recover(); r != nil {
			panicked = fmt.Sprint(r)
			errors = rec.errors
		}
	}()
	for {
		t := l.NextToken()
		if long {
			tokens = append(tokens, fmt.Sprintf("%d/%d %d..%d %d:%d %q", t.GetTokenType(), t.GetChannel(),
				t.GetStart(), t.GetStop(), t.GetLine(), t.GetColumn(), t.GetText()))
		} else {
			tokens = append(tokens, fmt.Sprintf("%d/%d %d:%d %q", t.GetTokenType(), t.GetChannel(), t.GetLine(), t.GetColumn(), t.GetText()))
		}
		if t.GetTokenType() == antlr.TokenEOF {
			return tokens, rec.errors, ""
		}
	}
}

// native is the native lexer's tokens in input order, every channel, in
// lex's short form, its errors, and its actions' log.
func native(src string) (tokens, errors, log []string, stopped bool) {
	l := an.NewActionsLexer()
	ts := l.LexAt(src, 1, 0)
	h := 0
	for i, t := range ts.Tokens {
		for ; h < len(ts.Hidden) && int(ts.Hidden[h].Next) == i; h++ {
			ht := ts.Hidden[h]
			tokens = append(tokens, fmt.Sprintf("%d/%d %d:%d %q", ht.Type, ht.Channel, ht.Line, ht.Column, ts.HiddenText(h)))
		}
		tokens = append(tokens, fmt.Sprintf("%d/0 %d:%d %q", t.Type, t.Line, t.Column, ts.Text(i)))
	}
	for _, e := range ts.Errors {
		errors = append(errors, fmt.Sprintf("%d:%d %s", e.Line, e.Column, e.Msg))
	}
	return tokens, errors, l.Log, ts.Stopped
}

// TestLexerReadsStreamsAsANTLR checks the antlr flavor's lexer on streams
// that change what LA returns or the tokens' texts.
func TestLexerReadsStreamsAsANTLR(t *testing.T) {
	for _, src := range inputs(t) {
		for _, s := range streams.All {
			ref := aa.NewActions(s.New(src))
			want, wantErrs, wantPanic := lex(ref, true)
			gal := ag.NewActionsGalopLexer(s.New(src))
			got, gotErrs, gotPanic := lex(gal, true)
			if fmt.Sprint(got, gotErrs, gotPanic, gal.Log) != fmt.Sprint(want, wantErrs, wantPanic, ref.Log) {
				t.Errorf("%s, %q:\n galop %q %q %q\n       log %q\n ANTLR %q %q %q\n       log %q", s.Name, src, got, gotErrs, gotPanic, gal.Log, want, wantErrs, wantPanic, ref.Log)
			}
		}
	}
}

func TestLexersMatchANTLR(t *testing.T) {
	ins := inputs(t)
	withErrors, withLogs := 0, 0
	for _, src := range ins {
		ref := aa.NewActions(antlr.NewInputStream(src))
		want, wantErrs, wantPanic := lex(ref, true)
		gal := ag.NewActionsGalopLexer(antlr.NewInputStream(src))
		got, gotErrs, gotPanic := lex(gal, true)
		if fmt.Sprint(got, gotErrs, gotPanic, gal.Log) != fmt.Sprint(want, wantErrs, wantPanic, ref.Log) {
			t.Errorf("antlr flavor, %q:\n galop %q %q %q\n       log %q\n ANTLR %q %q %q\n       log %q", src, got, gotErrs, gotPanic, gal.Log, want, wantErrs, wantPanic, ref.Log)
		}
		if len(wantErrs) > 0 {
			withErrors++
		}
		if len(ref.Log) > 0 {
			withLogs++
		}
		if wantPanic != "" {
			// The native lexer stops with an error where ANTLR's panics.
			continue
		}
		ref = aa.NewActions(antlr.NewInputStream(src))
		wantShort, _, _ := lex(ref, false)
		nat, natErrs, natLog, _ := native(src)
		if fmt.Sprint(nat, natErrs, natLog) != fmt.Sprint(wantShort, wantErrs, ref.Log) {
			t.Errorf("native flavor, %q:\n galop %q %q\n       log %q\n ANTLR %q %q\n       log %q", src, nat, natErrs, natLog, wantShort, wantErrs, ref.Log)
		}
	}
	if withErrors < len(ins)/10 || withLogs < len(ins)/5 {
		t.Errorf("of %d inputs, only %d have token recognition errors and %d log actions", len(ins), withErrors, withLogs)
	}
}

// seekInputs are inputs for Seek.g4: numbers followed by dots, which its
// action gives back, and tags, whose action met before the end moves the
// input back.
func seekInputs() []string {
	base := []string{"1..10", "1..", "12 .. 3..4..5", "1...2", "a1..b\n2..", "<a> <ab> <a", "<a>..<b>1..<c>", "..1..\n..", "9..9..9 <z>"}
	r := rand.New(rand.NewSource(2))
	alphabet := []rune("0123..456789..<>ab \n")
	out := append([]string(nil), base...)
	for k := 0; k < 200; k++ {
		rs := make([]rune, 1+r.Intn(12))
		for i := range rs {
			rs[i] = alphabet[r.Intn(len(alphabet))]
		}
		out = append(out, string(rs))
	}
	return out
}

// TestSeekMatchesANTLR checks galop's antlr flavor lexer for Seek.g4 against
// ANTLR's: an action at the end of a rule that moves the input back, where
// lexing goes on from, and one met before the end, after which the input
// goes back to the token's end.
func TestSeekMatchesANTLR(t *testing.T) {
	backed := 0
	for _, src := range seekInputs() {
		want, wantErrs, wantPanic := lex(aa.NewSeek(antlr.NewInputStream(src)), true)
		got, gotErrs, gotPanic := lex(ag.NewSeekGalopLexer(antlr.NewInputStream(src)), true)
		if fmt.Sprint(got, gotErrs, gotPanic) != fmt.Sprint(want, wantErrs, wantPanic) {
			t.Errorf("%q:\n galop %q %q %q\n ANTLR %q %q %q", src, got, gotErrs, gotPanic, want, wantErrs, wantPanic)
		}
		if strings.Contains(src, "..") {
			backed++
		}
	}
	if backed < 20 {
		t.Errorf("only %d inputs have a number's dots", backed)
	}
}
