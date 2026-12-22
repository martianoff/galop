// Package cypher measures galop's antlr flavor on openCypher queries: the
// grammar is openCypher's Cypher.g4 (testdata/grammars), whose whitespace is
// a token the rules name and whose property lookups and projection items
// need lookahead past a whole expression; the input is queries made from a
// fixed seed (see Input). It parses them as a drop-in for ANTLR's generated
// parser does (Galop) and as ANTLR's parser does (LL), each with a fresh
// lexer and parser per query.
package cypher

import (
	"math/rand"
	"strings"
)

// Queries is how many queries the performance gate parses.
const Queries = 500

// Input is n queries, the i-th made from seed i+1: reading clauses (MATCH,
// OPTIONAL MATCH, UNWIND, WITH) and updating ones (CREATE, MERGE, SET,
// DELETE) ending in RETURN, as applications write them.
func Input(n int) []string {
	qs := make([]string, n)
	for i := range qs {
		g := &gen{r: rand.New(rand.NewSource(int64(i + 1)))}
		g.query()
		qs[i] = strings.Join(g.out, " ")
	}
	return qs
}

var (
	vars   = []string{"n", "m", "a", "b", "p", "r", "x", "node", "user", "item"}
	labels = []string{"Person", "Movie", "User", "Order", "Product", "Company", "Tag"}
	types  = []string{"KNOWS", "ACTED_IN", "BOUGHT", "FOLLOWS", "WORKS_AT", "HAS_TAG"}
	props  = []string{"name", "id", "age", "title", "createdAt", "score", "email", "status", "count"}
	params = []string{"$name", "$id", "$max", "$ids", "$since", "$props", "$0"}
	funcs  = []string{"count", "toLower", "size", "coalesce", "id", "labels", "type", "collect", "sum"}
	comps  = []string{"=", "<>", "<", ">", "<=", ">="}
)

// gen writes one query's tokens to out.
type gen struct {
	r   *rand.Rand
	out []string
}

func (g *gen) w(s ...string)           { g.out = append(g.out, s...) }
func (g *gen) pick(xs []string) string { return xs[g.r.Intn(len(xs))] }
func (g *gen) chance(n int) bool       { return g.r.Intn(n) == 0 }
func (g *gen) sep(i int, s string) {
	if i > 0 {
		g.w(s)
	}
}

// query is a single-part or multi-part query, sometimes a UNION of two.
func (g *gen) query() {
	g.single()
	if g.chance(12) {
		g.w(g.pick([]string{"UNION", "UNION ALL"}))
		g.single()
	}
}

// single is reading clauses, then RETURN, or updating clauses with an
// optional RETURN.
func (g *gen) single() {
	for i := 1 + g.r.Intn(3); i > 0; i-- {
		g.reading()
	}
	if g.chance(3) {
		for i := 1 + g.r.Intn(2); i > 0; i-- {
			g.updating()
		}
		if g.chance(2) {
			g.ret("RETURN")
		}
		return
	}
	g.ret("RETURN")
}

func (g *gen) reading() {
	switch k := g.r.Intn(10); {
	case k < 6:
		if g.chance(5) {
			g.w("OPTIONAL")
		}
		g.w("MATCH")
		g.pattern()
		if g.chance(2) {
			g.w("WHERE")
			g.expr(0)
		}
	case k < 8:
		g.ret("WITH")
		if g.chance(3) {
			g.w("WHERE")
			g.expr(0)
		}
	default:
		g.w("UNWIND")
		if g.chance(2) {
			g.w(g.pick(params))
		} else {
			g.list(1)
		}
		g.w("AS", g.pick(vars))
	}
}

func (g *gen) updating() {
	switch g.r.Intn(5) {
	case 0, 1:
		g.w("CREATE")
		g.pattern()
	case 2:
		g.w("MERGE")
		g.part()
		if g.chance(2) {
			g.w("ON", g.pick([]string{"CREATE", "MATCH"}), "SET")
			g.setItem()
		}
	case 3:
		g.w("SET")
		for i, n := 0, 1+g.r.Intn(3); i < n; i++ {
			g.sep(i, ",")
			g.setItem()
		}
	default:
		if g.chance(2) {
			g.w("DETACH")
		}
		g.w("DELETE", g.pick(vars))
	}
}

func (g *gen) setItem() {
	switch g.r.Intn(3) {
	case 0:
		g.w(g.pick(vars), "=", g.pick(params))
	case 1:
		g.w(g.pick(vars), "+=", g.pick(params))
	default:
		g.w(g.pick(vars)+"."+g.pick(props), "=")
		g.expr(1)
	}
}

// ret is RETURN or WITH with its projection, ORDER BY, SKIP and LIMIT.
func (g *gen) ret(kw string) {
	g.w(kw)
	if g.chance(6) {
		g.w("DISTINCT")
	}
	if g.chance(10) {
		g.w("*")
	} else {
		for i, n := 0, 1+g.r.Intn(4); i < n; i++ {
			g.sep(i, ",")
			g.expr(1)
			if g.chance(2) {
				g.w("AS", g.pick(vars)+g.pick([]string{"", "Name", "Count", "List"}))
			}
		}
	}
	if g.chance(3) {
		g.w("ORDER BY")
		for i, n := 0, 1+g.r.Intn(2); i < n; i++ {
			if i > 0 {
				// The grammar allows no space before ORDER BY's commas.
				g.out[len(g.out)-1] += ","
			}
			g.expr(2)
			if g.chance(2) {
				g.w(g.pick([]string{"ASC", "DESC", "DESCENDING"}))
			}
		}
	}
	if g.chance(5) {
		g.w("SKIP", g.pick([]string{"10", "$offset"}))
	}
	if g.chance(3) {
		g.w("LIMIT", g.pick([]string{"1", "25", "100", "$max"}))
	}
}

func (g *gen) pattern() {
	for i, n := 0, 1+g.r.Intn(2); i < n; i++ {
		g.sep(i, ",")
		g.part()
	}
}

// part is a path: nodes joined by relationships, sometimes named.
func (g *gen) part() {
	if g.chance(6) {
		g.w(g.pick(vars), "=")
	}
	g.node()
	for i := g.r.Intn(3); i > 0; i-- {
		g.rel()
		g.node()
	}
}

func (g *gen) node() {
	s := "("
	if g.chance(5) {
		g.w(s + ")")
		return
	}
	s += g.pick(vars)
	if g.chance(2) {
		s += ":" + g.pick(labels)
	}
	g.w(s)
	if g.chance(3) {
		g.mapLit(2)
	}
	g.w(")")
}

func (g *gen) rel() {
	left, right := "-", "-"
	switch g.r.Intn(3) {
	case 0:
		left = "<-"
	case 1:
		right = "->"
	}
	if g.chance(4) {
		g.w(left + right)
		return
	}
	d := "["
	if g.chance(2) {
		d += g.pick(vars)
	}
	d += ":" + g.pick(types)
	if g.chance(3) {
		d += "|" + g.pick(types)
	}
	if g.chance(5) {
		d += g.pick([]string{"*", "*1..3", "*..5", "*2"})
	}
	g.w(left + d)
	if g.chance(5) {
		g.mapLit(2)
	}
	g.w("]" + right)
}

func (g *gen) mapLit(d int) {
	g.w("{")
	for i, n := 0, g.r.Intn(3); i < n; i++ {
		g.sep(i, ",")
		g.w(g.pick(props), ":")
		g.expr(d + 1)
	}
	g.w("}")
}

func (g *gen) list(d int) {
	g.w("[")
	for i, n := 0, g.r.Intn(4); i < n; i++ {
		g.sep(i, ",")
		g.expr(d + 1)
	}
	g.w("]")
}

// expr is an expression at nesting depth d: comparisons and boolean
// operators over terms, mostly property lookups.
func (g *gen) expr(d int) {
	if d < 2 && g.chance(4) {
		g.term(d)
		g.w(g.pick([]string{"AND", "OR", "XOR"}))
		g.term(d)
		return
	}
	if d < 3 && g.chance(8) {
		g.w("NOT")
	}
	g.term(d)
}

func (g *gen) term(d int) {
	g.arith(d)
	switch g.r.Intn(8) {
	case 0, 1, 2:
		g.w(g.pick(comps))
		g.arith(d)
	case 3:
		g.w(g.pick([]string{"STARTS WITH", "ENDS WITH", "CONTAINS"}), "'"+g.pick(props)+"'")
	case 4:
		g.w(g.pick([]string{"IS NULL", "IS NOT NULL"}))
	case 5:
		g.w("IN")
		if g.chance(2) {
			g.w(g.pick(params))
		} else {
			g.list(d + 1)
		}
	}
}

func (g *gen) arith(d int) {
	g.atom(d)
	if d < 3 && g.chance(5) {
		g.w(g.pick([]string{"+", "-", "*", "/", "%"}))
		g.atom(d + 1)
	}
}

// atom is mostly a property lookup (n.name), the openCypher grammar's
// costliest decision to make, and sometimes a call, literal or CASE.
func (g *gen) atom(d int) {
	switch k := g.r.Intn(20); {
	case k < 9:
		s := g.pick(vars) + "." + g.pick(props)
		if g.chance(6) {
			s += "." + g.pick(props)
		}
		g.w(s)
	case k < 11:
		g.w(g.pick(vars))
	case k < 13:
		g.w(g.pick(params))
	case k < 15 && d < 3:
		g.w(g.pick(funcs) + "(")
		if g.chance(6) {
			g.w("DISTINCT")
		}
		g.expr(d + 1)
		if g.chance(4) {
			g.w(",")
			g.expr(d + 1)
		}
		g.w(")")
	case k < 16:
		g.w(g.pick([]string{"'abc'", "\"x y\"", "''"}))
	case k < 17:
		g.w(g.pick([]string{"1", "42", "3.14", "0x1F", "true", "false", "null"}))
	case k < 18 && d < 2:
		g.w("CASE")
		for i := 1 + g.r.Intn(2); i > 0; i-- {
			g.w("WHEN")
			g.expr(d + 1)
			g.w("THEN")
			g.atom(d + 1)
		}
		if g.chance(2) {
			g.w("ELSE")
			g.atom(d + 1)
		}
		g.w("END")
	case k < 19 && d < 2:
		g.list(d)
	default:
		g.w("(")
		g.expr(d + 1)
		g.w(")")
	}
}
