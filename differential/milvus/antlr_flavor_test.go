package milvus

import (
	"fmt"
	"runtime"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	plan "github.com/martianoff/galop/differential/convert/plan/antlr"
)

// probe records what error listeners see: each error's position and message
// and, from the recognizer, what galop#121 found the antlr flavor answering
// wrongly or panicking on: a lexer's GetText, a parser's IsExpectedToken and
// GetExpectedTokensWithinCurrentRule.
type probe struct {
	*antlr.DefaultErrorListener
	reports []string
}

func (r *probe) SyntaxError(rec antlr.Recognizer, _ any, line, column int, msg string, _ antlr.RecognitionException) {
	switch rec := rec.(type) {
	case interface {
		IsExpectedToken(int) bool
		GetExpectedTokensWithinCurrentRule() *antlr.IntervalSet
	}:
		r.reports = append(r.reports, fmt.Sprintf("%d:%d %s | expects EOF %v | within rule %v", line, column, msg,
			rec.IsExpectedToken(antlr.TokenEOF), rec.GetExpectedTokensWithinCurrentRule()))
	case interface{ GetText() string }:
		r.reports = append(r.reports, fmt.Sprintf("%d:%d %s | text %q", line, column, msg, rec.GetText()))
	}
}

// parseWith parses q as Expr with a lexer and a parser, ANTLR's or galop's,
// with r as both's error listener.
func parseWith(q string, r *probe, galop bool) {
	var lexer antlr.Lexer
	if galop {
		lexer = plan.NewPlanGalopLexer(antlr.NewInputStream(q))
	} else {
		lexer = plan.NewPlanLexer(antlr.NewInputStream(q))
	}
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(r)
	stream := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	if galop {
		p := plan.NewPlanGalopParser(stream)
		p.RemoveErrorListeners()
		p.AddErrorListener(r)
		p.Expr()
		return
	}
	p := plan.NewPlanParser(stream)
	p.RemoveErrorListeners()
	p.AddErrorListener(r)
	p.Expr()
}

// TestListenersSeeANTLRsAnswers checks, on the inputs of galop#119 and
// galop#121, that the antlr flavor's error listeners get ANTLR's reports, in
// ANTLR's order, and that what they ask the recognizer answers as ANTLR's:
// before the fix IsExpectedToken panicked on `a > `, the expected tokens
// within the rule of `(a` were some fifty, and the lexer's GetText panicked
// on `a # 1`.
func TestListenersSeeANTLRsAnswers(t *testing.T) {
	for _, q := range []string{
		`a > `, `(a`, `a # 1`, `a # # 1`, `# a > 1 #`, "id == 1 ####",
		`a > 1 b`, `a in [1, # 2]`, "a > 1 and\n# b < 2 #", `#`, `a ==`,
	} {
		want, got := &probe{}, &probe{}
		parseWith(q, want, false)
		parseWith(q, got, true)
		if strings.Join(got.reports, "\n") != strings.Join(want.reports, "\n") {
			t.Errorf("%q: the antlr flavor's listener sees\n  %s\nANTLR's sees\n  %s", q,
				strings.Join(got.reports, "\n  "), strings.Join(want.reports, "\n  "))
		}
	}
}

// firstReport measures the heap when the lexer's first error is reported: the
// parser has read all the tokens then, and holds all the errors.
type firstReport struct {
	*antlr.DefaultErrorListener
	seen bool
	mem  runtime.MemStats
}

func (f *firstReport) SyntaxError(antlr.Recognizer, any, int, int, string, antlr.RecognitionException) {
	if !f.seen {
		f.seen = true
		runtime.GC()
		runtime.ReadMemStats(&f.mem)
	}
}

// TestHeldLexErrorsTakeNoMemoryEach checks galop#119: the antlr flavor parser
// reads all the tokens first and holds the lexer's errors back until ANTLR's
// parse would reach them; holding them must not cost memory per invalid
// character. 200,000 of them used to keep about 40 MB.
func TestHeldLexErrorsTakeNoMemoryEach(t *testing.T) {
	const n = 200_000
	input := "id == 1 " + strings.Repeat("#", n/2) + " " + strings.Repeat("# ", n/4)
	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	r := &probe{}
	first := &firstReport{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := plan.NewPlanGalopLexer(antlr.NewInputStream(input))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(first)
	lexer.AddErrorListener(r)
	p := plan.NewPlanGalopParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.Expr()
	// The input itself is held three ways (the stream's runes, the lexer's
	// text, the parser's): about 6 bytes per character.
	if held := int64(first.mem.HeapAlloc) - int64(before.HeapAlloc); held > 10*int64(len(input)) {
		t.Errorf("the parser holds %d bytes of %d bytes of input when it reports the first error", held, len(input))
	}
	if want := n/2 + n/4; len(r.reports) != want {
		t.Errorf("%d token recognition errors reported, want %d", len(r.reports), want)
	}
	runtime.KeepAlive(p)
}
