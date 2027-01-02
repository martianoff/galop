// Package rustparse checks one of galop's Rust parsers against ANTLR 4.13.1's
// Go parser for the same grammar, on ANTLR's Go runtime: the reference the
// Rust target is checked against, as ANTLR has no maintained Rust runtime.
//
// The Rust parser runs in a dump program written for it (see rustapi),
// which parses every input and prints what it gives; Check compares that
// with ANTLR's parser on the same inputs. Where ANTLR reports no syntax
// error, the trees must be the same (toStringTree), and so must every node's
// type (its labeled alternative's context), start and stop tokens, parent,
// child count and text, every getter ANTLR's context has (rule and token
// getters, labels), the events of a walk with a listener, and the calls of
// a visitor. Where ANTLR reports a syntax error, parsing again with empty
// DFAs as in a fresh process, the Rust parse must fail with ANTLR's first
// error: its kind, line, column, message and offending token.
//
// Every input is parsed with error recovery too: the Rust parser's
// parse_<rule>_with_recovery against ANTLR's parser with its default error
// strategy, with empty DFAs. Both must report the same syntax errors, all of
// them in order, and give the same tree, compared as above, with the tokens
// error recovery skipped or made up as error nodes (a made-up token is
// compared by its type). Lexical errors are the lexer's (see rustlex), but
// the recovered tree's merged_errors must list them among the syntax errors
// as ANTLR's lexer and parser report them to their error listeners: ANTLR's
// token stream lexes as the parser reads.
//
// The inputs are galop-sample's sentences, mutants of them (a token's text
// removed, duplicated or swapped with the next one's), the sentences joined
// in pairs, and the files of a corpus manifest, as for galop's other targets.
package rustparse

import (
	"bytes"
	"flag"
	"fmt"
	gotoken "go/token"
	"go/types"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"github.com/antlr4-go/antlr/v4"

	"github.com/martianoff/galop/differential/corpus"
)

var (
	samples  = flag.String("samples", "", "galop-sample's sentences (runfiles location)")
	manifest = flag.String("manifest", "", "a corpus manifest whose files are parsed too (runfiles location)")
	dump     = flag.String("dump", "", "the Rust parser's dump program (runfiles location)")
	rustfmt  = flag.String("rustfmt", "", "rustfmt (runfiles location)")
	source   = flag.String("source", "", "the generated Rust parser (runfiles location)")
	start    = flag.String("start", "", "the rule inputs are parsed as")
	noValid  = flag.Bool("none-valid", false, "Check: ANTLR must accept none of at least 50 inputs, rather than one at least")
	trees    = flag.String("trees", "", "CheckTrees: inputs and their trees, a line each (runfiles location)")
)

// Reference is ANTLR's lexer and parser of the grammar.
type Reference struct {
	NewLexer func(input antlr.CharStream) antlr.Lexer
	// NewParser makes ANTLR's parser over input; fresh gives it empty DFAs,
	// as in a fresh process.
	NewParser func(input antlr.TokenStream, fresh bool) antlr.Parser
}

// Error is a parse's first syntax error.
type Error struct {
	Kind         string
	Line, Column int
	Msg          string
	// Token is the offending token's index among the default-channel tokens,
	// or -1.
	Token int
}

func (e Error) String() string {
	return fmt.Sprintf("%s at %d:%d (token %d): %s", e.Kind, e.Line, e.Column, e.Token, e.Msg)
}

// Parsed is what a parser gives for one input: its first error, or the tree
// and what the tree's API gives.
type Parsed struct {
	Err  *Error
	Tree string
	// Nodes are the nodes in preorder: "<type> <start> <stop> <parent>
	// <child count> <text>", type normalized (see norm).
	Nodes []string
	// Getters are each node's getters, by node: getter, value.
	Getters []map[string]string
	Walk    []string
	Visit   []string
	Count   int
	// Panicked says ANTLR's parser panicked before it reported an error
	// (see run).
	Panicked bool
	// Errors are every syntax error a parse with error recovery reports.
	Errors []Error
	// Merged are the lexer's errors and the parser's, as "line:column
	// message" in the order ANTLR reports them (Tree::merged_errors).
	Merged []string
	// Recovered is the parse with error recovery, in the Rust parser's
	// dump.
	Recovered *Parsed
}

// Check runs the test: the inputs the flags name, through both parsers.
func Check(t *testing.T, ref Reference) {
	texts, err := inputs(ref)
	if err != nil {
		t.Fatal(err)
	}
	out, err := runDump(texts)
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseDump(out, len(texts))
	if err != nil {
		t.Fatal(err)
	}
	bad, valid, nodes, panicked, recovered, errors, lexed := 0, 0, 0, 0, 0, 0, 0
	for i, text := range texts {
		want, rec := ANTLR(ref, text, false)
		if want.Err != nil || want.Panicked {
			want, rec = ANTLR(ref, text, true)
		} else {
			valid++
			nodes += len(want.Nodes)
		}
		msg := ""
		if want.Panicked {
			// No error to compare with; galop must still reject the input.
			panicked++
			if got[i].Err == nil {
				msg = "ANTLR's parser panics, galop accepts the input:\n  galop " + got[i].Tree
			}
		} else {
			msg = compare(want, got[i])
		}
		// The parse with error recovery; ANTLR's panics are left out.
		if msg == "" && !rec.Panicked {
			recovered++
			errors += len(rec.Errors)
			if len(rec.Merged) > len(rec.Errors) {
				lexed++
			}
			if m := compareRecovered(rec, *got[i].Recovered); m != "" {
				msg = "with error recovery: " + m
			}
		}
		if msg != "" {
			bad++
			if bad <= 5 {
				t.Errorf("input %d %q:\n%s", i, clip(text), msg)
			}
		}
	}
	t.Logf("%d inputs, %d valid, the API compared on %d nodes; ANTLR's parser panicked on %d; %d parsed with error recovery, with %d errors; %d with lexer errors ANTLR reports", len(texts), valid, nodes, panicked, recovered, errors, lexed)
	if bad > 0 {
		t.Errorf("%d of %d inputs differ", bad, len(texts))
	}
	switch {
	case *noValid && (valid > 0 || len(texts) < 50):
		t.Errorf("-none-valid: %d of %d inputs are valid, want none of at least 50", valid, len(texts))
	case !*noValid && valid == 0:
		t.Error("no input is valid")
	}
	checkFormatted(t)
}

// CheckTrees checks the Rust parser's trees of the inputs in -trees, valid ones
// that ANTLR's Go parser is no reference for: the file has each input and the
// tree ANTLR's Java parser builds for it, on a line each.
func CheckTrees(t *testing.T) {
	data, err := os.ReadFile(corpus.Locate(*trees))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n")), "\n")
	var texts, want []string
	for i := 0; i+1 < len(lines); i += 2 {
		texts, want = append(texts, lines[i]), append(want, lines[i+1])
	}
	out, err := runDump(texts)
	if err != nil {
		t.Fatal(err)
	}
	got, err := parseDump(out, len(texts))
	if err != nil {
		t.Fatal(err)
	}
	for i, text := range texts {
		for _, p := range []struct {
			name   string
			parsed Parsed
		}{{"parse", got[i]}, {"with error recovery", *got[i].Recovered}} {
			if p.parsed.Err != nil || len(p.parsed.Errors) > 0 || p.parsed.Tree != want[i] {
				t.Errorf("input %q, %s: %v %v\n galop %s\n want  %s", text, p.name, p.parsed.Err, p.parsed.Errors, p.parsed.Tree, want[i])
			}
		}
	}
	checkFormatted(t)
}

// compare is how got differs from want, or "".
func compare(want, got Parsed) string {
	switch {
	case want.Err != nil && got.Err == nil:
		return fmt.Sprintf("ANTLR reports %v, galop none:\n  galop %s", *want.Err, got.Tree)
	case want.Err == nil && got.Err != nil:
		return fmt.Sprintf("galop reports %v, ANTLR none:\n  ANTLR %s", *got.Err, want.Tree)
	case want.Err != nil:
		if *want.Err != *got.Err {
			return fmt.Sprintf("different first errors:\n  ANTLR %v\n  galop %v", *want.Err, *got.Err)
		}
		return ""
	case want.Tree != got.Tree:
		return fmt.Sprintf("different trees:\n  ANTLR %s\n  galop %s", want.Tree, got.Tree)
	}
	if len(want.Nodes) != len(got.Nodes) {
		return fmt.Sprintf("%d nodes, galop %d", len(want.Nodes), len(got.Nodes))
	}
	for i := range want.Nodes {
		if want.Nodes[i] != got.Nodes[i] {
			return fmt.Sprintf("node %d differs:\n  ANTLR %s\n  galop %s", i, want.Nodes[i], got.Nodes[i])
		}
		if msg := sameGetters(want.Getters[i], got.Getters[i]); msg != "" {
			return fmt.Sprintf("node %d (%s): %s", i, want.Nodes[i], msg)
		}
	}
	if msg := sameEvents("walk", want.Walk, got.Walk); msg != "" {
		return msg
	}
	if msg := sameEvents("visit", want.Visit, got.Visit); msg != "" {
		return msg
	}
	if want.Count != got.Count {
		return fmt.Sprintf("the visitor's result is %d, want %d", got.Count, want.Count)
	}
	return ""
}

// compareRecovered is how got, a parse with error recovery, differs from
// want, or "".
func compareRecovered(want, got Parsed) string {
	for i := 0; i < len(want.Errors) || i < len(got.Errors); i++ {
		switch {
		case i >= len(got.Errors):
			return fmt.Sprintf("ANTLR reports error %d, %v; galop does not", i, want.Errors[i])
		case i >= len(want.Errors):
			return fmt.Sprintf("galop reports error %d, %v; ANTLR does not", i, got.Errors[i])
		case want.Errors[i] != got.Errors[i]:
			return fmt.Sprintf("different error %d:\n  ANTLR %v\n  galop %v", i, want.Errors[i], got.Errors[i])
		}
	}
	if !reflect.DeepEqual(want.Merged, got.Merged) {
		return fmt.Sprintf("different merged errors:\n  ANTLR %q\n  galop %q", want.Merged, got.Merged)
	}
	want.Errors, got.Errors, want.Merged, got.Merged = nil, nil, nil, nil
	return compare(want, got)
}

func sameGetters(want, got map[string]string) string {
	var keys []string
	for k := range want {
		keys = append(keys, k)
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		w, inW := want[k]
		g, inG := got[k]
		switch {
		case !inW:
			return fmt.Sprintf("galop has getter %s, ANTLR's context does not", k)
		case !inG:
			return fmt.Sprintf("ANTLR's context has getter %s, galop does not", k)
		case w != g:
			return fmt.Sprintf("getter %s gives %q, ANTLR %q", k, g, w)
		}
	}
	return ""
}

func sameEvents(what string, want, got []string) string {
	for i := 0; i < len(want) || i < len(got); i++ {
		w, g := "(end)", "(end)"
		if i < len(want) {
			w = want[i]
		}
		if i < len(got) {
			g = got[i]
		}
		if w != g {
			return fmt.Sprintf("the %s's event %d is %q, ANTLR %q", what, i, g, w)
		}
	}
	return ""
}

// clip is s, cut short for a message.
func clip(s string) string {
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}

// norm is a type, rule or getter name as both sides can give it: as the grammar
// has it, but for the case of the first letter, which ANTLR's Go names raise
// (ExprStatContext, AllExpr), and without the underscore ANTLR ends a name with
// that Go has taken (rule type's getter Type_).
func norm(s string) string {
	s = strings.ToLower(s[:1]) + s[1:]
	if base, ok := strings.CutSuffix(s, "_"); ok && (gotoken.IsKeyword(base) || types.Universe.Lookup(base) != nil || slices.Contains(taken, base)) {
		return base
	}
	return s
}

// taken are the names ANTLR's Go target escapes that are not Go's own.
var taken = []string{"rule", "parserRule", "action", "start", "stop", "exception"}

// tokens lexes text with ANTLR's lexer.
func tokens(ref Reference, text string) *antlr.CommonTokenStream {
	lexer := ref.NewLexer(antlr.NewInputStream(text))
	lexer.RemoveErrorListeners()
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	stream.Fill()
	return stream
}

// ordinals maps each default-channel token's index to its index among them,
// the index galop's Tokens::tokens give it.
func ordinals(stream *antlr.CommonTokenStream) map[int]int {
	m := map[int]int{}
	for _, tok := range stream.GetAllTokens() {
		if tok.GetChannel() == antlr.TokenDefaultChannel {
			m[tok.GetTokenIndex()] = len(m)
		}
	}
	return m
}

// errorLog keeps the syntax errors a parser reports, and adds them to
// merged.
type errorLog struct {
	antlr.DefaultErrorListener
	all    []Error
	ord    map[int]int
	merged *[]string
}

// lexLog adds the errors a lexer reports to merged.
type lexLog struct {
	antlr.DefaultErrorListener
	merged *[]string
}

func (l *lexLog) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	*l.merged = append(*l.merged, fmt.Sprintf("%d:%d %s", line, column, msg))
}

func (f *errorLog) SyntaxError(_ antlr.Recognizer, offending any, line, column int, msg string, e antlr.RecognitionException) {
	kind := ""
	switch e.(type) {
	case *antlr.NoViableAltException:
		kind = "NoViableAlt"
	case *antlr.InputMisMatchException:
		kind = "InputMismatch"
	case *antlr.FailedPredicateException:
		kind = "FailedPredicate"
	default:
		switch {
		case strings.HasPrefix(msg, "extraneous input "):
			kind = "ExtraneousInput"
		case strings.HasPrefix(msg, "missing "):
			kind = "MissingToken"
		default:
			kind = fmt.Sprintf("%T", e)
		}
	}
	index := -1
	if tok, ok := offending.(antlr.Token); ok && tok != nil {
		if i, ok := f.ord[tok.GetTokenIndex()]; ok {
			index = i
		}
	}
	f.all = append(f.all, Error{Kind: kind, Line: line, Column: column, Msg: msg, Token: index})
	*f.merged = append(*f.merged, fmt.Sprintf("%d:%d %s", line, column, msg))
}

// ANTLR is what ANTLR's parser, with its default error strategy, gives for
// text parsed as the start rule (with empty DFAs where fresh says so), seen
// two ways: as a parse that stops at the first syntax error, and as the
// parse with error recovery, with every error and the recovered tree. A
// panic is Panicked in both, but the first view keeps an error reported
// before it. The parser reads a token stream that lexes as it reads, so
// that the lexer's errors are reported where ANTLR reports them (Merged).
func ANTLR(ref Reference, text string, fresh bool) (first, recovered Parsed) {
	ord := ordinals(tokens(ref, text))
	merged := []string{}
	lexer := ref.NewLexer(antlr.NewInputStream(text))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(&lexLog{merged: &merged})
	p := ref.NewParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel), fresh)
	p.RemoveErrorListeners()
	errs := &errorLog{ord: ord, merged: &merged}
	p.AddErrorListener(errs)
	tree, ok := run(p)
	if !ok {
		recovered = Parsed{Panicked: true}
		if len(errs.all) == 0 {
			return recovered, recovered
		}
		return Parsed{Err: &errs.all[0]}, recovered
	}
	recovered = describe(p, tree, ord)
	recovered.Errors = errs.all
	recovered.Merged = merged
	if len(errs.all) > 0 {
		return Parsed{Err: &errs.all[0]}, recovered
	}
	return recovered, recovered
}

// describe is ANTLR's tree, parsed by p, as Parsed records it; ord maps the
// tokens' indexes to galop's.
func describe(p antlr.Parser, tree antlr.ParserRuleContext, ord map[int]int) Parsed {
	out := Parsed{Tree: tree.ToStringTree(nil, p)}
	ids := map[antlr.Tree]int{}
	var order []antlr.ParserRuleContext
	var number func(c antlr.ParserRuleContext)
	number = func(c antlr.ParserRuleContext) {
		ids[c] = len(order)
		order = append(order, c)
		for _, k := range c.GetChildren() {
			if kc, ok := k.(antlr.ParserRuleContext); ok {
				number(kc)
			}
		}
	}
	number(tree)
	tok := func(t antlr.Token) string {
		switch {
		case t == nil:
			return "-"
		case t.GetTokenIndex() < 0:
			// A token error recovery made up.
			return "m" + strconv.Itoa(t.GetTokenType())
		}
		return "t" + strconv.Itoa(ord[t.GetTokenIndex()])
	}
	for _, c := range order {
		stop := -1
		if s := c.GetStop(); s != nil {
			stop = ord[s.GetTokenIndex()]
		}
		parent := -1
		if pc, ok := c.GetParent().(antlr.ParserRuleContext); ok && pc != nil {
			parent = ids[pc]
		}
		out.Nodes = append(out.Nodes, fmt.Sprintf("%s %d %d %d %d %s", contextType(c), ord[c.GetStart().GetTokenIndex()], stop, parent, c.GetChildCount(), c.GetText()))
		out.Getters = append(out.Getters, getters(c, ids, tok))
	}
	var walk func(c antlr.ParserRuleContext)
	walk = func(c antlr.ParserRuleContext) {
		id, typ := ids[c], contextType(c)
		own := !labeledRuleContext(c)
		out.Walk = append(out.Walk, fmt.Sprintf("every #%d", id))
		if own {
			out.Walk = append(out.Walk, fmt.Sprintf("enter #%d %s", id, typ))
			out.Visit = append(out.Visit, fmt.Sprintf("visit #%d %s", id, typ))
		}
		for _, k := range c.GetChildren() {
			switch k := k.(type) {
			case antlr.ParserRuleContext:
				walk(k)
			case antlr.ErrorNode:
				out.Walk = append(out.Walk, "err "+tok(k.GetSymbol()))
				out.Visit = append(out.Visit, "err "+tok(k.GetSymbol()))
				out.Count++
			case antlr.TerminalNode:
				out.Walk = append(out.Walk, "term "+tok(k.GetSymbol()))
				out.Visit = append(out.Visit, "term "+tok(k.GetSymbol()))
				out.Count++
			}
		}
		if own {
			out.Walk = append(out.Walk, fmt.Sprintf("exit #%d %s", id, typ))
		}
		out.Walk = append(out.Walk, fmt.Sprintf("exitevery #%d", id))
	}
	walk(tree)
	return out
}

// run parses with p, and gives the tree, or false where ANTLR's parser
// panicked. ANTLR's Go runtime panics in MatchWildcard at EOF when
// single-token deletion and insertion both fail (it reads the token of the
// nil RecoverInline returns; see docs/DESIGN.md), before it reports the
// error.
func run(p antlr.Parser) (tree antlr.ParserRuleContext, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, nilToken := r.(runtime.Error); !nilToken {
				panic(r)
			}
			ok = false
		}
	}()
	return entry(p).Call(nil)[0].Interface().(antlr.ParserRuleContext), true
}

// entry is the parser's method for the start rule.
func entry(p antlr.Parser) reflect.Value {
	name := []rune(*start)
	name[0] = unicode.ToUpper(name[0])
	v := reflect.ValueOf(p)
	if m := v.MethodByName(string(name)); m.IsValid() {
		return m
	}
	return v.MethodByName(string(name) + "_")
}

// labeledRuleContext reports whether c is a labeled rule's own context,
// which error recovery leaves where it chose no alternative: it has
// CopyAll and embeds BaseParserRuleContext itself (an alternative's context
// embeds it). It has no listener or visitor method of its own, so a walk
// enters every rule only, and a visit visits its children.
func labeledRuleContext(c antlr.ParserRuleContext) bool {
	if !reflect.ValueOf(c).MethodByName("CopyAll").IsValid() {
		return false
	}
	t := reflect.TypeOf(c).Elem()
	for i := 0; i < t.NumField(); i++ {
		if f := t.Field(i); f.Anonymous && f.Name == "BaseParserRuleContext" {
			return true
		}
	}
	return false
}

// contextType is the normalized name of c's type: its rule's, or its labeled
// alternative's.
func contextType(c antlr.ParserRuleContext) string {
	return norm(strings.TrimSuffix(reflect.TypeOf(c).Elem().Name(), "Context"))
}

var (
	ruleContext  = reflect.TypeOf((*antlr.ParserRuleContext)(nil)).Elem()
	terminalNode = reflect.TypeOf((*antlr.TerminalNode)(nil)).Elem()
	token        = reflect.TypeOf((*antlr.Token)(nil)).Elem()
	intType      = reflect.TypeOf(0)
	implicit     = regexp.MustCompile(`^GetS[0-9]+$`)
	// base are the methods every context has, which are not getters.
	base = func() map[string]bool {
		m := map[string]bool{"GetParser": true, "GetRuleContext": true, "ToStringTree": true, "CopyAll": true, "EnterRule": true, "ExitRule": true, "Accept": true}
		t := reflect.TypeOf(&antlr.BaseParserRuleContext{})
		for i := 0; i < t.NumMethod(); i++ {
			m[t.Method(i).Name] = true
		}
		return m
	}()
)

// getters are the getters of ANTLR's context c, as the dump program writes
// galop's (see rustapi): <kind><shape>:<name> and the value, the name
// normalized.
func getters(c antlr.ParserRuleContext, ids map[antlr.Tree]int, tok func(antlr.Token) string) map[string]string {
	out := map[string]string{}
	v := reflect.ValueOf(c)
	t := v.Type()
	show := func(x reflect.Value) string {
		if !x.IsValid() || (x.Kind() == reflect.Interface || x.Kind() == reflect.Pointer) && x.IsNil() {
			return "-"
		}
		switch y := x.Interface().(type) {
		case antlr.TerminalNode:
			return tok(y.GetSymbol())
		case antlr.ParserRuleContext:
			return "#" + strconv.Itoa(ids[y])
		case antlr.Token:
			return tok(y)
		}
		return "?"
	}
	list := func(x reflect.Value) string {
		var parts []string
		for i := 0; i < x.Len(); i++ {
			parts = append(parts, show(x.Index(i)))
		}
		return strings.Join(parts, " ")
	}
	for i := 0; i < t.NumMethod(); i++ {
		m := t.Method(i)
		// Get_node and Get_ID get the fields ANTLR's Go parser keeps the last
		// element of a list label in (ls+=node), and GetS9 those of the
		// tokens of a labeled set (ops+=('+' | '-')): no labels of the
		// grammar.
		if base[m.Name] || strings.HasPrefix(m.Name, "Get_") || implicit.MatchString(m.Name) || m.Type.NumOut() != 1 {
			continue
		}
		res := m.Type.Out(0)
		elem := res
		if res.Kind() == reflect.Slice {
			elem = res.Elem()
		}
		kind := ""
		switch {
		case elem == terminalNode:
			kind = "T"
		case elem == token:
			kind = "L"
		case elem.Kind() == reflect.Interface && elem.Implements(ruleContext):
			kind = "R"
		default:
			continue
		}
		name := m.Name
		switch {
		case m.Type.NumIn() == 1 && res.Kind() == reflect.Slice && strings.HasPrefix(name, "All") && kind != "L":
			out[kind+"*:"+norm(strings.TrimPrefix(name, "All"))] = list(v.Method(i).Call(nil)[0])
		case m.Type.NumIn() == 1 && strings.HasPrefix(name, "Get"):
			label := norm(strings.TrimPrefix(name, "Get"))
			if res.Kind() == reflect.Slice {
				out["L*:"+label] = list(v.Method(i).Call(nil)[0])
			} else {
				out["L:"+label] = show(v.Method(i).Call(nil)[0])
			}
		case m.Type.NumIn() == 1 && kind != "L":
			out[kind+":"+norm(name)] = show(v.Method(i).Call(nil)[0])
		case m.Type.NumIn() == 2 && m.Type.In(1) == intType && kind != "L":
			for k := 0; k <= c.GetChildCount(); k++ {
				out[fmt.Sprintf("%s[i]:%s:%d", kind, norm(name), k)] = show(v.Method(i).Call([]reflect.Value{reflect.ValueOf(k)})[0])
			}
		}
	}
	return out
}

// inputs are the sentences and files the flags name, mutants of the
// sentences and the sentences joined in pairs.
func inputs(ref Reference) ([]string, error) {
	var sentences, files []string
	if *samples != "" {
		fs, err := corpus.FromSamples(*samples)
		if err != nil {
			return nil, err
		}
		for _, f := range fs {
			sentences = append(sentences, string(f.Src))
		}
	}
	if *manifest != "" {
		fs, err := corpus.FromManifest(*manifest)
		if err != nil {
			return nil, err
		}
		for _, f := range fs {
			files = append(files, string(f.Src))
		}
	}
	out := append([]string{}, sentences...)
	out = append(out, mutants(ref, sentences)...)
	for i := 0; i+1 < len(sentences); i += 2 {
		out = append(out, sentences[i]+"\n"+sentences[i+1])
	}
	return append(out, files...), nil
}

// mutants are each sentence with one token's text removed, duplicated or
// swapped with the next one's, so that many of them are not in the
// language; and every other sentence with a character few lexers accept
// (U+0001) put before two of its tokens, for the lexer's errors among the
// parser's (merged_errors).
func mutants(ref Reference, sentences []string) []string {
	rnd := rand.New(rand.NewSource(1))
	var out []string
	for _, s := range sentences {
		rs := []rune(s)
		var spans [][2]int
		for _, tok := range tokens(ref, s).GetAllTokens() {
			if tok.GetChannel() == antlr.TokenDefaultChannel && tok.GetTokenType() != antlr.TokenEOF {
				spans = append(spans, [2]int{tok.GetStart(), tok.GetStop() + 1})
			}
		}
		n := len(spans)
		if n < 1 {
			continue
		}
		i := rnd.Intn(n)
		a, b := spans[i][0], spans[i][1]
		str := func(from, to int) string { return string(rs[from:to]) }
		out = append(out, str(0, a)+str(b, len(rs)))
		out = append(out, str(0, b)+" "+str(a, b)+str(b, len(rs)))
		if i+1 < n {
			c, d := spans[i+1][0], spans[i+1][1]
			out = append(out, str(0, a)+str(c, d)+str(b, c)+str(a, b)+str(d, len(rs)))
		}
	}
	for k, s := range sentences {
		if k%2 == 1 {
			continue
		}
		rs := []rune(s)
		var starts []int
		for _, tok := range tokens(ref, s).GetAllTokens() {
			if tok.GetChannel() == antlr.TokenDefaultChannel {
				starts = append(starts, tok.GetStart())
			}
		}
		if len(starts) == 0 {
			continue
		}
		a, b := starts[rnd.Intn(len(starts))], starts[rnd.Intn(len(starts))]
		if a > b {
			a, b = b, a
		}
		out = append(out, string(rs[:a])+"\x01"+string(rs[a:b])+"\x01"+string(rs[b:]))
	}
	return out
}

func checkFormatted(t *testing.T) {
	if *rustfmt == "" {
		return
	}
	src, err := filepath.Abs(corpus.Locate(*source))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(corpus.Locate(*rustfmt), "--check", "--edition", "2021", src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("rustfmt --check: %v\n%s", err, clip(string(out)))
	}
}

// runDump runs the Rust parser's dump program over texts.
func runDump(texts []string) ([]byte, error) {
	dir, err := os.MkdirTemp(os.Getenv("TEST_TMPDIR"), "rustparse-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in := filepath.Join(dir, "inputs.txt")
	if err := corpus.WriteSamples(in, texts); err != nil {
		return nil, err
	}
	cmd := exec.Command(corpus.Locate(*dump), in)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s: %v\n%s", filepath.Base(*dump), err, stderr.String())
	}
	return out, nil
}

// parseDump reads the dump program's output (see rustapi) for n inputs.
func parseDump(out []byte, n int) ([]Parsed, error) {
	var ps []Parsed
	next := func() string {
		line, rest, _ := bytes.Cut(out, []byte("\n"))
		out = rest
		return string(line)
	}
	text := func(n int) string {
		s := string(out[:n])
		out = out[n+1:]
		return s
	}
	for len(out) > 0 {
		line := next()
		f := strings.Fields(line)
		if line == "I" {
			ps = append(ps, Parsed{})
			continue
		}
		if len(ps) == 0 || len(f) == 0 {
			return nil, fmt.Errorf("unexpected dump line %q", line)
		}
		// The records after J are the parse with error recovery's.
		p := &ps[len(ps)-1]
		if p.Recovered != nil {
			p = p.Recovered
		}
		atoi := func(s string) int {
			v, _ := strconv.Atoi(s)
			return v
		}
		switch f[0] {
		case "E":
			if len(f) != 6 {
				return nil, fmt.Errorf("unexpected dump line %q", line)
			}
			p.Err = &Error{Kind: f[1], Line: atoi(f[2]), Column: atoi(f[3]), Token: atoi(f[4])}
			p.Err.Msg = text(atoi(f[5]))
		case "J":
			p.Recovered = &Parsed{}
		case "X":
			if len(f) != 6 {
				return nil, fmt.Errorf("unexpected dump line %q", line)
			}
			e := Error{Kind: f[1], Line: atoi(f[2]), Column: atoi(f[3]), Token: atoi(f[4])}
			e.Msg = text(atoi(f[5]))
			p.Errors = append(p.Errors, e)
		case "M":
			p.Merged = []string{}
		case "Y":
			if len(f) != 4 {
				return nil, fmt.Errorf("unexpected dump line %q", line)
			}
			p.Merged = append(p.Merged, f[1]+":"+f[2]+" "+text(atoi(f[3])))
		case "P":
			p.Tree = text(atoi(f[1]))
		case "N":
			if len(f) != 8 {
				return nil, fmt.Errorf("unexpected dump line %q", line)
			}
			body := text(atoi(f[7]))
			p.Nodes = append(p.Nodes, fmt.Sprintf("%s %s %s %s %s %s", norm(f[2]), f[3], f[4], f[5], f[6], body))
			p.Getters = append(p.Getters, map[string]string{})
		case "G":
			key, value, _ := strings.Cut(strings.TrimPrefix(line, "G "+f[1]+" "), " ")
			kind, name, _ := strings.Cut(key, ":")
			key = kind + ":" + norm(name)
			if strings.HasSuffix(kind, "[i]") {
				name, i, _ := strings.Cut(name, ":")
				key = kind + ":" + norm(name) + ":" + i
			}
			p.Getters[atoi(f[1])][key] = value
		case "W", "V":
			ev := strings.TrimSpace(strings.TrimPrefix(line, f[0]+" "))
			if g := strings.Fields(ev); len(g) == 3 {
				ev = g[0] + " " + g[1] + " " + norm(g[2])
			}
			if f[0] == "W" {
				p.Walk = append(p.Walk, ev)
			} else {
				p.Visit = append(p.Visit, ev)
			}
		case "R":
			p.Count = atoi(f[1])
		default:
			return nil, fmt.Errorf("unexpected dump line %q", line)
		}
	}
	if len(ps) != n {
		return nil, fmt.Errorf("the dump has %d inputs, want %d", len(ps), n)
	}
	for i := range ps {
		if ps[i].Recovered == nil {
			return nil, fmt.Errorf("the dump has no parse with error recovery for input %d", i)
		}
	}
	return ps, nil
}
