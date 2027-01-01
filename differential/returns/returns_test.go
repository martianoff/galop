// Package returns checks galop's Go parsers for Returns.g4, in both flavors,
// where a path returns from a call of a left-recursive rule into an outer call
// of it. ANTLR's Go runtime reports an error on some of these inputs, or builds
// another tree than ANTLR's Java runtime: galop's follow the Java runtime there
// (docs/DESIGN.md, "Left-recursive rules"), so its trees are in
// returns_trees.txt, for the Rust target too, whose tests have ANTLR's Go parser
// for a reference. The other targets' tests compare with their own ANTLR
// parsers on returns_inputs.txt.
package returns

import (
	"os"
	"strings"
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

// TestTreesAreANTLRJavas checks the trees of returns_trees.txt, an input and
// its tree on a line each, which ANTLR 4.13.1's Java parser built.
func TestTreesAreANTLRJavas(t *testing.T) {
	data, err := os.ReadFile("returns_trees.txt")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n")), "\n")
	for i := 0; i+1 < len(lines); i += 2 {
		for _, p := range parsers {
			if got := p.parse(lines[i]); got != lines[i+1] {
				t.Errorf("%s, %s:\n galop %s\n want  %s", lines[i], p.name, got, lines[i+1])
			}
		}
	}
}
