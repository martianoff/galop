// Package input is the input the performance gates parse with Chain.g4 (see
// //differential/chain): Java-like statements made from a fixed seed. Their
// prediction makes many contexts that no cached state keeps, which once made
// galop's prediction caches start over every few thousand tokens (galop#132).
package input

import (
	"math/rand"
	"strings"
)

// Files and Statements size the performance gates' input (see Input): about
// 35,000 tokens, past which the prediction caches of galop's Go parsers used to
// start over (both of them, on this input), and within the bounds of both now.
const (
	Files      = 10
	Statements = 20
)

// Input is the performance gates' input: files sources of statements
// statements each, the i-th made from seed i+1.
func Input(files, statements int) []string {
	srcs := make([]string, files)
	for i := range srcs {
		srcs[i] = source(int64(i+1), statements)
	}
	return srcs
}

// source is n statements of Java-like code for Chain.g4, made from seed.
func source(seed int64, n int) string {
	g := &gen{r: rand.New(rand.NewSource(seed))}
	for i := 0; i < n; i++ {
		g.stat(0)
		g.b.WriteString("\n")
	}
	return g.b.String()
}

// gen writes random sentences of Chain.g4, tokens separated by spaces.
type gen struct {
	r *rand.Rand
	b strings.Builder
}

// names and classes are the identifiers gen uses; the lexer makes every one
// an ID, so they only make the text read like Java.
var names = []string{"a", "b", "count", "list", "map", "x", "y", "node", "value", "i", "j", "result"}
var classes = []string{"List", "Map", "String", "Node", "Set", "Optional", "Entry"}

// w writes tokens.
func (g *gen) w(s ...string) {
	for _, x := range s {
		g.b.WriteString(x)
		g.b.WriteString(" ")
	}
}

// pick is one of xs.
func (g *gen) pick(xs []string) string { return xs[g.r.Intn(len(xs))] }

// typ is a type, with type arguments below depth 2.
func (g *gen) typ(d int) {
	if g.r.Intn(4) == 0 {
		g.w(g.pick([]string{"int", "long", "boolean", "double", "char"}))
	} else {
		g.w(g.pick(classes))
		if d < 2 && g.r.Intn(2) == 0 {
			g.w("<")
			k := 1 + g.r.Intn(2)
			for i := 0; i < k; i++ {
				if i > 0 {
					g.w(",")
				}
				if g.r.Intn(6) == 0 {
					g.w("?", "extends")
				}
				g.typ(d + 1)
			}
			g.w(">")
		}
	}
	if g.r.Intn(6) == 0 {
		g.w("[", "]")
	}
}

// stat is a statement at block depth d.
func (g *gen) stat(d int) {
	switch k := g.r.Intn(20); {
	case k < 4:
		g.typ(0)
		g.w(g.pick(names), "=")
		g.expr(0)
		g.w(";")
	case k < 7:
		// A declaration whose type reads as a qualified name up to its arguments.
		g.ambiguousType(0)
		g.w(g.pick(names))
		if g.r.Intn(2) == 0 {
			g.w("=")
			g.expr(0)
		}
		g.w(";")
	case k < 12 || d > 1:
		g.call(1)
		g.w(";")
	case k < 15:
		g.qualified()
		if g.r.Intn(3) == 0 {
			g.w("[")
			g.expr(1)
			g.w("]")
		}
		g.w(g.pick([]string{"=", "+=", "-=", "="}))
		g.expr(0)
		g.w(";")
	case k < 17:
		g.w("if", "(")
		g.expr(1)
		g.w(")")
		g.stat(d + 1)
		if g.r.Intn(2) == 0 {
			g.w("else")
			g.stat(d + 1)
		}
	case k < 19:
		g.w("{")
		for i := g.r.Intn(3); i >= 0; i-- {
			g.stat(d + 1)
		}
		g.w("}")
	default:
		g.w("return")
		g.expr(0)
		g.w(";")
	}
}

// call is a method invoked on a qualified name, then on its results.
func (g *gen) call(d int) {
	g.qualified()
	g.args(d)
	for i := g.r.Intn(3); i > 0; i-- {
		g.w(".")
		if g.r.Intn(5) == 0 {
			g.w("<")
			g.typ(1)
			g.w(">")
		}
		g.w(g.pick(names))
		g.args(d)
	}
}

// qualified is a name with one to four parts.
func (g *gen) qualified() {
	g.w(g.pick(names))
	for i := g.r.Intn(4); i > 0; i-- {
		g.w(".", g.pick(names))
	}
}

// ambiguousType is a class type with type arguments of class types only.
func (g *gen) ambiguousType(d int) {
	g.qualified()
	if d < 3 && g.r.Intn(3) != 0 {
		g.w("<")
		for i := g.r.Intn(3); i >= 0; i-- {
			g.ambiguousType(d + 1)
			if i > 0 {
				g.w(",")
			}
		}
		g.w(">")
	}
}

// binaryOps are the binary operators, of every precedence.
var binaryOps = []string{"||", "&&", "|", "^", "&", "==", "!=", "<", ">", "<=", ">=", "+", "-", "*", "/", "%"}

// expr is an expression at depth d: deeper ones are simpler.
func (g *gen) expr(d int) {
	switch k := g.r.Intn(12); {
	case d > 3 || k < 7:
		g.chain(d)
	case k < 8:
		g.chain(d)
		g.w("?")
		g.expr(d + 1)
		g.w(":")
		g.chain(d + 1)
	case k < 9:
		g.w(g.pick(names), "=")
		g.expr(d + 1)
	default:
		if g.r.Intn(2) == 0 {
			g.w(g.pick(names))
		} else {
			g.w("(", g.pick(names), ",", g.pick(names), ")")
		}
		g.w("->")
		g.expr(d + 1)
	}
}

// chain is operands joined by binary operators of any precedence.
func (g *gen) chain(d int) {
	g.operand(d)
	for i := g.r.Intn(4 - min(d, 3)); i > 0; i-- {
		g.w(g.pick(binaryOps))
		g.operand(d)
	}
}

// operand is an operand of a binary operator.
func (g *gen) operand(d int) {
	switch k := g.r.Intn(16); {
	case d > 5 || k < 10:
		g.primary(d)
	case k < 11:
		g.w("(")
		g.expr(d + 1)
		g.w(")")
	case k < 13:
		g.w("(")
		g.typ(1)
		g.w(")")
		g.primary(d + 1)
	case k < 14:
		g.w("(")
		g.primary(d + 1)
		g.w("instanceof")
		g.typ(1)
		g.w(")")
	default:
		g.w(g.pick([]string{"!", "-", "++"}))
		g.operand(d + 1)
	}
}

// primary is a name, literal, call, creation or the like.
func (g *gen) primary(d int) {
	switch k := g.r.Intn(14); {
	case k < 3:
		g.qualified()
	case k < 4:
		g.w([]string{"1", "42", "0", `"s"`, "true", "null"}[g.r.Intn(6)])
	case k < 5 && d < 6:
		g.w("(")
		g.expr(d + 1)
		g.w(")")
	case k < 6 && d < 6:
		g.w("new", g.pick(classes))
		g.args(d)
	case k < 7:
		g.w(g.pick(classes), "::", g.pick(names))
	case k < 8 && d < 6:
		g.qualified()
		g.w("[")
		g.expr(d + 1)
		g.w("]")
	case k < 9:
		g.w(g.pick(classes), ".", "class")
	case d < 6:
		g.call(d + 1)
	default:
		g.w(g.pick(names))
	}
}

// args is an argument list, whose arguments are often calls.
func (g *gen) args(d int) {
	g.w("(")
	for i := g.r.Intn(3); i > 0; i-- {
		if d < 5 && g.r.Intn(2) == 0 {
			g.call(d + 1)
		} else {
			g.expr(d + 1)
		}
		if i > 1 {
			g.w(",")
		}
	}
	g.w(")")
}
