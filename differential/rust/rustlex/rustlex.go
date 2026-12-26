// Package rustlex checks one of galop's Rust lexers against ANTLR 4.13.1's Go
// lexer for the same grammar, on ANTLR's Go runtime: the reference the Rust
// target is checked against, as ANTLR has no maintained Rust runtime.
//
// The Rust lexer runs in a program of its own (dump.rs), which lexes every
// input and prints what it gives; Check compares that with ANTLR's lexer on
// the same inputs: every token (type, channel, text, line, column, and its
// span against ANTLR's start and stop indexes), every error with its
// message, position and the number of default-channel tokens before it, and
// the vocabulary. It also checks what ANTLR has no counterpart for: lexing
// that stops at the first error, lexing from another line and column, and
// that rustfmt leaves the generated file unchanged.
//
// For a grammar with code (-code), ANTLR's lexer is that of the grammar's
// twin with Go code (differential/actions/Actions.g4 for
// differential/rust/RsActions.g4), and Check compares what the actions
// logged too: the Log field of ANTLR's lexer and the log the dump program
// prints. The code sets texts, so a token's text need not be its span's;
// and it may read the line and column, so lexing from another line and
// column is not checked.
package rustlex

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/antlr4-go/antlr/v4"

	"github.com/martianoff/galop/differential/corpus"
)

var (
	inputs   = flag.String("inputs", "", "a file of inputs, one a line, with backslash escapes (runfiles location)")
	samples  = flag.String("samples", "", "galop-sample's sentences (runfiles location)")
	jsonIn   = flag.String("json", "", "a JSON array of inputs (runfiles location)")
	manifest = flag.String("manifest", "", "a corpus manifest whose files are lexed too (runfiles location)")
	dump     = flag.String("dump", "", "the Rust lexer's dump program (runfiles location)")
	rustfmt  = flag.String("rustfmt", "", "rustfmt (runfiles location)")
	source   = flag.String("source", "", "the generated Rust lexer (runfiles location)")
	code     = flag.Bool("code", false, "the grammar has code: compare the actions' logs, and let texts differ from spans")
)

// NewLexer makes ANTLR's lexer over input.
type NewLexer func(input antlr.CharStream) antlr.Lexer

// Token is one token as both sides report it.
type Token struct {
	Type, Channel int
	Text          string
	Line, Column  int
	// Start and End are, for ANTLR's tokens, the code-point indexes of the
	// first character and of the one after the last; for galop's, its byte
	// span, which Check turns into code-point indexes.
	Start, End int
}

// Error is one lexer error.
type Error struct {
	Kind         string
	Line, Column int
	Msg          string
	// Index is the number of default-channel tokens before the error.
	Index int
}

// Lexed is what a lexer gives for one input.
type Lexed struct {
	Tokens  []Token
	Errors  []Error
	Stopped bool
	// PopFailed says a popMode found no saved mode (ANTLR's lexer panics).
	PopFailed bool
	// Log is what the grammar's actions logged (see -code).
	Log []string
}

// Check runs the test: the inputs the flags name, through both lexers.
func Check(t *testing.T, newLexer NewLexer) {
	texts, err := Inputs()
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("%d inputs", len(texts))
	out, err := runDump(texts)
	if err != nil {
		t.Fatal(err)
	}
	names, lexed, err := parseDump(out, len(texts))
	if err != nil {
		t.Fatal(err)
	}
	checkNames(t, newLexer, names)
	bad := 0
	for i, text := range texts {
		want := ANTLR(newLexer, text)
		full := lexed[i][0]
		if msg := compare(text, want, full); msg != "" {
			bad++
			if bad <= 5 {
				t.Errorf("input %d %q:\n%s", i, clip(text), msg)
			}
			continue
		}
		// The other lexings print no log.
		full.Log = nil
		if msg := checkStopped(full, lexed[i][1]); msg != "" {
			bad++
			if bad <= 5 {
				t.Errorf("input %d %q: stopping at the first error: %s", i, clip(text), msg)
			}
		}
		if msg := checkMoved(full, lexed[i][2]); !*code && msg != "" {
			bad++
			if bad <= 5 {
				t.Errorf("input %d %q: lexing from line 3, column 4: %s", i, clip(text), msg)
			}
		}
	}
	if bad > 0 {
		t.Errorf("%d of %d inputs differ", bad, len(texts))
	}
	checkFormatted(t)
}

// clip is s, cut short for a message.
func clip(s string) string {
	if len(s) > 200 {
		return s[:200] + "..."
	}
	return s
}

// ANTLR is what ANTLR's lexer gives for text.
func ANTLR(newLexer NewLexer, text string) (l Lexed) {
	lexer := newLexer(antlr.NewInputStream(text))
	lexer.RemoveErrorListeners()
	listener := &errorListener{lexed: &l}
	lexer.AddErrorListener(listener)
	defer func() {
		if r := recover(); r != nil {
			if r != "Empty Stack" {
				panic(r)
			}
			l.PopFailed = true
		}
		l.Log = logOf(lexer)
	}()
	for {
		tok := lexer.NextToken()
		l.Tokens = append(l.Tokens, Token{
			Type: tok.GetTokenType(), Channel: tok.GetChannel(), Text: tok.GetText(),
			Line: tok.GetLine(), Column: tok.GetColumn(), Start: tok.GetStart(), End: tok.GetStop() + 1,
		})
		if tok.GetChannel() == antlr.TokenDefaultChannel {
			listener.defaults++
		}
		if tok.GetTokenType() == antlr.TokenEOF {
			return l
		}
	}
}

// logOf is the Log field of ANTLR's lexer of a grammar whose actions log
// what they see (see -code), or nil.
func logOf(lexer antlr.Lexer) []string {
	v := reflect.Indirect(reflect.ValueOf(lexer))
	if v.Kind() != reflect.Struct {
		return nil
	}
	if f := v.FieldByName("Log"); f.IsValid() {
		if log, ok := f.Interface().([]string); ok {
			return log
		}
	}
	return nil
}

type errorListener struct {
	*antlr.DefaultErrorListener
	lexed    *Lexed
	defaults int
}

func (e *errorListener) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	e.lexed.Errors = append(e.lexed.Errors, Error{Kind: "recognition", Line: line, Column: column, Msg: msg, Index: e.defaults})
}

// compare says how galop's lexing of text, got, differs from ANTLR's, want;
// "" when it does not.
func compare(text string, want, got Lexed) string {
	var b strings.Builder
	// galop's spans are byte offsets: as code-point indexes they must be
	// ANTLR's, and a token's text must be its span's but for an empty EOF's,
	// which is "<EOF>" as ANTLR's is.
	got.Tokens = slices.Clone(got.Tokens)
	for i := range got.Tokens {
		g := &got.Tokens[i]
		span := text[g.Start:g.End]
		emptyEOF := g.Type == antlr.TokenEOF && span == "" && g.Text == "<EOF>"
		if g.Text != span && !emptyEOF && !*code {
			fmt.Fprintf(&b, "token %d: text %q is not its span's, %q\n", i, g.Text, span)
		}
		g.Start = utf8.RuneCountInString(text[:g.Start])
		g.End = g.Start + utf8.RuneCountInString(span)
	}
	if want.PopFailed {
		// ANTLR's lexer panics; galop's reports the error, ends with EOF and
		// stops. Before that the two agree.
		n, m := len(got.Errors), len(got.Tokens)
		switch {
		case n == 0 || got.Errors[n-1].Kind != "popmode" || !got.Stopped:
			fmt.Fprintf(&b, "ANTLR's lexer popped a mode with none saved; galop's did not stop with that error: %+v\n", got.Errors)
		case m == 0 || got.Tokens[m-1].Type != antlr.TokenEOF:
			fmt.Fprintf(&b, "galop's lexer did not end with EOF after popping no mode\n")
		default:
			got.Errors, got.Tokens, got.Stopped = got.Errors[:n-1], got.Tokens[:m-1], false
		}
	}
	if got.Stopped {
		fmt.Fprintf(&b, "galop's lexer stopped\n")
	}
	for i := 0; i < len(want.Tokens) || i < len(got.Tokens); i++ {
		switch {
		case i >= len(got.Tokens):
			fmt.Fprintf(&b, "token %d: ANTLR %+v, galop none\n", i, want.Tokens[i])
		case i >= len(want.Tokens):
			fmt.Fprintf(&b, "token %d: ANTLR none, galop %+v\n", i, got.Tokens[i])
		case want.Tokens[i] != got.Tokens[i]:
			fmt.Fprintf(&b, "token %d: ANTLR %+v, galop %+v\n", i, want.Tokens[i], got.Tokens[i])
		default:
			continue
		}
		break
	}
	if fmt.Sprint(want.Errors) != fmt.Sprint(got.Errors) {
		fmt.Fprintf(&b, "errors: ANTLR %+v, galop %+v\n", want.Errors, got.Errors)
	}
	if fmt.Sprintf("%q", want.Log) != fmt.Sprintf("%q", got.Log) {
		fmt.Fprintf(&b, "log: ANTLR %q, galop %q\n", want.Log, got.Log)
	}
	return b.String()
}

// defaults are the default-channel tokens of l.
func defaults(l Lexed) []Token {
	var out []Token
	for _, t := range l.Tokens {
		if t.Channel == antlr.TokenDefaultChannel {
			out = append(out, t)
		}
	}
	return out
}

// checkStopped says how stopped, the lexing that stops at the first error,
// differs from what full, the lexing that goes on, makes it: without errors
// the same; otherwise the tokens before the first error, then EOF where it
// is, with that error alone and stopped set.
func checkStopped(full, stopped Lexed) string {
	if len(full.Errors) == 0 || full.Errors[0].Kind != "recognition" {
		if fmt.Sprint(full) != fmt.Sprint(stopped) {
			return fmt.Sprintf("got %+v, want %+v", stopped, full)
		}
		return ""
	}
	first := full.Errors[0]
	ds := defaults(full)[:first.Index]
	got := defaults(stopped)
	switch {
	case !stopped.Stopped || len(stopped.Errors) != 1 || stopped.Errors[0] != first:
		return fmt.Sprintf("got errors %+v (stopped %v), want %+v alone, stopped", stopped.Errors, stopped.Stopped, first)
	case len(got) != len(ds)+1 || fmt.Sprint(got[:len(ds)]) != fmt.Sprint(ds):
		return fmt.Sprintf("got tokens %+v, want %+v and EOF", got, ds)
	}
	eof := got[len(ds)]
	if eof.Type != antlr.TokenEOF || eof.Line != first.Line || eof.Column != first.Column || eof.Start != eof.End {
		return fmt.Sprintf("got last token %+v, want an empty EOF at %d:%d", eof, first.Line, first.Column)
	}
	return ""
}

// checkMoved says how moved, the lexing from line 3, column 4, differs from
// full shifted there: lines two later, and the first line's columns four
// further on.
func checkMoved(full, moved Lexed) string {
	want := Lexed{Stopped: full.Stopped, PopFailed: full.PopFailed}
	for _, t := range full.Tokens {
		if t.Line == 1 {
			t.Column += 4
		}
		t.Line += 2
		want.Tokens = append(want.Tokens, t)
	}
	for _, e := range full.Errors {
		if e.Line == 1 {
			e.Column += 4
		}
		e.Line += 2
		want.Errors = append(want.Errors, e)
	}
	if fmt.Sprint(want) != fmt.Sprint(moved) {
		return fmt.Sprintf("got %+v, want %+v", moved, want)
	}
	return ""
}

// checkNames compares the Rust lexer's vocabulary with ANTLR's lexer's, and
// token_name with ANTLR's display names. The Rust module declares every
// token type of the grammar, as the parser will share them: past the types
// ANTLR's lexer names come names only the parser declares (a combined
// grammar's tokens {} names that no lexer rule defines), symbolic only.
func checkNames(t *testing.T, newLexer NewLexer, names map[int][4]string) {
	lexer := newLexer(antlr.NewInputStream(""))
	literals, symbolics := lexer.GetLiteralNames(), lexer.GetSymbolicNames()
	known := max(len(literals), len(symbolics))
	for typ := 0; typ < len(names)-2; typ++ {
		n := names[typ]
		lit, sym := at(literals, typ), at(symbolics, typ)
		if typ >= known {
			if n[0] != "" || n[1] == "" || n[2] != n[1] {
				t.Errorf("type %d past ANTLR's lexer's: names %q %q, token_name %q; want a symbolic name alone", typ, n[0], n[1], n[2])
			}
			continue
		}
		if n[0] != lit || n[1] != sym {
			t.Errorf("type %d: names %q %q, ANTLR's %q %q", typ, n[0], n[1], lit, sym)
		}
		want := "<INVALID>"
		switch {
		case typ == 0:
		case lit != "":
			want = lit
		case sym != "":
			want = sym
		}
		if n[2] != want {
			t.Errorf("token_name(%d) = %q, want %q", typ, n[2], want)
		}
	}
	if got := names[-1][2]; got != "<EOF>" {
		t.Errorf("token_name(EOF) = %q, want <EOF>", got)
	}
	if got := names[len(names)-2][2]; got != "<INVALID>" {
		t.Errorf("token_name(%d) = %q, want <INVALID>", len(names)-2, got)
	}
}

func at(names []string, i int) string {
	if i < len(names) {
		return names[i]
	}
	return ""
}

// checkFormatted fails unless rustfmt leaves the generated lexer unchanged.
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

// runDump runs the Rust lexer's dump program over texts.
func runDump(texts []string) ([]byte, error) {
	dir, err := os.MkdirTemp(os.Getenv("TEST_TMPDIR"), "rustlex-")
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

// parseDump reads the dump program's output: the names by type (literal,
// symbolic, token_name), and for each of n inputs its three lexings.
func parseDump(out []byte, n int) (map[int][4]string, [][3]Lexed, error) {
	names := map[int][4]string{}
	var lexed [][3]Lexed
	which := 0
	for len(out) > 0 {
		line, rest, _ := bytes.Cut(out, []byte("\n"))
		out = rest
		fields := strings.Fields(string(line))
		switch {
		case bytes.HasPrefix(line, []byte("N ")):
			parts := strings.Split(string(line[2:]), "\t")
			typ, _ := strconv.Atoi(parts[0])
			names[typ] = [4]string{parts[1], parts[2], parts[3]}
		case string(line) == "I":
			lexed = append(lexed, [3]Lexed{})
			which = 0
		case string(line) == "S":
			which = 1
		case string(line) == "O":
			which = 2
		case len(fields) == 8 && fields[0] == "T":
			v := ints(fields[1:])
			text := string(out[:v[6]])
			out = out[v[6]+1:]
			l := &lexed[len(lexed)-1][which]
			l.Tokens = append(l.Tokens, Token{Type: v[0], Channel: v[1], Line: v[2], Column: v[3], Start: v[4], End: v[5], Text: text})
		case len(fields) == 6 && fields[0] == "E":
			v := ints(fields[2:])
			msg := string(out[:v[3]])
			out = out[v[3]+1:]
			l := &lexed[len(lexed)-1][which]
			l.Errors = append(l.Errors, Error{Kind: fields[1], Line: v[0], Column: v[1], Index: v[2], Msg: msg})
		case len(fields) == 2 && fields[0] == "L":
			n, _ := strconv.Atoi(fields[1])
			l := &lexed[len(lexed)-1][which]
			l.Log = append(l.Log, string(out[:n]))
			out = out[n+1:]
		case len(fields) == 2 && fields[0] == "stopped":
			l := &lexed[len(lexed)-1][which]
			l.Stopped = fields[1] == "true"
			if n := len(l.Errors); n > 0 && l.Errors[n-1].Kind == "popmode" {
				l.PopFailed = true
			}
		default:
			return nil, nil, fmt.Errorf("unexpected dump line %q", line)
		}
	}
	if len(lexed) != n {
		return nil, nil, fmt.Errorf("the dump has %d inputs, want %d", len(lexed), n)
	}
	// Token indexes in errors count default-channel tokens, as ANTLR's do.
	return names, lexed, nil
}

func ints(fields []string) []int {
	out := make([]int, len(fields))
	for i, f := range fields {
		out[i], _ = strconv.Atoi(f)
	}
	return out
}

// Inputs are the inputs the flags name: the lines of -inputs and the
// sentences of -samples with mutants of them, the sentences joined in pairs
// and into one, the strings of -json, the files of -manifest, and a few edge
// cases. Inputs that are not valid UTF-8, which a Rust &str cannot hold, are
// left out.
func Inputs() ([]string, error) {
	var base []string
	if *inputs != "" {
		data, err := os.ReadFile(corpus.Locate(*inputs))
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
			base = append(base, Unescape(line))
		}
	}
	if *samples != "" {
		files, err := corpus.FromSamples(*samples)
		if err != nil {
			return nil, err
		}
		var sentences []string
		for _, f := range files {
			sentences = append(sentences, string(f.Src))
		}
		base = append(base, sentences...)
		for i := 0; i+1 < len(sentences); i += 2 {
			base = append(base, sentences[i]+"\n"+sentences[i+1])
		}
		base = append(base, strings.Join(sentences, "\n"))
	}
	if *jsonIn != "" {
		data, err := os.ReadFile(corpus.Locate(*jsonIn))
		if err != nil {
			return nil, err
		}
		var strs []string
		if err := json.Unmarshal(data, &strs); err != nil {
			return nil, err
		}
		base = append(base, strs...)
	}
	all := append(append([]string{}, base...), Mutants(base)...)
	all = append(all, "", " ", "\n", "\r\n", "\x00", "\u00e9", "\U0001F600", "\t\t")
	if *manifest != "" {
		files, err := corpus.FromManifest(*manifest)
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			all = append(all, string(f.Src))
		}
	}
	var out []string
	for _, s := range all {
		if utf8.ValidString(s) {
			out = append(out, s)
		}
	}
	return out, nil
}

// noise are the code points Mutants inserts.
var noise = []rune("$#@`~\\\"'\n\r\t \x00é€→😀{}[]()/*-+=<>!?.,;:|&^%09azAZ_")

// Mutants are each input with three code points inserted, and cut short,
// with a fixed seed.
func Mutants(texts []string) []string {
	rnd := rand.New(rand.NewSource(1))
	var out []string
	for _, s := range texts {
		cs := []rune(s)
		ps := []rune(s)
		for k := 0; k < 3; k++ {
			at := rnd.Intn(len(cs) + 1)
			cs = append(cs[:at], append([]rune{noise[rnd.Intn(len(noise))]}, cs[at:]...)...)
		}
		out = append(out, string(cs))
		if len(ps) > 1 {
			out = append(out, string(ps[:1+rnd.Intn(len(ps)-1)]))
		}
	}
	return out
}

// Unescape reads a line of an inputs file: \n, \r and \t, \xHH, \uHHHH and
// \UHHHHHHHH, and a backslash before any other character for that
// character.
func Unescape(line string) string {
	var b strings.Builder
	rs := []rune(line)
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		if c != '\\' || i+1 >= len(rs) {
			b.WriteRune(c)
			continue
		}
		i++
		e := rs[i]
		digits := map[rune]int{'x': 2, 'u': 4, 'U': 8}[e]
		if digits > 0 && i+digits < len(rs) {
			if v, err := strconv.ParseUint(string(rs[i+1:i+1+digits]), 16, 32); err == nil {
				b.WriteRune(rune(v))
				i += digits
				continue
			}
		}
		switch e {
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		default:
			b.WriteRune(e)
		}
	}
	return b.String()
}
