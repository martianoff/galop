// Package predorder checks the order galop's Go parsers, both flavors, evaluate
// predicates in: it is the same whatever the process parsed before. ANTLR's Go
// runtime has no order to compare with, as it takes the operands of a combined
// predicate from a Go map (JStore.Values), so against ANTLR the test compares the
// trees, the errors and, where its order cannot change them, the predicates
// evaluated.
package predorder

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/antlr4-go/antlr/v4"

	pa "github.com/martianoff/galop/differential/predorder/antlr"
	pn "github.com/martianoff/galop/differential/predorder/native"
)

// result is what the parse of an input gives.
type result struct {
	Tree   string
	Errors []string
	Trace  []string
}

type recorder struct {
	*antlr.DefaultErrorListener
	errs []string
}

func (r *recorder) SyntaxError(_ antlr.Recognizer, _ any, line, col int, msg string, _ antlr.RecognitionException) {
	r.errs = append(r.errs, fmt.Sprintf("line %d:%d %s", line, col, msg))
}

type parser interface {
	antlr.Parser
	Prog() pa.IProgContext
}

func withANTLR(src string, make func(antlr.TokenStream) parser) result {
	pa.Trace = nil
	r := &recorder{}
	p := make(antlr.NewCommonTokenStream(pa.NewPredOrderLexer(antlr.NewInputStream(src)), antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(r)
	tree := p.Prog().ToStringTree(nil, p)
	return result{tree, r.errs, pa.Trace}
}

var parsers = map[string]func(string) result{
	"ANTLR": func(src string) result {
		return withANTLR(src, func(s antlr.TokenStream) parser { return pa.NewPredOrderParser(s) })
	},
	"antlr flavor": func(src string) result {
		return withANTLR(src, func(s antlr.TokenStream) parser { return pa.NewPredOrderGalopParser(s) })
	},
	"native flavor": func(src string) result {
		pn.Trace = nil
		root, errs := pn.ParseProgWithRecovery(pn.PredOrderLex(src))
		var got []string
		for _, e := range errs {
			got = append(got, e.Error())
		}
		return result{root.ToStringTree(), got, pn.Trace}
	},
}

// inputs is every program of one and two rules, and programs with an error.
func inputs() []string {
	var one []string
	for _, r := range strings.Fields("x y v w") {
		for _, t := range strings.Fields("a b") {
			one = append(one, r+" "+t+" c d")
		}
	}
	out := slices.Clone(one)
	for _, s := range one {
		for _, u := range one {
			out = append(out, s+" "+u)
		}
	}
	r := rand.New(rand.NewSource(1))
	words := strings.Fields("a b c d x y v w")
	for range 200 {
		w := strings.Fields(one[r.Intn(len(one))] + " " + one[r.Intn(len(one))])
		i := r.Intn(len(w))
		if r.Intn(2) == 0 {
			w = slices.Delete(w, i, i+1)
		} else {
			w = slices.Insert(w, i, words[r.Intn(len(words))])
		}
		out = append(out, strings.Join(w, " "))
	}
	return out
}

// orders is how many orders the inputs are parsed in, each in a process of its own.
const orders = 8

// TestMain, in a process that parseInProcess started, parses the inputs in the
// order it asks for and prints the results.
func TestMain(m *testing.M) {
	name := os.Getenv("PREDORDER_PARSER")
	if name == "" {
		os.Exit(m.Run())
	}
	var order []int
	if err := json.Unmarshal([]byte(os.Getenv("PREDORDER_ORDER")), &order); err != nil {
		panic(err)
	}
	in := inputs()
	out := make([]result, len(in))
	for _, i := range order {
		out[i] = parsers[name](in[i])
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		panic(err)
	}
}

// parseInProcess is the results of the named parser on the inputs, parsed in the
// seed's order in a new process.
func parseInProcess(t *testing.T, name string, seed int) []result {
	t.Helper()
	order, err := json.Marshal(rand.New(rand.NewSource(int64(seed))).Perm(len(inputs())))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "PREDORDER_PARSER="+name, "PREDORDER_ORDER="+string(order))
	cmd.Stderr = os.Stderr
	text, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var out []result
	if err := json.Unmarshal(text, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func sorted(s []string) []string {
	s = slices.Clone(s)
	slices.Sort(s)
	return s
}

func TestPredicateOrder(t *testing.T) {
	in := inputs()
	want := parseInProcess(t, "ANTLR", 0)
	for _, name := range []string{"antlr flavor", "native flavor"} {
		first := parseInProcess(t, name, 0)
		together := 0
		for i, r := range first {
			if r.Tree != want[i].Tree || !slices.Equal(r.Errors, want[i].Errors) {
				t.Errorf("%s, %q:\n galop %s %q\n ANTLR %s %q", name, in[i], r.Tree, r.Errors, want[i].Tree, want[i].Errors)
			}
			// ANTLR may evaluate q2 before q1 and then skip q1.
			if !strings.ContainsAny(in[i], "vw") && !slices.Equal(sorted(r.Trace), sorted(want[i].Trace)) {
				t.Errorf("%s, %q: galop evaluated %v, ANTLR %v", name, in[i], r.Trace, want[i].Trace)
			}
			if slices.Contains(r.Trace, "q2") && slices.Contains(r.Trace, "q6") {
				together++
			}
		}
		if together < 50 {
			t.Errorf("%s evaluated conjunctions together on %d inputs, want at least 50", name, together)
		}
		for seed := 1; seed < orders; seed++ {
			for i, r := range parseInProcess(t, name, seed) {
				if !slices.Equal(r.Trace, first[i].Trace) {
					t.Errorf("%s, %q, order %d: evaluated %v, and %v in another order", name, in[i], seed, r.Trace, first[i].Trace)
					break
				}
			}
		}
	}
}
