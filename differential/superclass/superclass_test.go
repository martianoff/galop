// Package superclass checks galop's Go lexers for a lexer grammar with a
// superClass option against ANTLR's Go lexer. The grammar is Actions.g4
// (see //differential/actions) with superClass = ActionsBase. In the antlr
// flavors the superclass overrides NextToken, so galop's lexer must lex
// through BaseLexer's token loop as ANTLR's does: the tokens, the errors,
// what the grammar's actions logged and what the superclass saw must be
// ANTLR's. The native lexer's superclass only adds members; its tokens
// must be those of ANTLR's lexer for Actions.g4 itself.
package superclass

import (
	"bufio"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	plain "github.com/martianoff/galop/differential/actions/antlr"
	"github.com/martianoff/galop/differential/streams"
	aa "github.com/martianoff/galop/differential/superclass/antlr"
	ag "github.com/martianoff/galop/differential/superclass/galop"
	an "github.com/martianoff/galop/differential/superclass/native"
)

var inputsFile = flag.String("inputs", "../actions/actions_inputs.txt", "the inputs file: one per line, with backslash escapes \\n, \\t and \\\\")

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
		lines = append(lines, strings.NewReplacer(`\n`, "\n", `\t`, "\t", `\\`, `\`).Replace(sc.Text()))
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

type recorder struct {
	*antlr.DefaultErrorListener
	errors []string
}

func (r *recorder) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	r.errors = append(r.errors, fmt.Sprintf("%d:%d %s", line, column, msg))
}

// lex runs an ANTLR lexer to EOF, or to a panic (popMode with no saved
// mode): every token, on every channel, and the errors it reports.
func lex(l antlr.Lexer) (tokens, errors []string, panicked string) {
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
		tokens = append(tokens, fmt.Sprintf("%d/%d %d..%d %d:%d %q", t.GetTokenType(), t.GetChannel(),
			t.GetStart(), t.GetStop(), t.GetLine(), t.GetColumn(), t.GetText()))
		if t.GetTokenType() == antlr.TokenEOF {
			return tokens, rec.errors, ""
		}
	}
}

// native is the native lexer's tokens in input order, every channel, as
// (type, channel, start, stop, line, column, text), and its errors.
func native(src string) (tokens, errors []string) {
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
	return tokens, errors
}

// TestLexerReadsStreamsAsANTLR checks the antlr flavor's lexer on streams
// that change what LA returns or the tokens' texts.
func TestLexerReadsStreamsAsANTLR(t *testing.T) {
	for _, src := range inputs(t) {
		for _, s := range streams.All {
			ref := aa.NewActions(s.New(src))
			want, wantErrs, wantPanic := lex(ref)
			gal := ag.NewActionsGalopLexer(s.New(src))
			got, gotErrs, gotPanic := lex(gal)
			if fmt.Sprint(got, gotErrs, gotPanic, gal.Log, gal.Seen, gal.Skips) != fmt.Sprint(want, wantErrs, wantPanic, ref.Log, ref.Seen, ref.Skips) {
				t.Errorf("%s, %q:\n galop %q %q %q\n       log %q\n ANTLR %q %q %q\n       log %q", s.Name, src, got, gotErrs, gotPanic, gal.Log, want, wantErrs, wantPanic, ref.Log)
			}
		}
	}
}

func TestLexersMatchANTLR(t *testing.T) {
	ins := inputs(t)
	inserted := 0
	for _, src := range ins {
		ref := aa.NewActions(antlr.NewInputStream(src))
		want, wantErrs, wantPanic := lex(ref)
		gal := ag.NewActionsGalopLexer(antlr.NewInputStream(src))
		got, gotErrs, gotPanic := lex(gal)
		if fmt.Sprint(got, gotErrs, gotPanic, gal.Log, gal.Seen, gal.Skips) != fmt.Sprint(want, wantErrs, wantPanic, ref.Log, ref.Seen, ref.Skips) {
			t.Errorf("antlr flavor, %q:\n galop %q %q %q\n       log %q\n       seen %q, %d skips\n ANTLR %q %q %q\n       log %q\n       seen %q, %d skips",
				src, got, gotErrs, gotPanic, gal.Log, gal.Seen, gal.Skips, want, wantErrs, wantPanic, ref.Log, ref.Seen, ref.Skips)
		}
		if strings.Contains(fmt.Sprint(want), `";"`) {
			inserted++
		}
		if wantPanic != "" {
			continue
		}
		// The native lexer's superclass changes nothing about its tokens.
		_, plainErrs, _ := lex(plain.NewActions(antlr.NewInputStream(src)))
		short := plainTokens(src)
		nat, natErrs := native(src)
		if fmt.Sprint(nat, natErrs) != fmt.Sprint(short, plainErrs) {
			t.Errorf("native flavor, %q:\n galop %q %q\n ANTLR %q %q", src, nat, natErrs, short, plainErrs)
		}
	}
	if inserted < len(ins)/20 {
		t.Errorf("of %d inputs, only %d have a token the superclass inserted", len(ins), inserted)
	}
	if l := an.NewActionsLexer(); l.Made != 0 {
		t.Errorf("a new native lexer's superclass has Made %d, not 0", l.Made)
	}
}

// plainTokens is the tokens of ANTLR's lexer for Actions.g4 without a
// superclass, in native's form.
func plainTokens(src string) []string {
	l := plain.NewActions(antlr.NewInputStream(src))
	l.RemoveErrorListeners()
	var out []string
	for {
		t := l.NextToken()
		out = append(out, fmt.Sprintf("%d/%d %d:%d %q", t.GetTokenType(), t.GetChannel(), t.GetLine(), t.GetColumn(), t.GetText()))
		if t.GetTokenType() == antlr.TokenEOF {
			return out
		}
	}
}

// TestSeekMatchesANTLR checks the antlr flavor's lexer for Seek.g4 with the
// superclass against ANTLR's: an action at the end of a rule that moves the
// input back, where lexing goes on from, and one met before the end, after
// which the input goes back to the token's end.
func TestSeekMatchesANTLR(t *testing.T) {
	base := []string{"1..10", "1..", "12 .. 3..4..5", "1...2", "a1..b\n2..", "<a> <ab> <a", "<a>..<b>1..<c>", "..1..\n..", "9..9..9 <z>"}
	r := rand.New(rand.NewSource(2))
	alphabet := []rune("0123..456789..<>ab \n")
	for k := 0; k < 200; k++ {
		rs := make([]rune, 1+r.Intn(12))
		for i := range rs {
			rs[i] = alphabet[r.Intn(len(alphabet))]
		}
		base = append(base, string(rs))
	}
	for _, src := range base {
		ref := aa.NewSeek(antlr.NewInputStream(src))
		want, wantErrs, wantPanic := lex(ref)
		gal := ag.NewSeekGalopLexer(antlr.NewInputStream(src))
		got, gotErrs, gotPanic := lex(gal)
		if fmt.Sprint(got, gotErrs, gotPanic, gal.Seen, gal.Skips) != fmt.Sprint(want, wantErrs, wantPanic, ref.Seen, ref.Skips) {
			t.Errorf("%q:\n galop %q %q %q\n       seen %q, %d skips\n ANTLR %q %q %q\n       seen %q, %d skips",
				src, got, gotErrs, gotPanic, gal.Seen, gal.Skips, want, wantErrs, wantPanic, ref.Seen, ref.Skips)
		}
	}
}
