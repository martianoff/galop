// Command random writes a grammar of random left-recursive rules whose operators
// start alike, with the same rule, token or block, and inputs for it. The random
// grammars galop was compared with before had no two operators that start with the
// same rule, and so missed how ANTLR's precedence filter treats them (see
// Operators.g4).
//
// Usage: random -name <grammar> [-rules n] [-seed n] -grammar <file> -inputs <file>
//
// The grammar has -rules rules that share nothing but tokens, each chosen by an
// input's first token. Its entries are prog, which ends with EOF, and part, which
// does not. The inputs are, for each rule, every input of up to two tokens and
// longer random ones, in galop-sample's format (each one's length in bytes, a
// newline, the input and a newline).
package main

import (
	"flag"
	"fmt"
	"log"
	"math/rand"
	"os"
	"strings"
)

// tokens are the operators' tokens; X is an operand.
var tokens = []string{"A", "B", "C", "D"}

// maker makes the rules of one group, g<n>.
type maker struct {
	*rand.Rand
	n   int
	ops []string
}

func (m *maker) one(of ...string) string { return of[m.Intn(len(of))] }

// operators are one to three rules of a token or two, which may start with each
// other.
func (m *maker) operators() string {
	var b strings.Builder
	for k := 1 + m.Intn(3); k > 0; k-- {
		name := fmt.Sprintf("o%d_%d", m.n, len(m.ops))
		var alts []string
		for a := 1 + m.Intn(2); a > 0; a-- {
			alt := []string{m.one(tokens[:3]...)}
			if len(m.ops) > 0 && m.Intn(3) == 0 {
				alt[0] = m.one(m.ops...)
			}
			if m.Intn(4) == 0 {
				alt = append(alt, m.one(tokens[:3]...))
			}
			alts = append(alts, strings.Join(alt, " "))
		}
		fmt.Fprintf(&b, "%s : %s ;\n", name, strings.Join(alts, " | "))
		m.ops = append(m.ops, name)
	}
	return b.String()
}

// start is how an operator starts: a rule, a token, one of two, or one before
// another token that may be left out.
func (m *maker) start() string {
	either := append(append([]string{}, m.ops...), tokens[:3]...)
	switch k := m.Intn(10); {
	case k < 5:
		return m.one(m.ops...)
	case k < 7:
		return m.one(tokens[:3]...)
	case k < 9:
		return "(" + m.one(either...) + " | " + m.one(append(either, m.one(tokens[:3]...)+" "+m.one(tokens[:3]...))...) + ")"
	default:
		return m.one(either...) + "? " + m.one(tokens[:3]...)
	}
}

// expression is left-recursive rule name, with binary, suffix and prefix
// operators; other, if not empty, is a rule it can be too.
func (m *maker) expression(name, other string) string {
	var alts []string
	for k := 2 + m.Intn(3); k > 0; k-- {
		switch p := m.Intn(20); {
		case p < 11:
			alts = append(alts, m.one("", "", "", "<assoc = right> ")+name+" "+m.start()+" "+name)
		case p < 15:
			alts = append(alts, name+" "+m.start()+" "+m.one(append([]string{"X"}, tokens...)...))
		case p < 17:
			alts = append(alts, name+" "+m.start())
		case p < 18:
			alts = append(alts, m.one(append([]string{"D"}, m.ops...)...)+" "+name)
		default:
			alts = append(alts, name+" "+m.start()+" X "+name)
		}
	}
	alts = append(alts, "X")
	if other != "" {
		alts = append(alts, other+m.one("", " D"))
	}
	if m.Intn(2) == 0 {
		alts = append(alts, "D "+name+" D")
	}
	m.Shuffle(len(alts), func(i, j int) { alts[i], alts[j] = alts[j], alts[i] })
	return name + " : " + strings.Join(alts, " | ") + " ;\n"
}

func main() {
	name := flag.String("name", "", "the grammar's name")
	rules := flag.Int("rules", 60, "how many rules")
	seed := flag.Int64("seed", 1, "the random seed")
	grammar := flag.String("grammar", "", "the grammar to write")
	inputs := flag.String("inputs", "", "the inputs to write")
	flag.Parse()
	r := rand.New(rand.NewSource(*seed))
	var g, one, in strings.Builder
	for n := 0; n < *rules; n++ {
		m := &maker{Rand: r, n: n}
		operators := m.operators()
		if r.Intn(3) == 0 {
			g.WriteString(m.expression(fmt.Sprintf("g%d", n), fmt.Sprintf("f%d", n)) + m.expression(fmt.Sprintf("f%d", n), ""))
		} else {
			g.WriteString(m.expression(fmt.Sprintf("g%d", n), ""))
		}
		g.WriteString(operators)
		if n > 0 {
			one.WriteString(" | ")
		}
		fmt.Fprintf(&one, "'%d' g%d", n, n)
		sentences(r, fmt.Sprint(n), &in)
	}
	text := fmt.Sprintf("grammar %s;\n\nprog : one EOF ;\npart : one ;\none : %s ;\n\n%s\nA : 'a' ;\nB : 'b' ;\nC : 'c' ;\nD : 'd' ;\nX : 'x' ;\nWS : [ \\n]+ -> skip ;\n", *name, one.String(), g.String())
	for file, data := range map[string]string{*grammar: text, *inputs: in.String()} {
		if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
			log.Fatal(err)
		}
	}
}

// sentences writes the inputs for the rule chosen by first.
func sentences(r *rand.Rand, first string, out *strings.Builder) {
	letters := []string{"x", "a", "b", "c", "d"}
	write := func(s string) { fmt.Fprintf(out, "%d\n%s\n", len(s), s) }
	write(first)
	for _, a := range letters {
		write(first + " " + a)
		for _, b := range letters {
			write(first + " " + a + " " + b)
		}
	}
	for i := 0; i < 40; i++ {
		s := first + " x"
		for k := 2 + r.Intn(7); k > 0; k-- {
			if r.Intn(2) == 0 {
				s += " x"
			} else {
				s += " " + letters[1+r.Intn(4)]
			}
		}
		write(s)
	}
}
