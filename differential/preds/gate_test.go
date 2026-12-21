package preds

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	pa "github.com/martianoff/galop/differential/preds/antlr"
	"github.com/martianoff/galop/differential/preds/native"
)

// gatePrograms are Gate.g4 inputs; gateWords are what the test puts into
// their mutants.
var gatePrograms = []string{
	"a + b; a b; a + b; a b;",
	"kw x; kw x; kw x y; kw x;",
	"n 1; n 2;",
	"e a + b; e a + b * c; e 1 + 2; e a * b + c;",
	"c k; d k e; c k e; d k e; c k e; c k; d k e e;",
	"w a w b; w a w b; w a;",
	"e a + + b; a + ; kw ; n ;",
}

var gateWords = []string{"a", "b", "+", "*", ";", "kw", "n", "1", "e", "c", "d", "w", "k"}

// gateANTLR parses src with ANTLR's parser for Gate.g4: the tree and the
// syntax errors.
func gateANTLR(src string) (string, []string) {
	pa.Gate = strings.Count(src, "a")%2 == 0
	p := pa.NewGateParser(antlr.NewCommonTokenStream(pa.NewGateLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	e := &errors{}
	p.RemoveErrorListeners()
	p.AddErrorListener(e)
	return p.Gate().ToStringTree(nil, p), e.msgs
}

// gateNative parses src with galop's native parser: the tree and the syntax
// errors of ParseGateWithRecovery, and ParseGate's error.
func gateNative(src string) (string, []string, string) {
	native.Gate = strings.Count(src, "a")%2 == 0
	n, errs := native.ParseGateWithRecovery(native.GateLex(src))
	msgs := []string{}
	for _, e := range errs {
		msgs = append(msgs, e.Error())
	}
	first := ""
	if _, err := native.ParseGate(native.GateLex(src)); err != nil {
		first = err.Error()
	}
	return n.Ref().ToStringTree(), msgs, first
}

// TestNativeFlavorPredicates checks the native flavor's predicates against
// ANTLR's: the tree, every syntax error and ParseGate's first, on the
// programs and mutants of them, with the gate open and closed.
func TestNativeFlavorPredicates(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	inputs := append([]string{}, gatePrograms...)
	for range 3000 {
		toks := strings.Fields(gatePrograms[r.Intn(len(gatePrograms))])
		k := r.Intn(len(toks))
		switch r.Intn(3) {
		case 0:
			toks = append(toks[:k], toks[k+1:]...)
		case 1:
			toks = append(toks[:k], append([]string{gateWords[r.Intn(len(gateWords))]}, toks[k:]...)...)
		default:
			toks[k] = gateWords[r.Intn(len(gateWords))]
		}
		inputs = append(inputs, strings.Join(toks, " "))
	}
	differ := 0
	for _, src := range inputs {
		wantTree, wantErrs := gateANTLR(src)
		tree, errs, first := gateNative(src)
		wantFirst := ""
		if len(wantErrs) > 0 {
			wantFirst = wantErrs[0]
		}
		if tree != wantTree || fmt.Sprint(errs) != fmt.Sprint(wantErrs) || first != wantFirst {
			differ++
			if differ <= 5 {
				t.Errorf("%q:\nANTLR %s %q\ngalop %s %q, first %q", src, wantTree, wantErrs, tree, errs, first)
			}
		}
	}
	if differ > 0 {
		t.Errorf("%d of %d inputs differ", differ, len(inputs))
	}
}
