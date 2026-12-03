// Package modes checks galop's Go lexers for Modes.g4, a lexer grammar with
// lexer modes, against ANTLR's Go lexer: the antlr flavor token by token, and
// the native flavor's tokens and errors.
package modes

import (
	"bufio"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	ma "github.com/martianoff/galop/differential/modes/antlr"
	mn "github.com/martianoff/galop/differential/modes/native"
)

var inputsFile = flag.String("inputs", "modes_inputs.txt", "the inputs file: one per line, with Python's backslash escapes (see unescape)")

// inputs are the lines of the inputs file and mutants of each: characters
// inserted, removed or swapped, so that modes are entered and left at odd
// places and some inputs end inside a mode.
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
	alphabet := []rune("<>${}[]:,.'\"\\/#= \n!abz9")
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

// unescape decodes the backslash escapes \n, \t, \\, \' and \" as Python's
// unicode_escape codec does, which the Python tests read the file with; any
// other backslash stays.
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
			case '\\', '\'', '"':
				b.WriteByte(s[i+1])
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

// lex runs an ANTLR lexer to EOF: every token, on every channel, and the
// errors it reports.
func lex(l antlr.Lexer) (tokens, errors []string) {
	rec := &recorder{}
	l.RemoveErrorListeners()
	l.AddErrorListener(rec)
	for {
		t := l.NextToken()
		tokens = append(tokens, fmt.Sprintf("%d/%d %d..%d %d:%d %q", t.GetTokenType(), t.GetChannel(),
			t.GetStart(), t.GetStop(), t.GetLine(), t.GetColumn(), t.GetText()))
		if t.GetTokenType() == antlr.TokenEOF {
			return tokens, rec.errors
		}
	}
}

// native is the native lexer's tokens in input order, every channel, as
// type, channel, line, column and text, and its errors.
func native(src string) (tokens, errors []string) {
	ts := mn.ModesLex(src)
	h := 0
	for i, t := range ts.Tokens {
		for ; h < len(ts.Hidden) && int(ts.Hidden[h].Next) == i; h++ {
			ht := ts.Hidden[h]
			tokens = append(tokens, fmt.Sprintf("%d/%d %d:%d %q", ht.Type, ht.Channel, ht.Line, ht.Column, ts.HiddenText(h)))
		}
		text := ts.Text(i)
		if t.Type == mn.ModesEOF {
			// The native EOF token's text is always "<EOF>"; ANTLR's is the
			// text a more command left pending, if any (see short).
			text = ""
		}
		tokens = append(tokens, fmt.Sprintf("%d/0 %d:%d %q", t.Type, t.Line, t.Column, text))
	}
	for _, e := range ts.Errors {
		errors = append(errors, fmt.Sprintf("%d:%d %s", e.Line, e.Column, e.Msg))
	}
	return tokens, errors
}

// short is tokens without their start and stop, as native shows them, and
// the EOF token without its text: ANTLR's EOF token holds the text a more
// command left pending when the input ends inside a token (`'it` in Modes.g4's
// QUOTED mode), where the native lexer's is always "<EOF>".
func short(l antlr.Lexer) (tokens, errors []string) {
	rec := &recorder{}
	l.RemoveErrorListeners()
	l.AddErrorListener(rec)
	for {
		t := l.NextToken()
		text := t.GetText()
		if t.GetTokenType() == antlr.TokenEOF {
			text = ""
		}
		tokens = append(tokens, fmt.Sprintf("%d/%d %d:%d %q", t.GetTokenType(), t.GetChannel(), t.GetLine(), t.GetColumn(), text))
		if t.GetTokenType() == antlr.TokenEOF {
			return tokens, rec.errors
		}
	}
}

func TestLexersMatchANTLR(t *testing.T) {
	ins := inputs(t)
	withErrors := 0
	for _, src := range ins {
		want, wantErrs := lex(ma.NewModes(antlr.NewInputStream(src)))
		got, gotErrs := lex(ma.NewModesGalopLexer(antlr.NewInputStream(src)))
		if fmt.Sprint(got, gotErrs) != fmt.Sprint(want, wantErrs) {
			t.Errorf("antlr flavor, %q:\n galop %q %q\n ANTLR %q %q", src, got, gotErrs, want, wantErrs)
		}
		wantShort, _ := short(ma.NewModes(antlr.NewInputStream(src)))
		nat, natErrs := native(src)
		if fmt.Sprint(nat, natErrs) != fmt.Sprint(wantShort, wantErrs) {
			t.Errorf("native flavor, %q:\n galop %q %q\n ANTLR %q %q", src, nat, natErrs, wantShort, wantErrs)
		}
		if len(wantErrs) > 0 {
			withErrors++
		}
	}
	if withErrors < len(ins)/10 {
		t.Errorf("only %d of %d inputs have token recognition errors", withErrors, len(ins))
	}
}
