// Package irreducible checks the fail-fast parse functions of galop's Go
// parsers for Loops.g4, in both flavors, against ANTLR's parser. A decision
// there has a lookahead automaton whose loops are entered at more than one
// state, which some Go releases compile wrongly where goto writes them
// (golang/go#75569).
package irreducible

import (
	"fmt"
	"math/rand"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/antlr4-go/antlr/v4"

	la "github.com/martianoff/galop/differential/irreducible/antlr"
	ln "github.com/martianoff/galop/differential/irreducible/native"
)

// inputs are the sentences of loops_inputs.txt: each its length on a line of
// its own, then the sentence.
func inputs(t *testing.T) (out []string) {
	data, err := os.ReadFile("loops_inputs.txt")
	if err != nil {
		t.Fatal(err)
	}
	for rest := strings.ReplaceAll(string(data), "\r\n", "\n"); rest != ""; {
		size, after, _ := strings.Cut(rest, "\n")
		n, err := strconv.Atoi(size)
		if err != nil {
			t.Fatal(err)
		}
		out, rest = append(out, after[:n]), after[n+1:]
	}
	return out
}

type firstError struct {
	*antlr.DefaultErrorListener
	msg string
}

func (l *firstError) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	if l.msg == "" {
		l.msg = fmt.Sprintf("line %d:%d %s", line, column, msg)
	}
}

// antlrParse is the tree of ANTLR's parse of src, or its first syntax error.
func antlrParse(src string) string {
	l := &firstError{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	p := la.NewLoopsParser(antlr.NewCommonTokenStream(la.NewLoopsLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(l)
	tree := p.Prog()
	if l.msg != "" {
		return l.msg
	}
	return tree.ToStringTree(nil, p)
}

func native(src string) string {
	root, err := ln.ParseProg(ln.LoopsLex(src))
	if err != nil {
		return err.Error()
	}
	return root.ToStringTree()
}

func antlrFlavor(src string) string {
	p := la.NewLoopsGalopParser(antlr.NewCommonTokenStream(la.NewLoopsGalopLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	tree, err := p.ParseProg()
	if err != nil {
		return err.Error()
	}
	return tree.ToStringTree(nil, p)
}

// check compares both flavors' parse of src with ANTLR's. A parse that takes
// ten seconds is taken to never return, and ends the test.
func check(t *testing.T, src string) string {
	t.Helper()
	want := antlrParse(src)
	for _, f := range []struct {
		name  string
		parse func(string) string
	}{{"native", native}, {"antlr", antlrFlavor}} {
		done := make(chan string, 1)
		go func() { done <- f.parse(src) }()
		select {
		case got := <-done:
			if got != want {
				t.Errorf("%s flavor, %q:\n galop %s\n ANTLR %s", f.name, src, got, want)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s flavor, %q: ParseProg has not returned after 10 seconds", f.name, src)
		}
	}
	return want
}

func TestFixedInputs(t *testing.T) {
	valid := 0
	for _, src := range inputs(t) {
		if strings.HasPrefix(check(t, src), "(") {
			valid++
		}
	}
	if valid < 5 {
		t.Errorf("only %d fixed inputs are valid", valid)
	}
}

// TestRandomInputs parses r1 and r3 with random r5 in them, which the
// decision's automaton reads through, and mutants of those.
func TestRandomInputs(t *testing.T) {
	r := rand.New(rand.NewSource(1))
	r5 := func() string {
		if r.Intn(4) == 0 {
			return "d"
		}
		var b strings.Builder
		for n := 1 + r.Intn(6); n > 0; n-- {
			b.WriteString([]string{"; c b ", "c "}[r.Intn(2)])
		}
		return b.String() + []string{"d c c", "a", "a a a"}[r.Intn(3)] + " c a"
	}
	valid := 0
	const parses = 4000
	for i := 0; i < parses && !t.Failed(); i++ {
		w := r5() + " a " + r5() + " ;"
		for n := r.Intn(4); n > 0; n-- {
			w += " " + r5()
			if r.Intn(3) == 0 {
				w += " b b c c a"
			}
		}
		toks := strings.Fields(w + []string{" ;", " c ;"}[r.Intn(2)])
		if i%3 == 0 {
			toks[r.Intn(len(toks))] = string("abcd;"[r.Intn(5)])
		}
		if strings.HasPrefix(check(t, strings.Join(toks, " ")), "(") {
			valid++
		}
	}
	t.Logf("%d inputs, %d valid", parses, valid)
	if !t.Failed() && valid < parses/3 {
		t.Errorf("only %d of %d inputs are valid", valid, parses)
	}
}
