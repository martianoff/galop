package listen

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	la "github.com/martianoff/galop/differential/listen/antlr"
)

// late is what one use of a parser gave: the lexer's and the parser's errors,
// as their listeners heard them, and each parse's tree and token stream.
type late struct {
	lexer, parser, all []string
	parses             []string
}

// hear is an error listener that adds what it hears to a late.
type hear struct {
	*antlr.DefaultErrorListener
	to    *late
	lexer bool
}

func (h *hear) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	if h.lexer {
		h.to.lexer = append(h.to.lexer, fmt.Sprintf("%d:%d %s", line, column, msg))
		h.to.all = append(h.to.all, "lexer "+h.to.lexer[len(h.to.lexer)-1])
		return
	}
	h.to.parser = append(h.to.parser, fmt.Sprintf("%d:%d %s", line, column, msg))
	h.to.all = append(h.to.all, "parser "+h.to.parser[len(h.to.parser)-1])
}

type parser interface {
	antlr.Parser
	SetTokenStream(antlr.TokenStream)
	SetInputStream(antlr.TokenStream)
	Prog() la.IProgContext
	Item() la.IItemContext
}

// lexers are the lexers compared, each ANTLR's and the one before galop's
// parser: galop's, or ANTLR's own. deferred says the parser holds the lexer's
// errors back until ANTLR's parse would meet them. Another token source
// reports them as galop's parser reads it, to EOF, so before the parser's and
// also past where the parse stops (DESIGN.md, "The Go lexer, antlr flavor").
var lexers = []struct {
	name        string
	antlr, used func(antlr.CharStream) antlr.Lexer
	deferred    bool
}{
	{"plain", as(la.NewListenLexer), as(la.NewListenGalopLexer), true},
	{"code", as(la.NewCodeListenLexer), as(la.NewCodeListenGalopLexer), true},
	{"superClass", as(la.NewSuperListenLexer), as(la.NewSuperListenGalopLexer), false},
	{"ANTLR's own", as(la.NewListenLexer), as(la.NewListenLexer), false},
	{"ANTLR's own, superClass", as(la.NewSuperListenLexer), as(la.NewSuperListenLexer), false},
	{"a wrapper", as(la.NewListenLexer), func(in antlr.CharStream) antlr.Lexer { return wrapper{la.NewListenGalopLexer(in)} }, false},
}

func as[L antlr.Lexer](make func(antlr.CharStream) L) func(antlr.CharStream) antlr.Lexer {
	return func(in antlr.CharStream) antlr.Lexer { return make(in) }
}

// wrapper is a token source of the program's own.
type wrapper struct{ antlr.Lexer }

// attach sets lx up as a program does that has built its parser already: the
// listener, and the line its simulator counts from.
func (l *late) attach(lx antlr.Lexer) {
	lx.RemoveErrorListeners()
	lx.AddErrorListener(&hear{to: l, lexer: true})
	if w, ok := lx.(wrapper); ok {
		lx = w.Lexer
	}
	switch lx := lx.(type) {
	case interface{ CountFrom(line int) }:
		lx.CountFrom(7)
	case interface {
		GetInterpreter() antlr.ILexerATNSimulator
	}:
		lx.GetInterpreter().(*antlr.LexerATNSimulator).Line = 7
	}
}

func (l *late) attachParser(p parser) {
	p.RemoveErrorListeners()
	p.AddErrorListener(&hear{to: l})
}

func newParser(galop bool, s antlr.TokenStream) parser {
	if galop {
		return la.NewListenGalopParser(s)
	}
	return la.NewListenParser(s)
}

func (l *late) parsed(tree antlr.ParserRuleContext, p parser, s *antlr.CommonTokenStream) {
	l.parses = append(l.parses, fmt.Sprintf("%s, stream at %d of %s", antlr.TreesStringTree(tree, nil, p), s.Index(), dump(s.GetAllTokens())))
}

// uses are the ways a program sets a parser up after making it. Each parses
// src with p's rule methods; other is another input's lexer.
var uses = []struct {
	name string
	run  func(t *testing.T, galop bool, lexer func(antlr.CharStream) antlr.Lexer, src string) late
}{
	{"listeners after the parser", func(t *testing.T, galop bool, lexer func(antlr.CharStream) antlr.Lexer, src string) (l late) {
		lx := lexer(antlr.NewInputStream(src))
		s := antlr.NewCommonTokenStream(lx, antlr.TokenDefaultChannel)
		p := newParser(galop, s)
		if s.Size() != 0 || lx.GetInputStream().Index() != 0 {
			t.Fatalf("%q, galop %v: making the parser read %d tokens", src, galop, s.Size())
		}
		l.attach(lx)
		l.attachParser(p)
		l.parsed(p.Prog(), p, s)
		return l
	}},
	{"SetTokenStream before a parse", func(t *testing.T, galop bool, lexer func(antlr.CharStream) antlr.Lexer, src string) (l late) {
		p := newParser(galop, nil)
		l.attachParser(p)
		lx := lexer(antlr.NewInputStream(src))
		s := antlr.NewCommonTokenStream(lx, antlr.TokenDefaultChannel)
		p.SetTokenStream(s)
		l.attach(lx)
		l.parsed(p.Prog(), p, s)
		return l
	}},
	{"SetInputStream after a parse", func(t *testing.T, galop bool, lexer func(antlr.CharStream) antlr.Lexer, src string) (l late) {
		var p parser
		for i, in := range []string{"a b -> ->", src} {
			lx := lexer(antlr.NewInputStream(in))
			s := antlr.NewCommonTokenStream(lx, antlr.TokenDefaultChannel)
			if i == 0 {
				p = newParser(galop, s)
				l.attachParser(p)
			} else {
				p.SetInputStream(s)
			}
			l.attach(lx)
			l.parsed(p.Item(), p, s)
		}
		return l
	}},
	{"a stream given another lexer", func(t *testing.T, galop bool, lexer func(antlr.CharStream) antlr.Lexer, src string) (l late) {
		s := antlr.NewCommonTokenStream(lexer(antlr.NewInputStream("a -> 1 #")), antlr.TokenDefaultChannel)
		p := newParser(galop, s)
		l.attachParser(p)
		lx := lexer(antlr.NewInputStream(src))
		s.SetTokenSource(lx)
		l.attach(lx)
		l.parsed(p.Prog(), p, s)
		return l
	}},
	{"a stream read before the parse", func(t *testing.T, galop bool, lexer func(antlr.CharStream) antlr.Lexer, src string) (l late) {
		lx := lexer(antlr.NewInputStream(src))
		s := antlr.NewCommonTokenStream(lx, antlr.TokenDefaultChannel)
		p := newParser(galop, s)
		l.attach(lx)
		l.attachParser(p)
		if s.LA(1) != antlr.TokenEOF {
			s.Consume()
		}
		l.parsed(p.Prog(), p, s)
		return l
	}},
	{"a rule called again", func(t *testing.T, galop bool, lexer func(antlr.CharStream) antlr.Lexer, src string) (l late) {
		lx := lexer(antlr.NewInputStream(src))
		s := antlr.NewCommonTokenStream(lx, antlr.TokenDefaultChannel)
		p := newParser(galop, s)
		l.attach(lx)
		l.attachParser(p)
		for i := 0; i < 5; i++ {
			l.parsed(p.Item(), p, s)
		}
		return l
	}},
	{"a stream read on after another one's parse", func(t *testing.T, galop bool, lexer func(antlr.CharStream) antlr.Lexer, src string) (l late) {
		var p parser
		var first *antlr.CommonTokenStream
		for _, in := range []string{src, "a # -> 1 # b", "a b # -> #"} {
			lx := lexer(antlr.NewInputStream(in))
			s := antlr.NewCommonTokenStream(lx, antlr.TokenDefaultChannel)
			if first == nil {
				first = s
				p = newParser(galop, s)
				l.attachParser(p)
			} else {
				p.SetTokenStream(s)
			}
			l.attach(lx)
			l.parsed(p.Item(), p, s)
		}
		first.Fill()
		l.parses = append(l.parses, dump(first.GetAllTokens()))
		// Lexers that report as galop's parser reads them interleave the streams'
		// errors otherwise; the order of the rest is compared through all.
		slices.Sort(l.lexer)
		return l
	}},
	{"another parser of the stream", func(t *testing.T, galop bool, lexer func(antlr.CharStream) antlr.Lexer, src string) (l late) {
		lx := lexer(antlr.NewInputStream(src))
		s := antlr.NewCommonTokenStream(lx, antlr.TokenDefaultChannel)
		l.attach(lx)
		p := newParser(galop, s)
		l.attachParser(p)
		l.parsed(p.Item(), p, s)
		p = newParser(galop, s)
		l.attachParser(p)
		l.parsed(p.Prog(), p, s)
		return l
	}},
}

// TestParserReadsNothingBeforeARule checks that galop's parser reads its
// token stream when a rule's method is called, as ANTLR's does: what the
// program sets after making the parser (the lexer's error listener and
// position, the parser's stream) counts, whatever lexer is under it.
func TestParserReadsNothingBeforeARule(t *testing.T) {
	problems := 0
	for _, lx := range lexers {
		for _, use := range uses {
			errors := 0
			for _, src := range append(inputs(), "", "a -> 1 # b -> <x> 2 c ->", "a -> 1 b -> 2 # 3 # #", "1 2 -> 3") {
				want := use.run(t, false, lx.antlr, src)
				got := use.run(t, true, lx.used, src)
				errors += len(want.lexer)
				same := fmt.Sprint(got.parser, got.parses) == fmt.Sprint(want.parser, want.parses)
				switch {
				case lx.deferred:
					same = same && fmt.Sprint(got.all) == fmt.Sprint(want.all)
				case strings.Contains(want.parses[len(want.parses)-1], "<EOF>"):
					same = same && fmt.Sprint(got.lexer) == fmt.Sprint(want.lexer)
				default:
					// ANTLR's parse stopped before EOF: its lexer's errors are the first of galop's.
					same = same && len(got.lexer) >= len(want.lexer) && fmt.Sprint(got.lexer[:len(want.lexer)]) == fmt.Sprint(want.lexer)
				}
				if !same {
					if problems++; problems <= 10 {
						t.Errorf("%s lexer, %s, %q:\ngalop %s\n  %s\nANTLR %s\n  %s", lx.name, use.name, src,
							strings.Join(got.all, "; "), strings.Join(got.parses, "\n  "), strings.Join(want.all, "; "), strings.Join(want.parses, "\n  "))
					}
				}
			}
			if errors == 0 {
				t.Errorf("%s lexer, %s: no lexer error", lx.name, use.name)
			}
		}
	}
	if problems > 10 {
		t.Errorf("%d problems in all", problems)
	}
}

// TestParseAfterAFailedParse checks that a rule's method called after a
// ParseX that failed parses from where that one started.
func TestParseAfterAFailedParse(t *testing.T) {
	l := &late{}
	lx := la.NewListenGalopLexer(antlr.NewInputStream("a -> 1 b -> ->"))
	s := antlr.NewCommonTokenStream(lx, antlr.TokenDefaultChannel)
	p := la.NewListenGalopParser(s)
	l.attachParser(p)
	if _, err := p.ParseItem(); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ParseItem(); err == nil {
		t.Fatal("ParseItem parsed b -> ->")
	}
	if got := p.Item().GetText(); !strings.HasPrefix(got, "b->") || len(l.parser) != 1 || p.GetNumberOfSyntaxErrors() != 1 {
		t.Errorf("Item gave %q and the errors %q", got, l.parser)
	}
	p.SetTokenStream(antlr.NewCommonTokenStream(la.NewListenGalopLexer(antlr.NewInputStream("2")), antlr.TokenDefaultChannel))
	if got := p.Item().GetText(); got != "2" || p.GetNumberOfSyntaxErrors() != 0 {
		t.Errorf("Item gave %q with %d errors", got, p.GetNumberOfSyntaxErrors())
	}
}
