package convert

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	ga "github.com/martianoff/galop/differential/convert/early/antlr"
	gn "github.com/martianoff/galop/differential/convert/early/native"
)

// earlyEntries are Early.g4's entry rules: prog may end before the input
// does, whole ends with EOF. They run ANTLR's parser, the antlr flavor's rule
// method and its Parse<Rule>, and the native flavor.
var earlyEntries = map[string]struct {
	antlr  func(*ga.EarlyParser) antlr.ParserRuleContext
	rule   func(*ga.EarlyGalopParser) antlr.ParserRuleContext
	parse  func(*ga.EarlyGalopParser) (antlr.ParserRuleContext, error)
	native func(string) (string, error)
}{
	"prog": {
		func(p *ga.EarlyParser) antlr.ParserRuleContext { return p.Prog() },
		func(p *ga.EarlyGalopParser) antlr.ParserRuleContext { return p.Prog() },
		func(p *ga.EarlyGalopParser) (antlr.ParserRuleContext, error) { return p.ParseProg() },
		func(src string) (string, error) {
			n, err := gn.ParseProg(gn.EarlyLex(src))
			if err != nil {
				return "", err
			}
			return n.ToStringTree(), nil
		},
	},
	"whole": {
		func(p *ga.EarlyParser) antlr.ParserRuleContext { return p.Whole() },
		func(p *ga.EarlyGalopParser) antlr.ParserRuleContext { return p.Whole() },
		func(p *ga.EarlyGalopParser) (antlr.ParserRuleContext, error) { return p.ParseWhole() },
		func(src string) (string, error) {
			n, err := gn.ParseWhole(gn.EarlyLex(src))
			if err != nil {
				return "", err
			}
			return n.ToStringTree(), nil
		},
	},
}

// earlyErrors collects a parser's syntax errors.
type earlyErrors struct {
	antlr.DefaultErrorListener
	msgs []string
}

func (e *earlyErrors) SyntaxError(_ antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	e.msgs = append(e.msgs, fmt.Sprintf("line %d:%d %s", line, column, msg))
}

// earlyResult is a parse's tree and errors.
type earlyResult struct {
	tree string
	errs []string
}

// first is the result of a parse that stops at its first error.
func (r earlyResult) first() earlyResult {
	if len(r.errs) > 0 {
		return earlyResult{errs: r.errs[:1]}
	}
	return r
}

func (r earlyResult) equal(o earlyResult) bool {
	return r.tree == o.tree && slices.Equal(r.errs, o.errs)
}

func earlyStream(src string) antlr.TokenStream {
	return antlr.NewCommonTokenStream(ga.NewEarlyLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel)
}

// TestParsersKeepNothingOfAParse parses with one parser, and with the native
// flavor's pooled ones, first input that ends early, where a parse meets an
// SLL conflict and runs again with ANTLR's choices, and then every short input
// from both entries: the results must be a new ANTLR parser's.
func TestParsersKeepNothingOfAParse(t *testing.T) {
	var srcs []string
	words := []string{""}
	for range 4 {
		for _, w := range words {
			for _, entry := range []string{"1", "2", "3"} {
				srcs = append(srcs, entry+w)
			}
		}
		var longer []string
		for _, w := range words {
			for _, c := range []string{"a", "b", "c"} {
				longer = append(longer, w+" "+c)
			}
		}
		words = longer
	}
	listener := &earlyErrors{}
	parser := ga.NewEarlyGalopParser(nil)
	parser.RemoveErrorListeners()
	parser.AddErrorListener(listener)
	invalid := 0
	for _, src := range srcs {
		for name, e := range earlyEntries {
			errs := &earlyErrors{}
			p := ga.NewEarlyParser(earlyStream(src))
			p.RemoveErrorListeners()
			p.AddErrorListener(errs)
			want := earlyResult{tree: antlr.TreesStringTree(e.antlr(p), p.GetRuleNames(), nil), errs: errs.msgs}
			if len(want.errs) > 0 {
				invalid++
			}
			for _, before := range []string{"1 b a b", "3 a b a"} {
				if n, err := earlyEntries["prog"].native(before); err != nil {
					t.Fatalf("prog %q: %v after %s", before, err, n)
				}
				tree, err := e.native(src)
				if got := earlyFirst(tree, err); !got.equal(want.first()) {
					t.Errorf("native, %s %q after %q: %v, want %v", name, src, before, got, want.first())
				}

				for _, call := range []func() earlyResult{
					func() earlyResult {
						ctx, err := e.parse(parser)
						if err != nil {
							return earlyFirst("", err)
						}
						return earlyFirst(antlr.TreesStringTree(ctx, parser.GetRuleNames(), nil), nil)
					},
					func() earlyResult {
						listener.msgs = nil
						ctx := e.rule(parser)
						return earlyResult{antlr.TreesStringTree(ctx, parser.GetRuleNames(), nil), listener.msgs}.first()
					},
				} {
					parser.SetTokenStream(earlyStream(before))
					if _, err := parser.ParseProg(); err != nil {
						t.Fatalf("antlr flavor, prog %q: %v", before, err)
					}
					parser.SetTokenStream(earlyStream(src))
					if got := call(); !got.equal(want.first()) {
						t.Errorf("antlr flavor, %s %q after %q: %v, want %v", name, src, before, got, want.first())
					}
				}
			}
		}
	}
	if invalid < 50 {
		t.Errorf("only %d parses have a syntax error, want at least 50", invalid)
	}
}

func earlyFirst(tree string, err error) earlyResult {
	if err != nil {
		return earlyResult{errs: []string{err.Error()}}
	}
	return earlyResult{tree: tree}
}

// TestOnlyItselfCalls checks rules that only call themselves as the entry. ANTLR
// lets EOF follow only a rule nothing calls, so at the end of the input it finds
// no alternative, though the rule can end there: its code has no case for EOF
// (alone), or its prediction has nowhere to go (run, tail, ops, ranges). Where some other
// token can follow a nested call (group, again), prediction falls back on an
// alternative that ended the rule.
func TestOnlyItselfCalls(t *testing.T) {
	for _, e := range []struct {
		name    string
		sources []string
		// fails is a source with no alternative at its end, if there is one.
		fails  string
		antlr  func(*ga.EarlyParser) antlr.Tree
		galop  func(*ga.EarlyGalopParser) antlr.Tree
		first  func(*ga.EarlyGalopParser) (antlr.Tree, error)
		native func(*gn.EarlyTokens) (interface{ ToStringTree() string }, error)
	}{
		{"alone", []string{"", "c", "a b", "a c b", "a a b b", "a", "b"}, "",
			func(p *ga.EarlyParser) antlr.Tree { return p.Alone() },
			func(p *ga.EarlyGalopParser) antlr.Tree { return p.Alone() },
			func(p *ga.EarlyGalopParser) (antlr.Tree, error) { return p.ParseAlone() },
			func(ts *gn.EarlyTokens) (interface{ ToStringTree() string }, error) { return gn.ParseAlone(ts) }},
		{"run", []string{"", "a", "a a", "b", "a b", "a a c", "b a", "a b a"}, "a a",
			func(p *ga.EarlyParser) antlr.Tree { return p.Run() },
			func(p *ga.EarlyGalopParser) antlr.Tree { return p.Run() },
			func(p *ga.EarlyGalopParser) (antlr.Tree, error) { return p.ParseRun() },
			func(ts *gn.EarlyTokens) (interface{ ToStringTree() string }, error) { return gn.ParseRun(ts) }},
		{"tail", []string{"", "a", "a a", "b", "a b", "a a c", "b a", "a b a"}, "a",
			func(p *ga.EarlyParser) antlr.Tree { return p.Tail() },
			func(p *ga.EarlyGalopParser) antlr.Tree { return p.Tail() },
			func(p *ga.EarlyGalopParser) (antlr.Tree, error) { return p.ParseTail() },
			func(ts *gn.EarlyTokens) (interface{ ToStringTree() string }, error) { return gn.ParseTail(ts) }},
		{"ops", []string{"", "a", "a b a", "a b", "a c"}, "a",
			func(p *ga.EarlyParser) antlr.Tree { return p.Ops() },
			func(p *ga.EarlyGalopParser) antlr.Tree { return p.Ops() },
			func(p *ga.EarlyGalopParser) (antlr.Tree, error) { return p.ParseOps() },
			func(ts *gn.EarlyTokens) (interface{ ToStringTree() string }, error) { return gn.ParseOps(ts) }},
		{"group", []string{"", "a", "a b a", "c a c", "a b c a c", "c a"}, "-",
			func(p *ga.EarlyParser) antlr.Tree { return p.Group() },
			func(p *ga.EarlyGalopParser) antlr.Tree { return p.Group() },
			func(p *ga.EarlyGalopParser) (antlr.Tree, error) { return p.ParseGroup() },
			func(ts *gn.EarlyTokens) (interface{ ToStringTree() string }, error) { return gn.ParseGroup(ts) }},
		{"ranges", []string{"", "a", "a b c", "a b c b a", "a b a b a", "a b c b a b a", "c b", "a c"}, "a",
			func(p *ga.EarlyParser) antlr.Tree { return p.Ranges() },
			func(p *ga.EarlyGalopParser) antlr.Tree { return p.Ranges() },
			func(p *ga.EarlyGalopParser) (antlr.Tree, error) { return p.ParseRanges() },
			func(ts *gn.EarlyTokens) (interface{ ToStringTree() string }, error) { return gn.ParseRanges(ts) }},
		{"again", []string{"", "b", "a b b", "a b b a", "b a b a", "b b"}, "-",
			func(p *ga.EarlyParser) antlr.Tree { return p.Again() },
			func(p *ga.EarlyGalopParser) antlr.Tree { return p.Again() },
			func(p *ga.EarlyGalopParser) (antlr.Tree, error) { return p.ParseAgain() },
			func(ts *gn.EarlyTokens) (interface{ ToStringTree() string }, error) { return gn.ParseAgain(ts) }},
	} {
		for _, src := range e.sources {
			errs := &earlyErrors{}
			p := ga.NewEarlyParser(earlyStream(src))
			p.RemoveErrorListeners()
			p.AddErrorListener(errs)
			want := earlyResult{antlr.TreesStringTree(e.antlr(p), p.GetRuleNames(), nil), errs.msgs}
			if src == e.fails && (len(errs.msgs) != 1 || !strings.HasSuffix(errs.msgs[0], "no viable alternative at input '<EOF>'")) {
				t.Errorf("%s: ANTLR reports %q on %q", e.name, errs.msgs, src)
			}

			errs = &earlyErrors{}
			g := ga.NewEarlyGalopParser(earlyStream(src))
			g.RemoveErrorListeners()
			g.AddErrorListener(errs)
			if got := (earlyResult{antlr.TreesStringTree(e.galop(g), g.GetRuleNames(), nil), errs.msgs}); !got.equal(want) {
				t.Errorf("%s, antlr flavor's rule method, %q: %v, want %v", e.name, src, got, want)
			}

			g = ga.NewEarlyGalopParser(earlyStream(src))
			ctx, err := e.first(g)
			tree := ""
			if err == nil {
				tree = antlr.TreesStringTree(ctx, g.GetRuleNames(), nil)
			}
			if got := earlyFirst(tree, err); !got.equal(want.first()) {
				t.Errorf("%s, antlr flavor, %q: %v, want %v", e.name, src, got, want.first())
			}

			n, err := e.native(gn.EarlyLex(src))
			tree = ""
			if err == nil {
				tree = n.ToStringTree()
			}
			if got := earlyFirst(tree, err); !got.equal(want.first()) {
				t.Errorf("%s, native, %q: %v, want %v", e.name, src, got, want.first())
			}
		}
	}
}
