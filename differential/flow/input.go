// Package flow is ANTLR's Go parser for Flow.g4, a dataflow language whose
// predicates decide calls and names (see the grammar), galop's antlr flavor
// next to it, and the input the performance gate parses with both: Flow
// programs made from a fixed seed. ANTLR's default LL parse settles most of
// their statements with full-context prediction, and ANTLR's fastest route
// is an SLL pass, then an LL pass only when it fails; galop's antlr flavor
// has to be at least as fast as that route.
package flow

import (
	"math/rand"
	"strings"
)

// Files and Items size the performance gate's input (see Input).
const (
	Files = 40
	Items = 40
)

// Input is the performance gate's input: files programs of items top-level
// items each, the i-th made from seed i+1.
func Input(files, items int) []string {
	srcs := make([]string, files)
	for i := range srcs {
		srcs[i] = Source(int64(i+1), items)
	}
	return srcs
}

// Source is a program of n top-level items, made from seed.
func Source(seed int64, n int) string {
	g := &gen{r: rand.New(rand.NewSource(seed))}
	for i := 0; i < n; i++ {
		g.item()
		g.b.WriteString("\n")
	}
	return g.b.String()
}

// gen writes random Flow programs. Tokens are separated by spaces but for a
// call's '(' and a number's unit, which touch what comes before them (see
// glue).
type gen struct {
	r *rand.Rand
	b strings.Builder
	// tight says the next token touches the last one.
	tight bool
}

var names = []string{"pump", "valve", "temp", "press", "rate", "x", "y", "limit", "alarm", "sensor", "out", "mean"}
var units = []string{"s", "ms", "hz", "psi"}
var types = []string{"f64", "i64", "str", "bool"}

// w writes tokens, separated by spaces.
func (g *gen) w(s ...string) {
	for _, x := range s {
		if g.b.Len() > 0 && !g.tight {
			g.b.WriteByte(' ')
		}
		g.tight = false
		g.b.WriteString(x)
	}
}

// glue writes s right after what was written last.
func (g *gen) glue(s string) {
	g.tight = true
	g.w(s)
}

func (g *gen) pick(xs []string) string { return xs[g.r.Intn(len(xs))] }

func (g *gen) n(k int) bool { return g.r.Intn(k) == 0 }

func (g *gen) item() {
	switch g.r.Intn(9) {
	case 0:
		g.w("func", g.pick(names))
		g.glue("(")
		for i, k := 0, g.r.Intn(3); i < k; i++ {
			if i > 0 {
				g.w(",")
			}
			g.w(g.pick(names))
			g.typ()
		}
		g.w(")")
		if g.n(2) {
			g.typ()
		}
		g.block(0)
	case 1:
		g.stage(0)
	case 2, 3, 4:
		g.flow(0)
	case 5:
		g.decl(0)
	case 6:
		g.assign(0)
	case 7:
		g.w("inline")
		g.target(0)
	default:
		g.flow(0)
	}
}

func (g *gen) typ() {
	if g.n(5) {
		g.w("chan")
	}
	g.w(g.pick(types))
}

func (g *gen) name() {
	g.w(g.pick(names))
	for g.n(4) {
		g.w(".", g.pick(names))
	}
}

func (g *gen) call(d int) {
	g.name()
	g.glue("(")
	for i, k := 0, g.r.Intn(3); i < k; i++ {
		if i > 0 {
			g.w(",")
		}
		if g.n(2) {
			g.w(g.pick(names), "=")
		}
		g.expr(d + 1)
	}
	g.w(")")
}

func (g *gen) stage(d int) {
	g.w("stage")
	if g.n(2) {
		g.w(g.pick(names))
	}
	g.body(d + 1)
}

func (g *gen) body(d int) {
	g.w("{")
	for i, k := 0, g.r.Intn(4); i < k && d < 3; i++ {
		if i > 0 && g.n(2) {
			g.w(",")
		}
		g.entry(d)
	}
	g.w("}")
}

func (g *gen) entry(d int) {
	switch g.r.Intn(7) {
	case 0:
		g.stage(d)
	case 1:
		g.decl(d)
	case 2:
		g.assign(d)
	case 3, 4:
		g.flow(d)
	case 5:
		g.call(d)
	default:
		// A lone value. (An expression that starts with a call and goes
		// on with an operator makes an SLL pass take the call alternative;
		// see node.)
		g.operand(4)
	}
}

func (g *gen) target(d int) {
	switch g.r.Intn(3) {
	case 0:
		g.stage(d)
	case 1:
		g.call(d)
	default:
		g.name()
	}
}

func (g *gen) flow(d int) {
	g.flowNode(d)
	for i, k := 0, 1+g.r.Intn(3); i < k; i++ {
		g.w(g.pick([]string{"->", "->", "=>"}))
		g.flowNode(d)
	}
}

func (g *gen) flowNode(d int) {
	if g.n(8) && d < 3 {
		g.w("{")
		for i, k := 0, 1+g.r.Intn(2); i < k; i++ {
			if i > 0 {
				g.w(",")
			}
			g.w(g.pick([]string{"true", "false", g.pick(names)}), ":")
			g.node(d + 1)
			if g.n(3) {
				g.w("->")
				g.node(d + 1)
			}
		}
		g.w("}")
		return
	}
	g.node(d)
}

// node is a flow node.
func (g *gen) node(d int) {
	switch g.r.Intn(8) {
	case 0, 1, 2:
		g.name()
	case 3, 4:
		g.call(d)
		if g.n(4) {
			g.w(".", g.pick(names))
		}
	case 5:
		// A value sent down a flow, as in 1 -> valve. (A node that is a
		// longer expression makes an SLL pass take the name alternative
		// and fail, in galop and in ANTLR alike; the gate's input keeps
		// to valid programs both settle in one pass.)
		g.number()
	case 6:
		if d < 3 {
			g.stage(d)
		} else {
			g.name()
		}
	default:
		g.w("next")
	}
}

func (g *gen) decl(d int) {
	g.w(g.pick(names))
	switch g.r.Intn(3) {
	case 0:
		g.typ()
		g.w(":=")
	case 1:
		g.w("$=")
	default:
		g.w(":=")
	}
	g.expr(d)
}

func (g *gen) assign(d int) {
	if g.n(4) {
		g.w(g.pick(names), "[")
		g.expr(d + 1)
		g.w("]", "=")
	} else {
		g.name()
		g.w(g.pick([]string{"=", "+=", "-="}))
	}
	g.expr(d)
}

func (g *gen) block(d int) {
	g.w("{")
	for i, k := 0, 1+g.r.Intn(4); i < k && d < 3; i++ {
		g.stmt(d + 1)
	}
	g.w("}")
}

func (g *gen) stmt(d int) {
	switch g.r.Intn(6) {
	case 0:
		g.decl(d)
	case 1:
		g.assign(d)
	case 2:
		g.w("if")
		g.expr(d)
		g.block(d)
		if g.n(2) {
			g.w("else")
			g.block(d)
		}
	case 3:
		g.w("return")
		g.expr(d)
	default:
		g.expr(d)
	}
}

var operators = []string{"||", "&&", "==", "!=", "<", ">", "<=", ">=", "+", "-", "*", "/", "%"}

func (g *gen) expr(d int) {
	g.operand(d)
	for d < 4 && g.n(3) {
		g.w(g.pick(operators))
		g.operand(d + 1)
	}
}

func (g *gen) operand(d int) {
	switch g.r.Intn(9) {
	case 0:
		g.w(g.pick([]string{"-", "!"}))
		g.operand(d + 1)
	case 1, 2:
		g.number()
	case 3:
		g.w(`"text"`)
	case 4:
		if d < 4 {
			g.call(d)
		} else {
			g.name()
		}
	case 5:
		if d < 4 {
			g.w("(")
			g.expr(d + 1)
			g.w(")")
		} else {
			g.name()
		}
	case 6:
		if d < 4 {
			g.w("[")
			g.expr(d + 1)
			g.w(",")
			g.expr(d + 1)
			g.w("]")
		} else {
			g.number()
		}
	default:
		g.name()
		if g.n(6) && d < 4 {
			g.w("[")
			g.expr(d + 1)
			g.w("]")
		}
	}
}

func (g *gen) number() {
	if g.n(3) {
		g.w("1.5")
	} else {
		g.w("10")
	}
	if g.n(3) {
		g.glue(g.pick(units))
	}
}
