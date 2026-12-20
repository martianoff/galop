// Package vocab checks galop's Go parsers for Voc.g4, a combined grammar
// whose tokenVocab option names VocLexer.g4 and which has no lexer of its
// own, against ANTLR's Go parser. ANTLR's parser takes the vocabulary's token
// types; galop's must too, or the lexer's tokens would mean other tokens to
// it. The antlr flavor must give ANTLR's tree and every error ANTLR reports;
// the native flavor ANTLR's tree where ANTLR reports no error, ANTLR's first
// syntax error where it reports one, and, recovering, ANTLR's tree and
// syntax errors.
package vocab

import (
	"flag"
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	va "github.com/martianoff/galop/differential/vocab/antlr"
	vn "github.com/martianoff/galop/differential/vocab/native"
)

var inputsFile = flag.String("inputs", "voc_inputs.txt", "the inputs, in galop-sample's format: each is its length in bytes on a line, then its text and a newline")

// inputs are the inputs file's and mutants of each: characters inserted,
// removed or swapped.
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
	alphabet := []rune("(), f1")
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

// parsed is prog's tree from ANTLR's parser or, with galop, from the antlr
// flavor's, both reading ANTLR's lexer, with every error (all) and the
// parser's alone (syntax).
func parsed(src string, galop bool) (tree string, all, syntax []string) {
	everything, parserOnly := &recorder{}, &recorder{}
	lx := va.NewVocLexer(antlr.NewInputStream(src))
	lx.RemoveErrorListeners()
	lx.AddErrorListener(everything)
	ts := antlr.NewCommonTokenStream(lx, antlr.TokenDefaultChannel)
	var p interface {
		antlr.Parser
		Prog() va.IProgContext
	}
	if galop {
		p = va.NewVocGalopParser(ts)
	} else {
		p = va.NewVocParser(ts)
	}
	p.RemoveErrorListeners()
	p.AddErrorListener(everything)
	p.AddErrorListener(parserOnly)
	return p.Prog().ToStringTree(nil, p), everything.errs, parserOnly.errs
}

// TestTokenTypes checks that the parsers name the vocabulary's types.
func TestTokenTypes(t *testing.T) {
	for name, got := range map[string]int{"VocParserNUM": va.VocParserNUM, "VocParserID": va.VocParserID, "VocNUM": int(vn.VocNUM), "VocCOMMA": int(vn.VocCOMMA)} {
		want := map[string]int{"VocParserNUM": 2, "VocParserID": 3, "VocNUM": 2, "VocCOMMA": 6}[name]
		if got != want {
			t.Errorf("%s is %d, want %d", name, got, want)
		}
	}
}

func TestVoc(t *testing.T) {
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
		ts := vn.VocLex(src)
		node, err := vn.ParseProg(ts)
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
		root, errs := vn.ParseProgWithRecovery(ts)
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
