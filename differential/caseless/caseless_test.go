// Package caseless checks that galop's antlr-flavor Go lexer reads its input
// through the CharStream it is given, as ANTLR's lexer does: through a stream
// that overrides LA to change the input's case (ANTLR's documented
// CaseChangingStream), the tokens, errors and trees of Caseless.g4 must be
// ANTLR's, with token texts in the input's own case.
package caseless

import (
	"bufio"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"
	"unicode"

	"github.com/antlr4-go/antlr/v4"

	ca "github.com/martianoff/galop/differential/caseless/antlr"
)

var inputsFile = flag.String("inputs", "caseless_inputs.txt", "the inputs file: one per line, with Python's backslash escapes (see unescape)")

// CaseChangingStream is ANTLR's documented way to lex case insensitively
// (doc/resources/case_changing_stream.go in ANTLR's repository): LA returns
// each character upper- or lower-cased, everything else is the wrapped
// stream's, so token texts keep the input's case.
type CaseChangingStream struct {
	antlr.CharStream
	upper bool
}

func (is *CaseChangingStream) LA(offset int) int {
	in := is.CharStream.LA(offset)
	if in < 0 {
		return in
	}
	if is.upper {
		return int(unicode.ToUpper(rune(in)))
	}
	return int(unicode.ToLower(rune(in)))
}

// inputs are the inputs file's lines and mutants of each: characters
// inserted, removed, swapped or changed in case.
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
	alphabet := []rune("aAxX0f'; =<>()\n_ü")
	out := append([]string(nil), lines...)
	for k := 0; k < 40; k++ {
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
					if i+1 < len(rs) {
						rs[i], rs[i+1] = rs[i+1], rs[i]
					}
				default:
					if i < len(rs) {
						if unicode.IsUpper(rs[i]) {
							rs[i] = unicode.ToLower(rs[i])
						} else {
							rs[i] = unicode.ToUpper(rs[i])
						}
					}
				}
			}
			out = append(out, string(rs))
		}
	}
	return out
}

// unescape decodes the backslash escapes \n, \t, \r, \\, \' and \" as
// Python's unicode_escape codec does, which the Python tests read the file
// with; any other backslash stays.
func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			switch c := s[i+1]; c {
			case 'n', 't', 'r':
				b.WriteByte(map[byte]byte{'n': '\n', 't': '\t', 'r': '\r'}[c])
				i++
				continue
			case '\\', '\'', '"':
				b.WriteByte(c)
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

// stream is src as ANTLR's InputStream, or wrapped in a CaseChangingStream
// that upper-cases (how "upper") or lower-cases ("lower").
func stream(src, how string) antlr.CharStream {
	in := antlr.NewInputStream(src)
	switch how {
	case "upper", "lower":
		return &CaseChangingStream{in, how == "upper"}
	}
	return in
}

// lexed is every token, on every channel, and every lexical error of ANTLR's
// lexer or, with galop, the antlr flavor's, reading src as stream reads it.
func lexed(src, how string, galop bool) (tokens, errors []string) {
	var l antlr.Lexer
	if galop {
		l = ca.NewCaselessGalopLexer(stream(src, how))
	} else {
		l = ca.NewCaselessLexer(stream(src, how))
	}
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

// parsed is prog's tree from ANTLR's lexer and parser or, with galop, from
// the antlr flavor's, with every error, the lexer's and the parser's.
func parsed(src, how string, galop bool) (tree string, errors []string) {
	rec := &recorder{}
	var lx antlr.Lexer
	if galop {
		lx = ca.NewCaselessGalopLexer(stream(src, how))
	} else {
		lx = ca.NewCaselessLexer(stream(src, how))
	}
	lx.RemoveErrorListeners()
	lx.AddErrorListener(rec)
	ts := antlr.NewCommonTokenStream(lx, antlr.TokenDefaultChannel)
	var p interface {
		antlr.Parser
		Prog() ca.IProgContext
	}
	if galop {
		p = ca.NewCaselessGalopParser(ts)
	} else {
		p = ca.NewCaselessParser(ts)
	}
	p.RemoveErrorListeners()
	p.AddErrorListener(rec)
	return p.Prog().ToStringTree(nil, p), rec.errors
}

func TestCaseChangingStream(t *testing.T) {
	problems, valid := 0, 0
	report := func(format string, args ...any) {
		problems++
		if problems <= 10 {
			t.Errorf(format, args...)
		}
	}
	all := inputs(t)
	for _, src := range all {
		for _, how := range []string{"upper", "lower", "plain"} {
			wantTokens, wantErrors := lexed(src, how, false)
			gotTokens, gotErrors := lexed(src, how, true)
			if fmt.Sprint(gotTokens, gotErrors) != fmt.Sprint(wantTokens, wantErrors) {
				report("%s, %q: tokens\n galop %q %q\n ANTLR %q %q", how, src, gotTokens, gotErrors, wantTokens, wantErrors)
				continue
			}
			want, wantAll := parsed(src, how, false)
			got, gotAll := parsed(src, how, true)
			if got != want || fmt.Sprint(gotAll) != fmt.Sprint(wantAll) {
				report("%s, %q: tree\n galop %s %q\n ANTLR %s %q", how, src, got, gotAll, want, wantAll)
			}
			if how == "upper" && len(wantAll) == 0 {
				valid++
			}
		}
	}
	t.Logf("%d inputs (%d valid upper-cased), %d problems", len(all), valid, problems)
	if valid == 0 {
		t.Error("no input is valid upper-cased")
	}
}

// TestPositionKept checks that reading a stream through LA leaves it where
// it was: a lexer made on a stream already moved on starts lexing there, as
// ANTLR's does.
func TestPositionKept(t *testing.T) {
	first := func(galop bool) string {
		in := &CaseChangingStream{antlr.NewInputStream("from select"), true}
		in.Seek(5)
		var l antlr.Lexer
		if galop {
			l = ca.NewCaselessGalopLexer(in)
		} else {
			l = ca.NewCaselessLexer(in)
		}
		tok := l.NextToken()
		return fmt.Sprintf("%d %d..%d %q", tok.GetTokenType(), tok.GetStart(), tok.GetStop(), tok.GetText())
	}
	if got, want := first(true), first(false); got != want || want != fmt.Sprintf("%d 5..10 %q", ca.CaselessLexerSELECT, "select") {
		t.Errorf("first token %s, ANTLR's %s", got, want)
	}
}
