// Package rscode checks galop's Rust parsers of grammars with code against
// ANTLR's Go parsers of their twins with Go code: RsAttrs.g4 against
// differential/attrs/Attrs.g4 (rule arguments, return values, locals,
// @init, @after, actions and attribute references) and RsPreds.g4 against
// differential/preds/Preds.g4 (semantic predicates and actions). On the
// programs those grammars' tests parse and mutants of them, the Rust
// actions must record what the Go ones do, in the same order, and the
// parses must build ANTLR's trees and report ANTLR's syntax errors; a parse
// that stops at its first error must report ANTLR's first, with the
// actions before it run. The tree's merged_errors must list the lexer's
// errors among the syntax errors as ANTLR's listeners get them. Each ANTLR
// parser starts with empty DFAs, as galop's parser of a grammar with code
// does.
package rscode

import (
	"bytes"
	"flag"
	"fmt"
	"math/rand"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	aa "github.com/martianoff/galop/differential/attrs/antlr"
	"github.com/martianoff/galop/differential/corpus"
	pa "github.com/martianoff/galop/differential/preds/antlr"
)

var (
	attrsDump = flag.String("attrs_dump", "", "RsAttrs.g4's dump program, code_dump.rs (runfiles location)")
	predsDump = flag.String("preds_dump", "", "RsPreds.g4's dump program, code_dump.rs with feature preds (runfiles location)")
)

// result is what a parse of a program gave.
type result struct {
	// count is prog's count, -1 for Preds.g4.
	count  int
	trace  []string
	tree   string
	errors []string
	// merged are the lexer's errors and the syntax errors, in the order
	// ANTLR reports them.
	merged []string
	// first is how long the trace was at the first error.
	first int
	// firstTrace, firstErr and firstCount are what a parse that stops at
	// its first error gave: its trace, its error ("" for none), and prog's
	// count (-1 for an error).
	firstTrace []string
	firstErr   string
	firstCount int
}

// listener records the syntax errors a parser reports, and how long the
// trace was at the first, and adds them to merged.
type listener struct {
	antlr.DefaultErrorListener
	trace  func() int
	msgs   []string
	first  int
	merged *[]string
}

func (l *listener) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	if len(l.msgs) == 0 {
		l.first = l.trace()
	}
	l.msgs = append(l.msgs, fmt.Sprintf("line %d:%d %s", line, column, msg))
	*l.merged = append(*l.merged, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

// lexLog adds the errors a lexer reports to merged.
type lexLog struct {
	antlr.DefaultErrorListener
	merged *[]string
}

func (l *lexLog) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	*l.merged = append(*l.merged, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

// stream is a token stream over lexer, which reports its errors to merged
// as the parser reads.
func stream(lexer antlr.Lexer, merged *[]string) antlr.TokenStream {
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(&lexLog{merged: merged})
	return antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
}

// fresh gives p, a generated parser around base, empty DFAs, as in a fresh
// process. Its prediction evaluates predicates with p's Sempred.
func fresh(p antlr.Parser, base *antlr.BaseParser) {
	atn := p.GetATN()
	dfas := make([]*antlr.DFA, len(atn.DecisionToState))
	for i, ds := range atn.DecisionToState {
		dfas[i] = antlr.NewDFA(ds, i)
	}
	base.Interpreter = antlr.NewParserATNSimulator(p, atn, dfas, antlr.NewPredictionContextCache())
}

// antlrAttrs is ANTLR's parse of src with Attrs.g4, whose result's first
// error and the trace before it are what a parse that stops there gives.
func antlrAttrs(src string) result {
	aa.Trace = nil
	merged := []string{}
	p := aa.NewAttrsParser(stream(aa.NewAttrsLexer(antlr.NewInputStream(src)), &merged))
	fresh(p, p.BaseParser)
	p.RemoveErrorListeners()
	l := &listener{trace: func() int { return len(aa.Trace) }, merged: &merged}
	p.AddErrorListener(l)
	ctx := p.Prog(5)
	return withFirst(result{count: ctx.GetCount(), trace: aa.Trace, tree: ctx.ToStringTree(nil, p), errors: l.msgs, merged: merged, first: l.first})
}

// antlrPreds is ANTLR's parse of src with Preds.g4, like antlrAttrs.
func antlrPreds(src string) result {
	pa.Trace = nil
	pa.Keywords = map[string]bool{}
	pa.Plus = true
	merged := []string{}
	p := pa.NewPredsParser(stream(pa.NewPredsLexer(antlr.NewInputStream(src)), &merged))
	fresh(p, p.BaseParser)
	p.RemoveErrorListeners()
	l := &listener{trace: func() int { return len(pa.Trace) }, merged: &merged}
	p.AddErrorListener(l)
	ctx := p.Prog()
	return withFirst(result{count: -1, trace: pa.Trace, tree: ctx.ToStringTree(nil, p), errors: l.msgs, merged: merged, first: l.first})
}

// withFirst sets what a parse that stops at the first error gives.
func withFirst(r result) result {
	r.firstTrace, r.firstCount = r.trace, r.count
	if len(r.errors) > 0 {
		r.firstTrace, r.firstErr, r.firstCount = r.trace[:r.first], r.errors[0], -1
	}
	return r
}

// rustParses runs a dump program over srcs and reads what it wrote (see
// code_dump.rs).
func rustParses(t *testing.T, dump string, srcs []string) []result {
	t.Helper()
	dir := t.TempDir()
	in := filepath.Join(dir, "inputs.txt")
	if err := corpus.WriteSamples(in, srcs); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(corpus.Locate(dump), in).Output()
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			t.Fatalf("%s: %v\n%s", filepath.Base(dump), err, e.Stderr)
		}
		t.Fatal(err)
	}
	next := func() string {
		nl := bytes.IndexByte(out, '\n')
		n, err := strconv.Atoi(string(out[:nl]))
		if err != nil {
			t.Fatalf("dump output: %v", err)
		}
		s := string(out[nl+1 : nl+1+n])
		out = out[nl+1+n+1:]
		return s
	}
	number := func() int {
		n, err := strconv.Atoi(next())
		if err != nil {
			t.Fatalf("dump output: %v", err)
		}
		return n
	}
	list := func() []string {
		var ss []string
		for i := number(); i > 0; i-- {
			ss = append(ss, next())
		}
		return ss
	}
	rs := make([]result, len(srcs))
	for i := range rs {
		r := &rs[i]
		r.count, r.trace, r.tree, r.errors, r.merged = number(), list(), next(), list(), list()
		r.firstTrace, r.firstErr, r.firstCount = list(), next(), number()
	}
	if len(out) > 0 {
		t.Fatalf("dump output: %d bytes past the last input", len(out))
	}
	return rs
}

// predicateTexts are the predicates of RsPreds.g4 whose failures ANTLR
// reports with their text (those without a fail option), and the texts of
// Preds.g4's in their place.
var predicateTexts = strings.NewReplacer(
	"{self.keywords.contains(&self.text_at(1))}?", "{Keywords[p.la(1)]}?",
	"{!self.keywords.contains(&self.text_at(1))}?", "{!Keywords[p.la(1)]}?",
	"{self.text_at(1) != \"stop\"}?", "{p.la(1) != \"stop\"}?",
	"{self.text_at(1) != \"e\"}?", "{p.la(1) != \"e\"}?",
	"{self.text_at(1) != \";\"}?", "{p.la(1) != \";\"}?",
	"{!self.minus}?", "{Plus}?",
	"{self.adjacent()}?", "{p.adjacent()}?",
)

// normalize puts Preds.g4's predicate texts in r's messages.
func normalize(r result) result {
	r.errors = slices.Clone(r.errors)
	for i, e := range r.errors {
		r.errors[i] = predicateTexts.Replace(e)
	}
	r.merged = slices.Clone(r.merged)
	for i, e := range r.merged {
		r.merged[i] = predicateTexts.Replace(e)
	}
	r.firstErr = predicateTexts.Replace(r.firstErr)
	return r
}

// compare reports where got, galop's parse of src, differs from want,
// ANTLR's; it says whether they agree.
func compare(t *testing.T, name, src string, got, want result) bool {
	t.Helper()
	ok := true
	if !slices.Equal(got.trace, want.trace) {
		t.Errorf("%s: trace\n galop %q\n ANTLR %q\n%s", name, got.trace, want.trace, src)
		ok = false
	}
	if got.tree != want.tree || got.count != want.count {
		t.Errorf("%s: tree\n galop %d %s\n ANTLR %d %s\n%s", name, got.count, got.tree, want.count, want.tree, src)
		ok = false
	}
	if !slices.Equal(got.errors, want.errors) {
		t.Errorf("%s: errors\n galop %q\n ANTLR %q\n%s", name, got.errors, want.errors, src)
		ok = false
	}
	if !slices.Equal(got.merged, want.merged) {
		t.Errorf("%s: merged errors\n galop %q\n ANTLR %q\n%s", name, got.merged, want.merged, src)
		ok = false
	}
	if got.firstErr != want.firstErr || !slices.Equal(got.firstTrace, want.firstTrace) || got.firstCount != want.firstCount {
		t.Errorf("%s: parse_prog\n galop %q %q %d\n ANTLR %q %q %d\n%s", name, got.firstErr, got.firstTrace, got.firstCount,
			want.firstErr, want.firstTrace, want.firstCount, src)
		ok = false
	}
	return ok
}

// check parses srcs with galop's Rust parser and ANTLR's and compares them:
// the first fixed are the named programs, the rest mutants, of which at
// least minErrors must have a syntax error.
func check(t *testing.T, dump string, antlrParse func(string) result, srcs []string, fixed, minErrors int) {
	if dump == "" {
		t.Skip("no dump program (run it with Bazel)")
	}
	got := rustParses(t, dump, srcs)
	failed, withErrors, lexed := 0, 0, 0
	for i, src := range srcs {
		name := fmt.Sprintf("program %d", i)
		if i >= fixed {
			name = fmt.Sprintf("mutant %d", i-fixed)
		}
		want := antlrParse(src)
		if len(want.errors) > 0 && i >= fixed {
			withErrors++
		}
		if len(want.merged) > len(want.errors) {
			lexed++
		}
		if !compare(t, name, src, normalize(got[i]), want) {
			if failed++; failed == 10 {
				t.Fatal("10 programs differ")
			}
		}
	}
	t.Logf("%d programs, %d with lexer errors ANTLR reports", len(srcs), lexed)
	if withErrors < minErrors {
		t.Errorf("only %d mutants have a syntax error, want at least %d", withErrors, minErrors)
	}
}

// unlexable are n programs, each with a character their lexer rejects
// (U+0001) put before two of its tokens, for the lexer's errors among the
// parser's (merged_errors).
func unlexable(programs []string, lex func(string) antlr.Lexer, n int) []string {
	r := rand.New(rand.NewSource(2))
	var out []string
	for range n {
		src := programs[r.Intn(len(programs)-1)]
		lexer := lex(src)
		var starts []int
		for t := lexer.NextToken(); ; t = lexer.NextToken() {
			starts = append(starts, t.GetStart())
			if t.GetTokenType() == antlr.TokenEOF {
				break
			}
		}
		a, b := starts[r.Intn(len(starts))], starts[r.Intn(len(starts))]
		if a > b {
			a, b = b, a
		}
		out = append(out, src[:a]+"\x01"+src[a:b]+"\x01"+src[b:])
	}
	return out
}

// mutants are n mutants of programs, each one to three random changes (see
// mutate) of one of them but the last.
func mutants(programs, insertions []string, lex func(string) antlr.Lexer, n int) []string {
	r := rand.New(rand.NewSource(1))
	var out []string
	for range n {
		src := programs[r.Intn(len(programs)-1)]
		for k := r.Intn(3); k >= 0; k-- {
			src = mutate(r, src, insertions, lex)
		}
		out = append(out, src)
	}
	return out
}

// mutate drops, doubles or inserts text at a random token of src.
func mutate(r *rand.Rand, src string, insertions []string, lex func(string) antlr.Lexer) string {
	lexer := lex(src)
	var toks []antlr.Token
	for t := lexer.NextToken(); t.GetTokenType() != antlr.TokenEOF; t = lexer.NextToken() {
		toks = append(toks, t)
	}
	if len(toks) == 0 {
		return insertions[r.Intn(len(insertions))]
	}
	tok := toks[r.Intn(len(toks))]
	start, stop := tok.GetStart(), tok.GetStop()+1
	switch r.Intn(3) {
	case 0:
		return src[:start] + src[stop:]
	case 1:
		return src[:stop] + " " + src[start:]
	default:
		return src[:start] + strings.TrimSpace(insertions[r.Intn(len(insertions))]) + " " + src[start:]
	}
}

// attrsPrograms and attrsInsertions are attrs_test.go's.
var attrsPrograms = []string{
	`x = 1 + 2 * 3; print a, b, c; { y = (4 + 5) / 3; 7; { call a.b.c; } } call z; 12;`,
	`q = (1 + 2) * (3 + 4) / 2; print zz; { } call k.l;`,
	`a = b; { { { 1; } } } print x, y; z = ((7)) + q * 0;`,
	`pass 3 a.b; twice a, b, c q.r; pass 0 z; twice x y;`,
	``,
}

var attrsInsertions = []string{
	"=", ";", "print", ",", "{", "}", "call", ".", "(", ")", "+", "*", "/", "x", "1",
	"pass", "twice",
}

func TestAttrs(t *testing.T) {
	lex := func(src string) antlr.Lexer { return aa.NewAttrsLexer(antlr.NewInputStream(src)) }
	srcs := append(slices.Clone(attrsPrograms), mutants(attrsPrograms, attrsInsertions, lex, 2000)...)
	srcs = append(srcs, unlexable(attrsPrograms, lex, 200)...)
	check(t, *attrsDump, antlrAttrs, srcs, len(attrsPrograms), 1000)
}

// predsPrograms, predsCases and predsInsertions are preds_test.go's
// programs, decideCases and insertions.
var predsPrograms = []string{
	`kw go; go 1; go; x; go + 2; x + y * 3; plus; x + y; a z; plus; a z; x.y; x . y; x. y z;`,
	`n 3; n 1; m 4; m 5; w a b stop 1 c; w stop; w a 1 2 b; g k 1; g 1 k; g k k 2;`,
	`p a, b; p a, b c; plus; p a, b c; p a; if x y; else z; { kw q; q (1); q; } q 2;`,
	`kw x; x; x x; plus; x + 1 + 2; ((a)) * b / c + d; if (a) { w s t; } else n 9;`,
	`g a b 1; g 1 2 3; w 1 stop; m 10; n 2; a b; p x, y, z w;`,
	`c k; d k e; c k e; plus; d k e; c k e; c k; d k e e;`,
	`c3 k; d4 k e; c3 k e; d4 k e e; c3 e; d4 e e; plus; c3 k e;`,
	`d6 b x e ; c5 b x ; d6 b x e e ; c5 b x e ;`,
	`a * b * c + d; plus; e * (f + g) / h;`,
	``,
}

var predsCases = []string{
	`go 1;`, `kw go; go 1;`, `kw go; go;`, `kw go; go + 1;`,
	`n 1;`, `n 3;`, `m 3;`, `m 2;`,
	`g k k;`, `g k 1 k;`, `g 1 k;`,
	`plus; a z;`,
	`x.y;`, `x. y;`, `x. y z;`,
	`w a stop;`, `w stop;`, `plus; x + y;`, `plus; x * y;`,
	`p a, b;`, `p a, b c;`, `plus; p a, b c;`,
	`c k;`, `d k e;`, `c k e;`, `plus; d k e;`, `plus; c k e;`, `plus; d k e e;`,
}

var predsInsertions = []string{
	"kw", "plus", ";", "if", "else", "{", "}", "n", "m", "w", "g", "a", "p", ".",
	",", "(", ")", "+", "*", "/", "x", "stop", "go", "1", "4", "c", "d", "e",
	"c3", "d4", "c5", "d6",
}

func TestPreds(t *testing.T) {
	lex := func(src string) antlr.Lexer { return pa.NewPredsLexer(antlr.NewInputStream(src)) }
	fixed := append(slices.Clone(predsPrograms), predsCases...)
	srcs := append(slices.Clone(fixed), mutants(predsPrograms, predsInsertions, lex, 3000)...)
	srcs = append(srcs, unlexable(predsPrograms, lex, 200)...)
	check(t, *predsDump, antlrPreds, srcs, len(fixed), 1000)
}
