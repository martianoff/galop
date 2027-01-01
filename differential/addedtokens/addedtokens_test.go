// Package addedtokens checks galop's Go parsers, both flavors, for
// AddedParser.g4, a parser grammar that adds tokens to those of its lexer,
// AddedLexer.g4, against ANTLR's Go parser: the constants' numbers, and the trees
// and syntax errors, as the lexer gives the tokens and with each '(' that touches
// the name before it made a CALL.
package addedtokens

import (
	"fmt"
	"slices"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	aa "github.com/martianoff/galop/differential/addedtokens/antlr"
	an "github.com/martianoff/galop/differential/addedtokens/native"
)

func TestNumbers(t *testing.T) {
	for name, n := range map[string][2]int{
		"SHARED": {an.AddedSHARED, aa.AddedParserSHARED},
		"CALL":   {an.AddedCALL, aa.AddedParserCALL},
		"INDEX":  {an.AddedINDEX, aa.AddedParserINDEX},
	} {
		if n[0] != n[1] {
			t.Errorf("%s is %d, ANTLR's is %d", name, n[0], n[1])
		}
	}
}

type recorder struct {
	*antlr.DefaultErrorListener
	errs []string
}

func (r *recorder) SyntaxError(_ antlr.Recognizer, _ any, line, col int, msg string, _ antlr.RecognitionException) {
	r.errs = append(r.errs, fmt.Sprintf("line %d:%d %s", line, col, msg))
}

// calls says for which of the tokens of src, from their texts and starts, a '('
// touches the token before it.
func calls(src string, n int, at func(int) (int, string)) []bool {
	out := make([]bool, n)
	for i := 1; i < n; i++ {
		start, text := at(i)
		out[i] = text == "(" && src[start-1] != ' '
	}
	return out
}

type parser interface {
	antlr.Parser
	Prog() aa.IProgContext
}

// antlrParse is the tree and syntax errors of the parser that make makes, with
// touching parentheses made calls if retype is set.
func antlrParse(src string, retype bool, make func(antlr.TokenStream) parser) (string, []string) {
	ts := antlr.NewCommonTokenStream(aa.NewAddedLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel)
	if retype {
		ts.Fill()
		all := ts.GetAllTokens()
		for i, call := range calls(src, len(all), func(i int) (int, string) { return all[i].GetStart(), all[i].GetText() }) {
			if call {
				// A token's type is fixed: another takes its place.
				old := all[i]
				all[i] = antlr.CommonTokenFactoryDEFAULT.Create(old.GetSource(), aa.AddedParserCALL, old.GetText(), old.GetChannel(),
					old.GetStart(), old.GetStop(), old.GetLine(), old.GetColumn())
				all[i].SetTokenIndex(i)
			}
		}
	}
	r := &recorder{}
	p := make(ts)
	p.RemoveErrorListeners()
	p.AddErrorListener(r)
	return p.Prog().ToStringTree(nil, p), r.errs
}

// nativeParse is antlrParse with the native flavor, and how many CALL tokens the
// tree has, by its typed accessor.
func nativeParse(src string, retype bool) (string, []string, int) {
	ts := an.AddedLex(src)
	if retype {
		for i, call := range calls(src, len(ts.Tokens)-1, func(i int) (int, string) { return int(ts.Tokens[i].Start), ts.Text(i) }) {
			if call {
				ts.Tokens[i].Type = an.AddedCALL
			}
		}
	}
	root, errs := an.ParseProgWithRecovery(ts)
	var got []string
	for _, e := range errs {
		got = append(got, e.Error())
	}
	n := 0
	for _, item := range root.AllItem() {
		if item.CALL().Ok() {
			n++
		}
	}
	return root.ToStringTree(), got, n
}

func TestAddedTokens(t *testing.T) {
	// Every input of up to six words.
	inputs, from := []string{""}, 0
	for range 6 {
		shorter := inputs[from:]
		from = len(inputs)
		for _, s := range shorter {
			for _, w := range []string{" f", " (", "(", " )", " $"} {
				inputs = append(inputs, s+w)
			}
		}
	}
	valid, called := 0, 0
	for _, src := range inputs {
		for _, retype := range []bool{false, true} {
			want, errs := antlrParse(src, retype, func(s antlr.TokenStream) parser { return aa.NewAddedParser(s) })
			if len(errs) == 0 {
				valid++
			}
			if got, gotErrs := antlrParse(src, retype, func(s antlr.TokenStream) parser { return aa.NewAddedGalopParser(s) }); got != want || !slices.Equal(gotErrs, errs) {
				t.Fatalf("antlr flavor, %q, retype %t:\n galop %s %q\n ANTLR %s %q", src, retype, got, gotErrs, want, errs)
			}
			got, gotErrs, n := nativeParse(src, retype)
			if got != want || !slices.Equal(gotErrs, errs) {
				t.Fatalf("native flavor, %q, retype %t:\n galop %s %q\n ANTLR %s %q", src, retype, got, gotErrs, want, errs)
			}
			called += n
		}
	}
	if valid < 30 || called < 5000 {
		t.Errorf("%d inputs are valid and %d calls are parsed, want at least 30 and 5000", valid, called)
	}
}
