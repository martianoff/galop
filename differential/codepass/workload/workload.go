// Package workload is the performance gate's input for the first pass of a
// native parser whose grammar has code: Pass.g4 programs made from a fixed
// seed, three in four without a statement that runs code, as most statements
// of PostgreSQL's grammar are. galop's native parser, called for the native
// tree, parses those without ANTLR's contexts; the others show what a pass
// that stops costs.
package workload

import (
	"math/rand"
	"strings"

	"github.com/antlr4-go/antlr/v4"

	pa "github.com/martianoff/galop/differential/codepass/antlr"
	pn "github.com/martianoff/galop/differential/codepass/native"
)

// Files and Statements size the performance gate's input (see Input).
const (
	Files      = 400
	Statements = 20
)

// Input is the performance gate's input: files programs of statements
// statements each, the i-th made from seed i+1.
func Input(files, statements int) []string {
	srcs := make([]string, files)
	for i := range srcs {
		srcs[i] = Source(int64(i+1), statements)
	}
	return srcs
}

var (
	free = []string{"row a in (c);", "row f(a, c);", "row (f(a, f(c)));", "row f(a in (c), g(d));", "arg [[a]];", "at a a;", "set a = c;", "row a in (c) in (d);", "row (a, c) in (d);"}
	code = []string{"on;", "if a a;", "call a;", "many a a;", "loc a b;", "sum a - a * c;"}
)

// Source is a program of n statements, made from seed. Every fourth seed's
// has one statement in five that runs code.
func Source(seed int64, n int) string {
	r := rand.New(rand.NewSource(seed))
	var b strings.Builder
	for range n {
		from := free
		if seed%4 == 0 && r.Intn(5) == 0 {
			from = code
		}
		b.WriteString(from[r.Intn(len(from))])
		b.WriteByte('\n')
	}
	return b.String()
}

// Native parses src with galop's native parser for the native tree, lexing it
// first, and returns how many syntax errors it reported and how many lines
// the actions traced.
func Native(src string) (errors, actions int) {
	pn.Trace, pn.On = pn.Trace[:0], true
	_, errs := pn.ParseProgWithRecovery(pn.PassLex(src))
	return len(errs), len(pn.Trace)
}

// errorCount counts the syntax errors reported to it.
type errorCount struct {
	*antlr.DefaultErrorListener
	n int
}

func (c *errorCount) SyntaxError(antlr.Recognizer, any, int, int, string, antlr.RecognitionException) {
	c.n++
}

// SLLFirst parses src with ANTLR's generated parser by its fastest route, SLL
// prediction, and LL again only after a syntax error, which runs the actions
// again, and returns what Native does.
func SLLFirst(src string) (errors, actions int) {
	if errors, actions = parse(src, antlr.PredictionModeSLL); errors > 0 {
		return parse(src, antlr.PredictionModeLL)
	}
	return errors, actions
}

func parse(src string, mode int) (errors, actions int) {
	pa.Trace, pa.On = pa.Trace[:0], true
	errs := &errorCount{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := pa.NewPassLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := pa.NewPassParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	p.GetInterpreter().SetPredictionMode(mode)
	p.Prog()
	return errs.n, len(pa.Trace)
}

// Lex lexes src with galop's native lexer, as Native does.
func Lex(src string) { pn.PassLex(src) }
