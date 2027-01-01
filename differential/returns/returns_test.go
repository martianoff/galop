// Package returns checks galop's Go parsers for Returns.g4, in both flavors,
// where a path returns from a call of a left-recursive rule into an outer call
// of it. ANTLR's Go runtime reports an error on some of these inputs, or builds
// another tree than ANTLR's Java runtime: galop's follow the Java runtime there
// (docs/DESIGN.md, "Left-recursive rules"), so its trees are written here. The
// other targets' tests compare with ANTLR's on returns_inputs.txt.
package returns

import (
	"testing"

	"github.com/antlr4-go/antlr/v4"

	ra "github.com/martianoff/galop/differential/returns/antlr"
	rn "github.com/martianoff/galop/differential/returns/native"
)

// parsers are galop's ways to parse prog: its tree, or an error.
var parsers = []struct {
	name  string
	parse func(src string) string
}{
	{"native", func(src string) string {
		root, err := rn.ParseProg(rn.ReturnsLex(src))
		if err != nil {
			return err.Error()
		}
		return root.ToStringTree()
	}},
	{"native, recovering", func(src string) string {
		root, errs := rn.ParseProgWithRecovery(rn.ReturnsLex(src))
		if len(errs) > 0 {
			return errs[0].Error()
		}
		return root.ToStringTree()
	}},
	{"antlr flavor", func(src string) string {
		p := galop(src)
		tree, err := p.ParseProg()
		if err != nil {
			return err.Error()
		}
		return tree.ToStringTree(nil, p)
	}},
	{"antlr flavor, rule method", func(src string) string {
		p := galop(src)
		p.RemoveErrorListeners()
		tree := p.Prog()
		return tree.ToStringTree(nil, p)
	}},
}

func galop(src string) *ra.ReturnsGalopParser {
	return ra.NewReturnsGalopParser(antlr.NewCommonTokenStream(ra.NewReturnsGalopLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
}

// TestTreesAreANTLRJavas pins the trees ANTLR 4.13.1's Java parser builds.
func TestTreesAreANTLRJavas(t *testing.T) {
	for _, c := range []struct{ src, tree string }{
		{"1dcdc", "(prog 1 (e (e e d c e) d c e) <EOF>)"},
		{"1bdcdc", "(prog 1 (e (e (e b) d c e) d c e) <EOF>)"},
		{"1dcbdc", "(prog 1 (e (e e d c (e b)) d c e) <EOF>)"},
		{"1dcdcd", "(prog 1 (e (e e d c e) d c (e e d)) <EOF>)"},
		{"1dcddc", "(prog 1 (e (e e d c (e e d)) d c e) <EOF>)"},
		{"2dabd", "(prog 2 (f (f (f d f a) b f) d) <EOF>)"},
		{"2bbbda", "(prog 2 (f (f (f b) b f) b (f d f a)) <EOF>)"},
		{"2bdabd", "(prog 2 (f (f (f f b (f d f a)) b f) d) <EOF>)"},
		{"2dabdb", "(prog 2 (f (f (f (f d f a) b f) d) b f) <EOF>)"},
		{"2dabdd", "(prog 2 (f (f (f (f d f a) b f) d) d) <EOF>)"},
	} {
		for _, p := range parsers {
			if got := p.parse(c.src); got != c.tree {
				t.Errorf("%s, %s:\n galop %s\n want  %s", c.src, p.name, got, c.tree)
			}
		}
	}
}
