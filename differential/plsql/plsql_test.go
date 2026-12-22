package plsql

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	"github.com/martianoff/galop/differential/corpus"
	"github.com/martianoff/galop/differential/plsql/input"
	"github.com/martianoff/galop/differential/plsql/native"
)

var grammar = flag.String("grammar", "", "PlSqlLexer.g4, by runfiles location or path")

// inputs are the gates' input and mutants of each script: characters
// inserted, removed or swapped, which make unknown characters, unfinished
// strings and comments, and keywords cut short or run into names.
func inputs(t *testing.T) []string {
	t.Helper()
	g, err := os.ReadFile(corpus.Locate(*grammar))
	if err != nil {
		t.Fatal(err)
	}
	keywords := input.Keywords(string(g))
	if len(keywords) < 1000 {
		t.Fatalf("%d keywords in the grammar", len(keywords))
	}
	srcs := input.Input(keywords, input.Files, input.Lines)
	r := rand.New(rand.NewSource(1))
	alphabet := []rune("#<>/[]{}()\"'!~%^*+@.$=:q_az09AZ \n\té😀")
	out := append([]string(nil), srcs...)
	for _, s := range srcs {
		rs := []rune(s)
		for n := 1 + r.Intn(20); n > 0; n-- {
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
	return out
}

type recorder struct {
	*antlr.DefaultErrorListener
	errors []string
}

func (r *recorder) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	r.errors = append(r.errors, fmt.Sprintf("%d:%d %s", line, column, msg))
}

// lex runs an ANTLR lexer to EOF: every token, on every channel, in full
// and as the native lexer gives them (no start and stop), and its errors.
func lex(l antlr.Lexer) (tokens, short, errors []string) {
	rec := &recorder{}
	l.RemoveErrorListeners()
	l.AddErrorListener(rec)
	for {
		t := l.NextToken()
		tokens = append(tokens, fmt.Sprintf("%d/%d %d..%d %d:%d %q", t.GetTokenType(), t.GetChannel(),
			t.GetStart(), t.GetStop(), t.GetLine(), t.GetColumn(), t.GetText()))
		short = append(short, fmt.Sprintf("%d/%d %d:%d %q", t.GetTokenType(), t.GetChannel(), t.GetLine(), t.GetColumn(), t.GetText()))
		if t.GetTokenType() == antlr.TokenEOF {
			return tokens, short, rec.errors
		}
	}
}

// nativeTokens is the native lexer's tokens in input order, every channel,
// and its errors.
func nativeTokens(src string) (tokens, errors []string) {
	ts := native.PlSqlLex(src)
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

// TestLexersMatchANTLR checks both flavors of galop's lexer against ANTLR's
// on the gates' input, with which the gates check nothing but time, and on
// mutants of it.
func TestLexersMatchANTLR(t *testing.T) {
	errs := 0
	for _, src := range inputs(t) {
		want, wantShort, wantErrs := lex(NewPlSqlLexer(antlr.NewInputStream(src)))
		got, _, gotErrs := lex(NewPlSqlGalopLexer(antlr.NewInputStream(src)))
		if fmt.Sprint(got, gotErrs) != fmt.Sprint(want, wantErrs) {
			t.Errorf("antlr flavor, %q:\n galop %q\n       %q\n ANTLR %q\n       %q", src, got, gotErrs, want, wantErrs)
		}
		nat, natErrs := nativeTokens(src)
		if fmt.Sprint(nat, natErrs) != fmt.Sprint(wantShort, wantErrs) {
			t.Errorf("native flavor, %q:\n galop %q\n       %q\n ANTLR %q\n       %q", src, nat, natErrs, wantShort, wantErrs)
		}
		errs += len(wantErrs)
	}
	if errs == 0 {
		t.Error("no input has a token recognition error")
	}
}
