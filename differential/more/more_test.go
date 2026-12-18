// Package more checks galop's Go lexers and parsers for MoreParser.g4 and
// MoreLexer.g4 against ANTLR's Go ones. In the lexer a more command can run
// into the end of the input (an unterminated string), and ANTLR's EOF token
// then holds the string's text: galop's tokens, trees and error messages must
// show it too.
// The antlr flavor must give ANTLR's tree and every error ANTLR reports; the
// native flavor ANTLR's tree where ANTLR reports no error, ANTLR's first
// syntax error where it reports one, and, recovering, ANTLR's tree and
// syntax errors.
package more

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	ma "github.com/martianoff/galop/differential/more/antlr"
	mn "github.com/martianoff/galop/differential/more/native"
)

var inputsFile = flag.String("inputs", "more_inputs.txt", "the inputs, in galop-sample's format: each is its length in bytes on a line, then its text and a newline")

// inputs are the inputs file's and mutants of each: characters inserted,
// removed or swapped, so that strings open and close at odd places.
func inputs(t *testing.T) []string {
	data, err := os.ReadFile(*inputsFile)
	if err != nil {
		t.Fatal(err)
	}
	var seeds []string
	for i := 0; i < len(data); {
		j := i
		for data[j] != '\n' {
			j++
		}
		n, err := strconv.Atoi(string(data[i:j]))
		if err != nil {
			t.Fatal(err)
		}
		seeds = append(seeds, string(data[j+1:j+1+n]))
		i = j + 1 + n + 1
	}
	r := rand.New(rand.NewSource(1))
	alphabet := []rune("\"> \nab")
	out := append([]string(nil), seeds...)
	for k := 0; k < 30; k++ {
		for _, seed := range seeds {
			s := []rune(seed)
			for n := 1 + r.Intn(3); n > 0; n-- {
				i := r.Intn(len(s) + 1)
				switch r.Intn(3) {
				case 0:
					s = append(s[:i], append([]rune{alphabet[r.Intn(len(alphabet))]}, s[i:]...)...)
				case 1:
					if i < len(s) {
						s = append(s[:i], s[i+1:]...)
					}
				default:
					if i+1 < len(s) {
						s[i], s[i+1] = s[i+1], s[i]
					}
				}
			}
			out = append(out, string(s))
		}
	}
	return out
}

// recorder records the errors reported to it, in order.
type recorder struct {
	*antlr.DefaultErrorListener
	errs []string
}

func (r *recorder) SyntaxError(_ antlr.Recognizer, _ any, line, col int, msg string, _ antlr.RecognitionException) {
	r.errs = append(r.errs, fmt.Sprintf("%d:%d %s", line, col, msg))
}

// parsed is prog's tree from ANTLR's parser or, with galop, from the
// antlr flavor's, with every error (all) and the parser's alone (syntax).
func parsed(src string, galop bool) (tree string, all, syntax []string) {
	everything, parserOnly := &recorder{}, &recorder{}
	var lx antlr.Lexer
	if galop {
		lx = ma.NewMoreGalopLexer(antlr.NewInputStream(src))
	} else {
		lx = ma.NewMoreLexer(antlr.NewInputStream(src))
	}
	lx.RemoveErrorListeners()
	lx.AddErrorListener(everything)
	ts := antlr.NewCommonTokenStream(lx, antlr.TokenDefaultChannel)
	var p interface {
		antlr.Parser
		Prog() ma.IProgContext
	}
	if galop {
		p = ma.NewMoreGalopParser(ts)
	} else {
		p = ma.NewMoreParser(ts)
	}
	p.RemoveErrorListeners()
	p.AddErrorListener(everything)
	p.AddErrorListener(parserOnly)
	return p.Prog().ToStringTree(nil, p), everything.errs, parserOnly.errs
}

func TestMore(t *testing.T) {
	problems, valid := 0, 0
	report := func(format string, args ...any) {
		problems++
		if problems <= 10 {
			t.Errorf(format, args...)
		}
	}
	all := inputs(t)
	for _, src := range all {
		want, wantAll, wantSyntax := parsed(src, false)
		got, gotAll, _ := parsed(src, true)
		if got != want || fmt.Sprint(gotAll) != fmt.Sprint(wantAll) {
			report("antlr flavor, %q:\n galop %s %q\n ANTLR %s %q", src, got, gotAll, want, wantAll)
		}

		ts := mn.MoreLex(src)
		node, err := mn.ParseProg(ts)
		switch {
		case len(wantAll) == 0:
			valid++
			if err != nil || node.ToStringTree() != want {
				report("native, %q: %v %s, want %s", src, err, node.ToStringTree(), want)
			}
		case len(wantSyntax) == 0:
			if err != nil {
				report("native, %q: %v, want no syntax error", src, err)
			}
		case err == nil:
			report("native, %q: no error, want %s", src, wantSyntax[0])
		case err.Error() != "line "+wantSyntax[0]:
			report("native, %q: %v, want line %s", src, err, wantSyntax[0])
		}
		if len(wantSyntax) == 0 {
			continue
		}
		root, errs := mn.ParseProgWithRecovery(ts)
		gotSyntax := make([]string, len(errs))
		for i, e := range errs {
			gotSyntax[i] = fmt.Sprintf("%d:%d %s", e.Line, e.Column, e.Msg)
		}
		if root.ToStringTree() != want || fmt.Sprint(gotSyntax) != fmt.Sprint(wantSyntax) {
			report("native recovery, %q:\n galop %s %q\n ANTLR %s %q", src, root.ToStringTree(), gotSyntax, want, wantSyntax)
		}
	}
	t.Logf("%d inputs (%d valid), %d problems", len(all), valid, problems)
	if valid == 0 {
		t.Error("no valid input")
	}
}

// TestEOFText checks that the native lexer's EOF token holds the text of a
// string the input ends in, as ANTLR's does, and is "<EOF>" otherwise.
func TestEOFText(t *testing.T) {
	for src, want := range map[string]string{"a > b": "<EOF>", "a > b \"open": "\"open", "a > \"": "\""} {
		ts := mn.MoreLex(src)
		last := len(ts.Tokens) - 1
		if got := ts.Text(last); got != want {
			t.Errorf("%q: the EOF token's text is %q, want %q", src, got, want)
		}
		if got := ts.Tokens[last].Text(src); got != want {
			t.Errorf("%q: Token.Text is %q, want %q", src, got, want)
		}
	}
}
