// Package workload is the performance gate's code-grammar input: Attrs.g4
// programs made from a fixed seed, parsed by galop's native parser, whose
// actions run on contexts shaped like ANTLR's, and by ANTLR's generated Go
// parser, both as their users call them. Attrs.g4's actions, arguments,
// return values, locals, @init and @after run on every statement, so the
// input measures the code layer as much as the parse.
package workload

import (
	"math/rand"
	"strconv"
	"strings"

	"github.com/antlr4-go/antlr/v4"

	aa "github.com/martianoff/galop/differential/attrs/antlr"
	na "github.com/martianoff/galop/differential/attrs/native"
)

// Files and Statements size the performance gate's input (see Input).
const (
	Files      = 40
	Statements = 200
)

// Input is the performance gate's input: files programs of statements
// top-level statements each, the i-th made from seed i+1.
func Input(files, statements int) []string {
	srcs := make([]string, files)
	for i := range srcs {
		srcs[i] = Source(int64(i+1), statements)
	}
	return srcs
}

// Source is a program of n top-level statements, made from seed.
func Source(seed int64, n int) string {
	g := &gen{r: rand.New(rand.NewSource(seed))}
	for range n {
		g.stmt(0)
		g.b.WriteByte('\n')
	}
	return g.b.String()
}

// gen writes random Attrs programs.
type gen struct {
	r *rand.Rand
	b strings.Builder
}

var names = []string{"a", "b", "x", "count", "total", "rate", "limit", "out"}

func (g *gen) w(s ...string) {
	for _, x := range s {
		g.b.WriteString(x)
		g.b.WriteByte(' ')
	}
}

func (g *gen) id() string { return names[g.r.Intn(len(names))] }

func (g *gen) num() string { return strconv.Itoa(g.r.Intn(100)) }

func (g *gen) stmt(d int) {
	switch k := g.r.Intn(10); {
	case k < 4:
		g.w(g.id(), "=")
		g.expr(d)
		g.w(";")
	case k == 4:
		g.w("print", g.id())
		for range g.r.Intn(3) {
			g.w(",", g.id())
		}
		g.w(";")
	case k == 5 && d < 3:
		g.w("{")
		for range g.r.Intn(4) {
			g.stmt(d + 1)
		}
		g.w("}")
	case k == 6:
		g.w(g.num(), ";")
	case k == 7:
		g.w("call")
		g.name()
		g.w(";")
	case k == 8:
		g.w("pass", g.num())
		g.name()
		g.w(";")
	default:
		g.w("twice", g.id())
		for range g.r.Intn(2) {
			g.w(",", g.id())
		}
		g.name()
		g.w(";")
	}
}

func (g *gen) name() {
	g.w(g.id())
	for range g.r.Intn(3) {
		g.w(".", g.id())
	}
}

func (g *gen) expr(d int) {
	g.operand(d)
	for range g.r.Intn(3) {
		g.w([]string{"+", "*", "/"}[g.r.Intn(3)])
		g.operand(d)
	}
}

func (g *gen) operand(d int) {
	switch k := g.r.Intn(5); {
	case k < 2:
		g.w(g.num())
	case k < 4 || d > 2:
		g.w(g.id())
	default:
		g.w("(")
		g.expr(d + 1)
		g.w(")")
	}
}

// Native parses src with galop's native parser, lexing it first, and
// returns how many syntax errors it reported and how many lines the actions
// traced. The parse's trace starts empty.
func Native(src string) (errors, actions int) {
	na.Trace = na.Trace[:0]
	p := na.NewAttrsParser(na.AttrsLex(src))
	p.Prog(5)
	return len(p.Errors()), len(na.Trace)
}

// errorCount counts the syntax errors reported to it.
type errorCount struct {
	*antlr.DefaultErrorListener
	n int
}

func (c *errorCount) SyntaxError(antlr.Recognizer, any, int, int, string, antlr.RecognitionException) {
	c.n++
}

// ANTLR parses src with ANTLR's generated parser as it is used out of the
// box (LL prediction: a code grammar's actions rule out a second pass), and
// returns what Native does.
func ANTLR(src string) (errors, actions int) {
	aa.Trace = aa.Trace[:0]
	errs := &errorCount{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := aa.NewAttrsLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := aa.NewAttrsParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	p.Prog(5)
	return errs.n, len(aa.Trace)
}

// Lex lexes src with galop's native lexer, as Native does.
func Lex(src string) { na.AttrsLex(src) }
