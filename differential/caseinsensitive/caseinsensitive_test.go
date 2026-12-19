// Package caseinsensitive checks galop's Go lexers for grammars with the
// caseInsensitive option against ANTLR's Go lexer: the antlr flavor token by
// token, and the native flavor's tokens and errors.
package caseinsensitive

import (
	"bufio"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/antlr4-go/antlr/v4"

	ca "github.com/martianoff/galop/differential/caseinsensitive/antlr"
	cn "github.com/martianoff/galop/differential/caseinsensitive/native"
)

var (
	ciInputs     = flag.String("inputs", "caseinsensitive_inputs.txt", "CaseInsensitive.g4's inputs: one per line, with Python's backslash escapes (see unescape)")
	sqliteInputs = flag.String("sqlite", "sqlite_inputs.txt", "SQLiteLexer.g4's inputs, in the same form")
)

// inputs are the lines of an inputs file, each also with its letters'
// case flipped, and mutants of them: characters inserted, removed, swapped
// or their case flipped.
func inputs(t *testing.T, path string) []string {
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var lines []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		s, err := unescape(sc.Text())
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		lines = append(lines, s, strings.Map(flip, s))
	}
	r := rand.New(rand.NewSource(1))
	alphabet := []rune("aAzZkK_09 \n'\"-/*.$@#%&+!?\u00e9\u00c9\u00df\u03c3\u03c2\u03a3\u0131\u0130\u212a\u01c5")
	out := append([]string(nil), lines...)
	for k := 0; k < 20; k++ {
		for _, s := range lines {
			rs := []rune(s)
			for n := 1 + r.Intn(3); n > 0; n-- {
				i := r.Intn(len(rs) + 1)
				switch r.Intn(4) {
				case 0:
					rs = append(rs[:i], append([]rune{alphabet[r.Intn(len(alphabet))]}, rs[i:]...)...)
				case 1:
					if i < len(rs) {
						rs = append(rs[:i], rs[i+1:]...)
					}
				case 2:
					if i < len(rs) {
						rs[i] = flip(rs[i])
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

// flip is r in the other case, if it has one.
func flip(r rune) rune {
	if unicode.IsUpper(r) {
		return unicode.ToLower(r)
	}
	return unicode.ToUpper(r)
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

// The native flavor's tokens in input order, every channel, as type,
// channel, line, column and text, and its errors; each grammar's native lexer
// has its own types.

func caseInsensitiveNative(src string) (tokens, errors []string) {
	ts := cn.CaseInsensitiveLex(src)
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

func sqliteNative(src string) (tokens, errors []string) {
	ts := cn.SQLiteLex(src)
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
func compare(t *testing.T, ins []string, antlrLexer, galopLexer func(antlr.CharStream) antlr.Lexer, native func(string) ([]string, []string)) {
	for _, src := range ins {
		want, wantErrs := lex(antlrLexer(antlr.NewInputStream(src)), true)
		got, gotErrs := lex(galopLexer(antlr.NewInputStream(src)), true)
		if fmt.Sprint(got, gotErrs) != fmt.Sprint(want, wantErrs) {
			t.Errorf("antlr flavor, %q:\n galop %q %q\n ANTLR %q %q", src, got, gotErrs, want, wantErrs)
		}
		short, _ := lex(antlrLexer(antlr.NewInputStream(src)), false)
		nat, natErrs := native(src)
		if fmt.Sprint(nat, natErrs) != fmt.Sprint(short, wantErrs) {
			t.Errorf("native flavor, %q:\n galop %q %q\n ANTLR %q %q", src, nat, natErrs, short, wantErrs)
		}
	}
}

func TestCaseInsensitiveMatchesANTLR(t *testing.T) {
	compare(t, inputs(t, *ciInputs),
		func(in antlr.CharStream) antlr.Lexer { return ca.NewCaseInsensitive(in) },
		func(in antlr.CharStream) antlr.Lexer { return ca.NewCaseInsensitiveGalopLexer(in) },
		caseInsensitiveNative)
}

func TestSQLiteMatchesANTLR(t *testing.T) {
	compare(t, inputs(t, *sqliteInputs),
		func(in antlr.CharStream) antlr.Lexer { return ca.NewSQLiteLexer(in) },
		func(in antlr.CharStream) antlr.Lexer { return ca.NewSQLiteGalopLexer(in) },
		sqliteNative)
}
