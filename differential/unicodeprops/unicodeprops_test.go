// Package unicodeprops checks galop's Go lexers for a grammar of Unicode
// property escapes against ANTLR's Go lexer: the antlr flavor token by token,
// and the native flavor's tokens and errors.
package unicodeprops

import (
	"bufio"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	ua "github.com/martianoff/galop/differential/unicodeprops/antlr"
	un "github.com/martianoff/galop/differential/unicodeprops/native"
)

var inputsPath = flag.String("inputs", "unicodeprops_inputs.txt", "UnicodeProps.g4's inputs: one per line, with Python's backslash escapes (see unescape)")

// inputs are the lines of the inputs file and mutants of them: code points
// inserted (some beyond the BMP), removed or swapped.
func inputs(t *testing.T) []string {
	f, err := os.Open(*inputsPath)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		s, err := unescape(sc.Text())
		if err != nil {
			t.Fatalf("%s: %v", *inputsPath, err)
		}
		lines = append(lines, s)
	}
	r := rand.New(rand.NewSource(1))
	alphabet := []rune("aZ_0 \n@~^.-\u00e9\u00c9\u03c9\u0416\u0661\u0301\u00a0\u200d\u2500\u263a\u6f22\U0001d400\U0001d7d8\U0001f600\U0001f774\U00010400\U00020000\U000e0001\U0010fffd")
	out := append([]string(nil), lines...)
	for k := 0; k < 20; k++ {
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

// everyCodePoint is every code point but the surrogates (which a Go string
// cannot hold), 256 consecutive ones an input, each also with a space
// between code points, so each is lexed on its own too.
func everyCodePoint() []string {
	var out []string
	for lo := 0; lo <= 0x10FFFF; lo += 256 {
		var run, spaced strings.Builder
		for c := lo; c < lo+256; c++ {
			if c >= 0xD800 && c <= 0xDFFF {
				continue
			}
			run.WriteRune(rune(c))
			spaced.WriteRune(rune(c))
			spaced.WriteByte(' ')
		}
		if run.Len() > 0 {
			out = append(out, run.String(), spaced.String())
		}
	}
	return out
}

// unescape decodes the backslash escapes \n, \r, \t, \\, \', \", \xHH,
// \uHHHH and \UHHHHHHHH as Python's unicode_escape codec does, which the
// Python tests read the file with; any other backslash stays.
func unescape(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		digits := map[byte]int{'x': 2, 'u': 4, 'U': 8}[s[i+1]]
		switch {
		case s[i+1] == 'n':
			b.WriteByte('\n')
		case s[i+1] == 'r':
			b.WriteByte('\r')
		case s[i+1] == 't':
			b.WriteByte('\t')
		case s[i+1] == '\\' || s[i+1] == '\'' || s[i+1] == '"':
			b.WriteByte(s[i+1])
		case digits > 0:
			if i+2+digits > len(s) {
				return "", fmt.Errorf("short escape in %q", s)
			}
			v, err := strconv.ParseUint(s[i+2:i+2+digits], 16, 32)
			if err != nil {
				return "", err
			}
			b.WriteRune(rune(v))
			i += digits
		default:
			b.WriteByte(s[i])
			continue
		}
		i++
	}
	return b.String(), nil
}

type recorder struct {
	*antlr.DefaultErrorListener
	errors []string
}

func (r *recorder) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	r.errors = append(r.errors, fmt.Sprintf("%d:%d %s", line, column, msg))
}

// lex runs an ANTLR lexer to EOF: every token, on every channel, and the
// errors it reports; full keeps each token's start and stop, which the native
// flavor does not show.
func lex(l antlr.Lexer, full bool) (tokens, errors []string) {
	rec := &recorder{}
	l.RemoveErrorListeners()
	l.AddErrorListener(rec)
	for {
		t := l.NextToken()
		span := ""
		if full {
			span = fmt.Sprintf(" %d..%d", t.GetStart(), t.GetStop())
		}
		tokens = append(tokens, fmt.Sprintf("%d/%d%s %d:%d %q", t.GetTokenType(), t.GetChannel(),
			span, t.GetLine(), t.GetColumn(), t.GetText()))
		if t.GetTokenType() == antlr.TokenEOF {
			return tokens, rec.errors
		}
	}
}

// native is the native flavor's tokens in input order, every channel, as
// type, channel, line, column and text, and its errors.
func native(src string) (tokens, errors []string) {
	ts := un.UnicodePropsLex(src)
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
	return tokens, errors
}

// compare lexes each input with ANTLR's lexer, galop's antlr flavor and its
// native flavor, which must all agree.
func compare(t *testing.T, ins []string) {
	failures := 0
	for _, src := range ins {
		want, wantErrs := lex(ua.NewUnicodeProps(antlr.NewInputStream(src)), true)
		got, gotErrs := lex(ua.NewUnicodePropsGalopLexer(antlr.NewInputStream(src)), true)
		if fmt.Sprint(got, gotErrs) != fmt.Sprint(want, wantErrs) {
			t.Errorf("antlr flavor, %q:\n galop %q %q\n ANTLR %q %q", src, got, gotErrs, want, wantErrs)
			failures++
		}
		short, _ := lex(ua.NewUnicodeProps(antlr.NewInputStream(src)), false)
		nat, natErrs := native(src)
		if fmt.Sprint(nat, natErrs) != fmt.Sprint(short, wantErrs) {
			t.Errorf("native flavor, %q:\n galop %q %q\n ANTLR %q %q", src, nat, natErrs, short, wantErrs)
			failures++
		}
		if failures >= 10 {
			t.Fatal("too many differences")
		}
	}
}

func TestUnicodePropsMatchesANTLR(t *testing.T) {
	compare(t, inputs(t))
}

func TestEveryCodePointMatchesANTLR(t *testing.T) {
	compare(t, everyCodePoint())
}
