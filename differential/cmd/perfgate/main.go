// Command perfgate measures galop's generated parsers and judges the numbers
// against a checked-in baseline (see docs/FUZZ_AND_PERF.md).
//
// It measures thirteen inputs. Five are for gala.g4: a fixed subset of the GALA
// corpus, sentences galop-sample generated (valid code no corpus has),
// mutated corpus files (mostly invalid code), one large file made of the
// subset's top-level declarations, whose first pass the search settles item
// by item (see largeInput), and the subset's smaller files with a
// declaration left unfinished, parsed with error recovery as the GALA
// compiler parses (see recoveryInput) and as the antlr flavor's recovering
// entry method parses them in place of ANTLR's generated parser. The sixth, milvus, is Milvus's
// filter expressions with Milvus's Plan.g4, whose expression rule is
// left-recursive (see //differential/milvus): its times have a third side,
// Milvus's own driver around ANTLR's parser, and its counters are both
// flavors' allocations. The seventh, chain, is Java-like code for Chain.g4,
// JLS-style expressions whose prediction makes many contexts no cached state
// keeps (see //differential/chain): its counters are the prediction caches'
// states, contexts and restarts, and its times only galop's and the lexer's.
// The eighth, flow, is programs in Flow.g4, whose semantic predicates decide
// calls and names and whose statements ANTLR's default LL parse settles with
// full-context prediction (see //differential/flow): galop's antlr flavor,
// whose SLL walk settles each in one pass, is timed against ANTLR's fastest
// route, SLL prediction and LL only after an SLL error, and must not be
// slower; its counters are the antlr flavor's work and allocations. The
// ninth, attrs, is programs in Attrs.g4, whose rule arguments, return values,
// locals, @init, @after and actions run on every statement (see
// //differential/attrs/workload): the native flavor, its code running on
// contexts shaped like ANTLR's, is timed against ANTLR's generated parser
// used out of the box, on one goroutine (the actions append to a package
// variable); its counters are the actions run and the allocations. The
// tenth and eleventh, gala-actions and plan-actions, are the corpus subset
// and Milvus's expressions parsed with grammars derived from gala.g4 and
// Plan.g4 by adding one plain action, whose actions the native flavor defers
// (see //differential/deferred): it is timed against ANTLR's fastest route,
// SLL prediction and LL only after an SLL error, on one goroutine (the
// actions count into a package variable); its counters are the actions run,
// which the deferred test holds to ANTLR's, and the allocations. The
// twelfth, cypher, is openCypher queries with openCypher's Cypher.g4, whose
// property lookups and projection items need lookahead past a whole
// expression (see //differential/cypher): galop's antlr flavor, a drop-in
// for ANTLR's generated parser, is timed against that parser in its default
// LL mode; its counters are the antlr flavor's work, its replays and its
// allocations.
// The thirteenth, plsql, is PL/SQL-like scripts lexed with grammars-v4's
// PlSqlLexer.g4 (see //differential/plsql), whose 2,000 keywords make
// galop's static DFA stop at its state limit: both of galop's lexers, with
// the default settings, are timed against ANTLR's lexer, and must not be
// slower.
// The fourteenth, postgres, is PostgreSQL's regression test scripts with
// grammars-v4's PostgreSQL grammar, whose parser has a superclass, an action
// and a predicate at the end of every expression (see //differential/postgres):
// galop's antlr flavor, lexer and parser, is timed against ANTLR's fastest
// route, SLL prediction and LL only after an SLL error, and must not be
// slower; it has no counters.
// The fifteenth, codepass, is programs in Pass.g4, a grammar with code most of
// them do not reach (see //differential/codepass): galop's native flavor,
// called for the native tree, whose first pass runs no code, is timed against
// ANTLR's fastest route, SLL prediction and LL only after an SLL error, on
// one goroutine, and must not be slower; its counters are attrs's.
// For each input it records
//
//   - deterministic counters, each in a fresh process so the process-wide
//     prediction caches start empty: runtime (adaptive) predictions,
//     full-context predictions, files that needed more than one pass and
//     their extra passes (median, max), the native search's replays of one
//     item alone (item-replays), the SLL DFA and full-context cache
//     states built, and allocations per warm pass; for both flavors;
//   - wall-clock times of the native flavor, ANTLR (the GALA compiler's
//     SLL-then-LL strategy) and the native lexer alone: warm (median of
//     -passes) and first pass in a fresh process (median of -runs), on 1 and
//     32 goroutines, and from them the ratios galop over ANTLR and galop over
//     the lexer. Absolute times are only reported;
//   - the warm time of converting ANTLR trees to the native tree (see
//     GalaToNative), only reported.
//
// It also times galop generating each grammar -gen_grammars lists (the
// corpus grammars and the guard grammars of differential/perf/grammars), for
// both targets and both flavors: the best of -gen_runs runs of each, summed
// per grammar ("generate/<grammar>/w1/seconds") and over the corpus grammars
// ("generate/corpus/w1/seconds"). And it counts, with -genalloc, the memory
// generating -alloc_grammar's Go parser allocates, a counter like the others
// ("generate/<grammar>/allocated-mb").
//
// The baseline file's rules say how far each number may move and which are
// only reported; a number the baseline has and the run lacks fails. Without
// -enforce the gate only reports. -update writes the run's numbers as the new
// baseline, keeping its rules (and its ratios when -times=false).
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"maps"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/antlr4-go/antlr/v4"

	"github.com/martianoff/galop/differential/antlrgala"
	"github.com/martianoff/galop/differential/attrs/workload"
	"github.com/martianoff/galop/differential/chain"
	chaininput "github.com/martianoff/galop/differential/chain/input"
	passload "github.com/martianoff/galop/differential/codepass/workload"
	"github.com/martianoff/galop/differential/corpus"
	"github.com/martianoff/galop/differential/cypher"
	"github.com/martianoff/galop/differential/deferred"
	"github.com/martianoff/galop/differential/flow"
	"github.com/martianoff/galop/differential/gala"
	"github.com/martianoff/galop/differential/measure"
	"github.com/martianoff/galop/differential/milvus"
	"github.com/martianoff/galop/differential/mutate"
	"github.com/martianoff/galop/differential/nativegala"
	"github.com/martianoff/galop/differential/perf"
	"github.com/martianoff/galop/differential/plsql"
	plsqlinput "github.com/martianoff/galop/differential/plsql/input"
	plsqlnative "github.com/martianoff/galop/differential/plsql/native"
	"github.com/martianoff/galop/differential/postgres"
)

var (
	manifest    = flag.String("manifest", "", "corpus_manifest of the GALA corpus")
	samples     = flag.String("samples", "", "galop-sample output: the generated input")
	baseline    = flag.String("baseline", "", "baseline file, by runfiles location or path")
	update      = flag.String("update", "", "write this run's numbers as the baseline to this path (relative to the workspace)")
	jsonOut     = flag.String("json", "", "also write this run's numbers to this file (CI keeps it as an artifact)")
	enforce     = flag.Bool("enforce", false, "exit 1 when a number regresses (default: report only)")
	every       = flag.Int("every", 3, "use every Nth corpus file")
	mutantCount = flag.Int("mutants", 100, "how many mutated corpus files to measure")
	runs        = flag.Int("runs", 5, "fresh processes per first-pass time, one per round (the median is kept)")
	passes      = flag.Int("passes", 5, "warm samples per time, one per round (the median is kept)")
	times       = flag.Bool("times", true, "measure wall-clock times (false: counters only)")
	child       = flag.String("child", "", "internal: run one measurement in this fresh process (counters:<flavor>, counters:recovery, counters:recovery-antlr, counters:milvus, counters:milvus-antlr, counters:chain, counters:flow, counters:attrs, counters:gala-actions, counters:plan-actions, counters:codepass, counters:cypher or time:<input>:<phase>:<workers>)")
	inputFile   = flag.String("input_file", "", "internal, with -child: the input to measure, in galop-sample's format")
	milvusExprs = flag.String("milvus", "", "Milvus's filter expressions, a JSON array of strings, by runfiles location or path")
	plsqlLexer  = flag.String("plsql", "", "PlSqlLexer.g4, whose keywords plsql's input uses, by runfiles location or path")
	galop       = flag.String("galop", "", "the galop binary, by runfiles location or path: times generating the -gen_grammars grammars")
	genGrammars = flag.String("gen_grammars", "", "a file listing the grammars to time generating, one runfiles location or path per line")
	genRuns     = flag.Int("gen_runs", 3, "runs per generation time (the best is kept)")
	genalloc    = flag.String("genalloc", "", "the genalloc binary, by runfiles location or path: counts the memory generating -alloc_grammar allocates")
	allocGram   = flag.String("alloc_grammar", "", "the grammar whose generation -genalloc counts, by runfiles location or path")
)

// galaInputs are the inputs parsed with gala.g4's parsers.
var galaInputs = []string{"corpus", "generated", "mutants", "large"}

// inputNames are the measured inputs. recovery is gala.g4's too, parsed
// with error recovery by both flavors (see recoveryCounters and
// recoveryANTLRCounters), and it has no conversion to time.
var inputNames = append(slices.Clone(galaInputs), "recovery", "milvus", "chain", "flow", "attrs", "gala-actions", "plan-actions", "codepass", "cypher", "plsql", "postgres")

// flavors are galop's two output flavors, as the counters name them.
var flavors = []string{"native", "antlrflavor"}

// defaultRules judge a baseline written without rules: counters exactly but
// allocations within 1% (the Go runtime's own background allocations move
// them by a few), and ratios on one goroutine within 40%. Ratios on 32
// goroutines are only reported: on the CI runner's four cores two runs of the
// same code differ by about a third. The input's size and how much of it
// parses are reported, not judged: the parity tests fail on any difference
// from ANTLR in what parses.
var defaultRules = []perf.Rule{
	{Pattern: "*/*/files", ReportOnly: true},
	{Pattern: "*/*/accepted", ReportOnly: true},
	{Pattern: "*/*/allocs-per-pass", Tolerance: 0.01},
	{Pattern: "*/w32/*/*", ReportOnly: true},
	{Pattern: "*/*/*/*", Tolerance: 0.4},
}

func main() {
	flag.Parse()
	os.Exit(run())
}

// run measures and reports, and returns the exit code: 1 when -enforce is set
// and a number regressed.
func run() int {
	if *child != "" {
		files, err := corpus.FromSamples(*inputFile)
		check(err)
		srcs := make([]string, len(files))
		for i, f := range files {
			srcs[i] = f.Src
		}
		runChild(srcs)
		return 0
	}
	inputs, err := loadInputs()
	check(err)
	// Children read their input from a file written once here, rather than
	// each loading the corpus and making the mutants again.
	dir, err := os.MkdirTemp("", "perfgate-")
	check(err)
	defer os.RemoveAll(dir)
	files := map[string]string{}
	for _, in := range inputNames {
		files[in] = filepath.Join(dir, in+".txt")
		check(corpus.WriteSamples(files[in], inputs[in]))
	}
	r := perf.Report{Counters: measureCounters(files), Ratios: map[string]float64{}, Info: map[string]float64{}, CPU: perf.CPUModel()}
	if *times {
		for _, in := range inputNames {
			measureTimes(r, inputs[in], in, files[in])
		}
		for _, in := range galaInputs {
			if in != "large" {
				measureConversion(r, inputs[in], in)
			}
		}
		confirm(r, inputs, files)
		if *galop != "" && *genGrammars != "" {
			data, err := os.ReadFile(corpus.Locate(*genGrammars))
			check(err)
			measureGeneration(r, strings.Fields(string(data)))
		}
	}
	return report(r)
}

// confirm times again each input with a ratio worse than the baseline, and
// keeps for each of that input's ratios the better of the two measurements.
// On a shared runner a whole measurement can run in a slow stretch: a change
// to BUILD files alone once moved a warm ratio by 46%. A regression is worse
// both times; a slow stretch rarely is.
func confirm(r perf.Report, inputs map[string][]string, files map[string]string) {
	again := map[string]bool{}
	for _, f := range perf.Judge(perf.Report{Ratios: r.Ratios}, loadBaseline()) {
		if f.Kind == "ratio" && f.Verdict == "worse" {
			again[strings.SplitN(f.Name, "/", 2)[0]] = true
		}
	}
	for _, in := range inputNames {
		if !again[in] {
			continue
		}
		second := perf.Report{Ratios: map[string]float64{}, Info: map[string]float64{}}
		measureTimes(second, inputs[in], in, files[in])
		for name, v := range second.Ratios {
			r.Ratios[name] = min(r.Ratios[name], v)
		}
		r.Info[in+"/timed-again"] = 1
	}
}

// loadBaseline is the baseline numbers are judged against: -baseline, or
// just the default rules.
func loadBaseline() perf.Baseline {
	if *baseline == "" {
		return perf.Baseline{Rules: defaultRules}
	}
	b, err := perf.ReadBaseline(corpus.Locate(*baseline))
	check(err)
	return b
}

// measureCounters runs the counter children, each in its own fresh process,
// all at once: counts do not depend on timing.
func measureCounters(files map[string]string) map[string]int64 {
	counters := map[string]int64{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	add := func(in, flavor, kind string) {
		wg.Go(func() {
			var c map[string]int64
			check(measure.Child(&c, "-child=counters:"+kind, "-input_file="+files[in]))
			mu.Lock()
			defer mu.Unlock()
			for k, v := range c {
				counters[flavor+"/"+in+"/"+k] = v
			}
		})
	}
	for _, in := range galaInputs {
		for _, flavor := range flavors {
			add(in, flavor, flavor)
		}
	}
	add("recovery", "native", "recovery")
	add("recovery", "antlrflavor", "recovery-antlr")
	add("milvus", "native", "milvus")
	add("milvus", "antlrflavor", "milvus-antlr")
	add("chain", "native", "chain")
	add("flow", "antlrflavor", "flow")
	add("attrs", "native", "attrs")
	add("gala-actions", "native", "gala-actions")
	add("plan-actions", "native", "plan-actions")
	add("codepass", "native", "codepass")
	add("cypher", "antlrflavor", "cypher")
	if *genalloc != "" && *allocGram != "" {
		wg.Go(func() {
			name, mb := generationAlloc(*allocGram)
			mu.Lock()
			defer mu.Unlock()
			counters["generate/"+name+"/allocated-mb"] = mb
		})
	}
	wg.Wait()
	return counters
}

// generationAlloc runs genalloc on grammar, generating its Go parser (native
// flavor) into a temporary directory, and returns the grammar's name and the
// megabytes the generation allocated. It runs the generator on one P: the
// analysis then takes the decisions one at a time, and the count is the same
// from run to run within a few kilobytes and on any machine.
func generationAlloc(grammar string) (string, int64) {
	dir, err := os.MkdirTemp("", "perfgate-alloc-")
	check(err)
	defer os.RemoveAll(dir)
	src, err := os.ReadFile(corpus.Locate(grammar))
	check(err)
	file := filepath.Join(dir, filepath.Base(grammar))
	check(os.WriteFile(file, src, 0o644))
	cmd := exec.Command(corpus.Locate(*genalloc), "-Dflavor=native", "-o", dir, file)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOMAXPROCS=1")
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	check(err)
	var counts struct {
		Bytes int64 `json:"bytes"`
	}
	check(json.Unmarshal(out, &counts))
	return strings.TrimSuffix(filepath.Base(grammar), ".g4"), counts.Bytes >> 20
}

// timedPhases are the phases measureTimes times on an input, in the order of
// each round. Every phase but native and lexer is a reference galop's time is
// compared with: ANTLR as the GALA compiler runs it on gala.g4's inputs, and
// on Milvus's ANTLR's default LL parse and Milvus's driver. The large input
// has none: ANTLR's SLL pass fails on it and its LL pass takes seconds, too
// long to time in every round, so galop's time there is judged against the
// lexer's. So is chain's, which guards galop's caches rather than its pace
// against ANTLR's. recovery also times the antlr flavor's recovering entry
// method (antlrflavor), which is compared with ANTLR's generated method alone
// (antlr-ll), not with the native flavor's reference. corpus also times the
// antlr flavor's parse (antlrflavor), compared with ANTLR's: its first pass
// in a fresh process builds prediction's DFA states where it predicts rather
// than guesses, which a warm pass does not pay for. plsql is lexed only:
// its phases are galop's native lexer, galop's antlr flavor lexer and
// ANTLR's lexer, the reference of both.
func timedPhases(input string) []string {
	switch input {
	case "plsql":
		return []string{"native", "antlrflavor", "antlr"}
	case "milvus":
		return []string{"native", "antlr", "driver", "lexer"}
	case "large", "chain":
		return []string{"native", "lexer"}
	case "recovery":
		return []string{"native", "antlr", "antlrflavor", "antlr-ll", "lexer"}
	case "corpus":
		return []string{"native", "antlr", "antlrflavor", "lexer"}
	}
	return []string{"native", "antlr", "lexer"}
}

// timedWorkers are the goroutine counts measureTimes times an input on. The
// large input is one file, which one goroutine parses whatever the count;
// chain's ten files would leave most of 32 goroutines idle; the actions of
// attrs, gala-actions, plan-actions and codepass write package variables, which one
// goroutine at a time may; plsql is judged on one goroutine only, against
// ANTLR's lexer on one.
func timedWorkers(input string) []int {
	switch input {
	case "large", "chain", "attrs", "gala-actions", "plan-actions", "codepass", "plsql":
		return []int{1}
	}
	return []int{1, 32}
}

// measureTimes times srcs, the input called name (written to file for the
// children), and adds the times and ratios to r. The phases are timed in
// rounds, one sample of each per round, and a ratio to ANTLR is the median
// over the rounds of that round's ratio, so a slow stretch of a shared machine
// slows both sides alike.
func measureTimes(r perf.Report, srcs []string, name, file string) {
	timed, do := timedPhases(name), phasesOf(name)
	for _, workers := range timedWorkers(name) {
		reps := map[string]int{}
		for _, phase := range timed {
			reps[phase] = calibrate(srcs, do[phase], workers)
		}
		warmMS, firstMS := map[string][]float64{}, map[string][]float64{}
		for range *passes {
			for _, phase := range timed {
				warmMS[phase] = append(warmMS[phase], warm(srcs, do[phase], workers, reps[phase]))
			}
		}
		for range *runs {
			for _, phase := range timed {
				firstMS[phase] = append(firstMS[phase], first(name, phase, workers, file))
			}
		}
		for _, phase := range timed {
			w, f := median(warmMS[phase]), median(firstMS[phase])
			key := fmt.Sprintf("%s/w%d/%s/", name, workers, phase)
			r.Info[key+"warm-ms"], r.Info[key+"first-ms"], r.Info[key+"gap-ms"] = w, f, f-w
		}
		for when, ms := range map[string]map[string][]float64{"warm": warmMS, "first": firstMS} {
			key := fmt.Sprintf("%s/w%d/%s/", name, workers, when)
			for _, ref := range timed {
				switch ref {
				case "native", "lexer":
				case "antlrflavor":
					if !slices.Contains(timed, "antlr-ll") {
						// The antlr flavor against ANTLR as the GALA
						// compiler runs it.
						r.Ratios[key+"antlrflavor-vs-antlr"] = medianRatio(ms["antlrflavor"], ms["antlr"])
					}
				case "antlr-ll":
					// The antlr flavor against the ANTLR method it replaces.
					r.Ratios[key+"antlrflavor-vs-antlr-ll"] = medianRatio(ms["antlrflavor"], ms[ref])
				default:
					r.Ratios[key+"galop-vs-"+ref] = medianRatio(ms["native"], ms[ref])
				}
			}
			switch {
			case !slices.Contains(timed, "lexer"):
				// A lexer workload: the antlr flavor against ANTLR too.
				r.Ratios[key+"antlrflavor-vs-antlr"] = medianRatio(ms["antlrflavor"], ms["antlr"])
			case when == "warm":
				// The lexer's warm time is the floor every parse pays; its
				// first pass is too short to time well, so both of galop's
				// times are compared with the warm one: the warm time round
				// by round, as with ANTLR, the first pass with the median.
				r.Ratios[key+"galop-vs-lexer"] = medianRatio(ms["native"], warmMS["lexer"])
			default:
				r.Ratios[key+"galop-vs-lexer"] = median(ms["native"]) / median(warmMS["lexer"])
			}
		}
	}
}

// medianRatio is the median over rounds of a[i] / b[i].
func medianRatio(a, b []float64) float64 {
	ratios := make([]float64, len(a))
	for i := range a {
		ratios[i] = a[i] / b[i]
	}
	return median(ratios)
}

// report judges r, prints it (and adds it to the GitHub job summary),
// writes the baseline with -update, and returns the exit code.
func report(r perf.Report) int {
	b := loadBaseline()
	judged := b
	if !*times {
		// A counters-only run has no ratios: it doesn't judge them, and
		// keeps the baseline's when it writes one.
		judged.Ratios = nil
	}
	findings := perf.Judge(r, judged)
	md := fmt.Sprintf("## galop performance gate (%s)\n\nGOMAXPROCS=%d, %s/%s, %s\n\n%s",
		map[bool]string{true: "enforcing", false: "report only"}[*enforce],
		runtime.GOMAXPROCS(0), runtime.GOOS, runtime.GOARCH, runtime.Version(), perf.Markdown(findings, r))
	fmt.Println(md)
	if summary := os.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
		if f, err := os.OpenFile(summary, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644); err == nil {
			fmt.Fprintln(f, md)
			f.Close()
		}
	}
	if *jsonOut != "" {
		data, err := json.MarshalIndent(r, "", "  ")
		check(err)
		check(os.WriteFile(*jsonOut, append(data, '\n'), 0o644))
	}
	if *update != "" {
		path := *update
		if ws := os.Getenv("BUILD_WORKSPACE_DIRECTORY"); ws != "" && !filepath.IsAbs(path) {
			path = filepath.Join(ws, path)
		}
		rules := b.Rules
		if len(rules) == 0 {
			rules = defaultRules
		}
		written := r
		note := fmt.Sprintf("measured by perfgate on %s/%s, GOMAXPROCS=%d", runtime.GOOS, runtime.GOARCH, runtime.GOMAXPROCS(0))
		if !*times {
			written.Ratios = b.Ratios
			note = fmt.Sprintf("counters %s; ratios kept from the previous baseline (%s)", note, b.Note)
		}
		check(perf.WriteBaseline(path, written, rules, note))
		fmt.Println("wrote", path)
	}
	if perf.Failed(findings) {
		if *enforce {
			fmt.Println("perfgate: a number regressed or is missing")
			return 1
		}
		fmt.Println("perfgate: a number regressed or is missing (report only)")
	}
	return 0
}

// phasesOf are the operations timed on an input.
func phasesOf(input string) map[string]func(string) {
	switch input {
	case "milvus":
		return map[string]func(string){
			"native": func(q string) { milvus.Native(q) },
			"antlr":  func(q string) { milvus.LL(q) },
			"driver": func(q string) { milvus.Driver(q) },
			"lexer":  milvus.Lex,
		}
	case "plsql":
		return map[string]func(string){
			"native":      func(src string) { plsqlnative.PlSqlLex(src) },
			"antlrflavor": func(src string) { lexAll(plsql.NewPlSqlGalopLexer(antlr.NewInputStream(src))) },
			"antlr":       func(src string) { lexAll(plsql.NewPlSqlLexer(antlr.NewInputStream(src))) },
		}
	case "chain":
		return map[string]func(string){
			"native": func(src string) { chain.ParseProg(chain.ChainLex(src)) },
			"lexer":  func(src string) { chain.ChainLex(src) },
		}
	case "cypher":
		// galop's side is its antlr flavor, a drop-in for ANTLR's parser;
		// ANTLR's is that parser used out of the box (default LL mode).
		return map[string]func(string){
			"native": func(q string) { cypher.Galop(q) },
			"antlr":  func(q string) { cypher.LL(q) },
			"lexer":  cypher.Lex,
		}
	case "postgres":
		// galop's side is its antlr flavor, lexer and parser, a drop-in for
		// ANTLR's; ANTLR's is its fastest route, as on flow.
		return map[string]func(string){
			"native": func(src string) { postgres.Galop(src) },
			"antlr":  func(src string) { postgres.SLLFirst(src) },
			"lexer":  postgres.Lex,
		}
	case "flow":
		// galop's side is its antlr flavor, as Flow's predicates are Go
		// code over ANTLR's parser; ANTLR's is its fastest route.
		return map[string]func(string){
			"native": func(src string) { flow.Galop(src) },
			"antlr":  func(src string) { flow.SLLFirst(src) },
			"lexer":  flow.Lex,
		}
	case "attrs":
		// ANTLR's side is its generated parser as it is used out of the
		// box: a grammar with actions has no second pass to take.
		return map[string]func(string){
			"native": func(src string) { workload.Native(src) },
			"antlr":  func(src string) { workload.ANTLR(src) },
			"lexer":  workload.Lex,
		}
	case "codepass":
		// ANTLR's side is its fastest route, as on flow.
		return map[string]func(string){
			"native": func(src string) { passload.Native(src) },
			"antlr":  func(src string) { passload.SLLFirst(src) },
			"lexer":  passload.Lex,
		}
	case "gala-actions":
		// ANTLR's side is its fastest route, as on flow: an SLL pass, and
		// LL only after an SLL error.
		return map[string]func(string){
			"native": func(src string) { deferred.GalaNative(src) },
			"antlr":  func(src string) { deferred.GalaSLLFirst(src) },
			"lexer":  deferred.GalaLex,
		}
	case "plan-actions":
		return map[string]func(string){
			"native": func(q string) { deferred.PlanNative(q) },
			"antlr":  func(q string) { deferred.PlanSLLFirst(q) },
			"lexer":  deferred.PlanLex,
		}
	case "recovery":
		// ANTLR's side is the GALA compiler's strategy, as on the other
		// inputs: its LL pass recovers with the default error strategy. The
		// antlr flavor's recovering entry method is timed against what it
		// replaces: ANTLR's generated method, one LL parse that recovers.
		return map[string]func(string){
			"native":      func(src string) { nativegala.ParseWithRecovery(src) },
			"antlr":       func(src string) { gala.Lenient(gala.Tokens(src)) },
			"antlrflavor": func(src string) { antlrgala.RecoverGalop(gala.GalopTokens(src)) },
			"antlr-ll":    func(src string) { gala.RecoverLL(gala.Tokens(src)) },
			"lexer":       func(src string) { nativegala.Tokens(src) },
		}
	}
	return map[string]func(string){
		"native":      func(src string) { nativegala.Parse(src) },
		"antlr":       func(src string) { gala.Lenient(gala.Tokens(src)) },
		"antlrflavor": func(src string) { antlrgala.ParseGalopTokens(gala.GalopTokens(src)) },
		"lexer":       func(src string) { nativegala.Tokens(src) },
	}
}

// lexAll runs an ANTLR lexer, or galop's antlr flavor lexer, to EOF, as a
// token stream reads it, with no error listener.
func lexAll(l antlr.Lexer) {
	l.RemoveErrorListeners()
	for l.NextToken().GetTokenType() != antlr.TokenEOF {
	}
}

// runChild runs one measurement in this fresh process and prints it as JSON.
func runChild(srcs []string) {
	kind, rest, _ := strings.Cut(*child, ":")
	switch kind {
	case "counters":
		switch rest {
		case "milvus":
			check(json.NewEncoder(os.Stdout).Encode(milvusCounters(srcs, milvus.Native)))
			return
		case "milvus-antlr":
			check(json.NewEncoder(os.Stdout).Encode(milvusCounters(srcs, milvus.Galop)))
			return
		case "chain":
			check(json.NewEncoder(os.Stdout).Encode(chainCounters(srcs)))
			return
		case "cypher":
			check(json.NewEncoder(os.Stdout).Encode(cypherCounters(srcs)))
			return
		case "flow":
			check(json.NewEncoder(os.Stdout).Encode(flowCounters(srcs)))
			return
		case "attrs":
			check(json.NewEncoder(os.Stdout).Encode(actionCounters(srcs, workload.Native)))
			return
		case "codepass":
			check(json.NewEncoder(os.Stdout).Encode(actionCounters(srcs, passload.Native)))
			return
		case "gala-actions":
			check(json.NewEncoder(os.Stdout).Encode(deferredCounters(srcs, deferred.GalaNative)))
			return
		case "plan-actions":
			check(json.NewEncoder(os.Stdout).Encode(deferredCounters(srcs, deferred.PlanNative)))
			return
		case "recovery":
			check(json.NewEncoder(os.Stdout).Encode(recoveryCounters(srcs)))
			return
		case "recovery-antlr":
			check(json.NewEncoder(os.Stdout).Encode(recoveryANTLRCounters(srcs)))
			return
		}
		check(json.NewEncoder(os.Stdout).Encode(counters(rest, srcs)))
	case "time":
		parts := strings.Split(rest, ":")
		input, phase := parts[0], parts[1]
		var workers int
		fmt.Sscan(parts[2], &workers)
		do := phasesOf(input)[phase]
		elapsed := measure.Once(func() { measure.Pass(srcs, do, workers) }).Elapsed
		check(json.NewEncoder(os.Stdout).Encode(ms(elapsed)))
	}
}

// counters parses srcs once with a flavor, in a fresh process, and counts its
// work; then warm passes count the allocations (see warmAllocs).
func counters(flavor string, srcs []string) map[string]int64 {
	parse := func(src string) (nativegala.Stats, bool) {
		_, s, err := nativegala.ParseWithStats(src)
		return s, err == nil
	}
	cacheStates, sllCache := nativegala.CacheStates, nativegala.SLLCache
	if flavor == "antlrflavor" {
		parse = func(src string) (nativegala.Stats, bool) {
			_, s, err := antlrgala.ParseGalopWithStats(gala.GalopTokens(src))
			return nativegala.Stats(s), err == nil
		}
		cacheStates, sllCache = antlrgala.CacheStates, antlrgala.SLLCache
	}
	c := map[string]int64{"files": int64(len(srcs)), "replays-median": 0, "replays-max": 0}
	var replays []int
	for _, src := range srcs {
		s, ok := parse(src)
		if ok {
			c["accepted"]++
		}
		c["predictions"] += int64(s.Predictions)
		c["full-context"] += int64(s.FullContext)
		c["item-replays"] += int64(s.ItemReplays)
		if s.Passes > 1 {
			replays = append(replays, s.Passes-1)
		}
	}
	c["replayed-files"] = int64(len(replays))
	if len(replays) > 0 {
		slices.Sort(replays)
		c["replays-median"] = int64(replays[len(replays)/2])
		c["replays-max"] = int64(replays[len(replays)-1])
	}
	sll, full := cacheStates()
	c["sll-states"], c["full-context-states"] = int64(sll), int64(full)
	peak, resets := sllCache()
	c["sll-peak-states"], c["sll-resets"] = int64(peak), int64(resets)
	c["allocs-per-pass"] = warmAllocs(func() {
		for _, src := range srcs {
			parse(src)
		}
	})
	return c
}

// recoveryCounters parses srcs once with error recovery, in a fresh
// process, and counts the work of each file's first pass and recovering
// parse, and the states the prediction caches built. Then warm passes of
// ParseSourceFileWithRecovery, as the GALA compiler calls it, count the
// allocations (see warmAllocs): a recovering parse reuses a pooled parser's
// scratch, which is several times the tree it returns, so a parse that
// rebuilt it would allocate several times as often.
func recoveryCounters(srcs []string) map[string]int64 {
	// Every file has an error, so accepted is 0; it is reported as on the
	// other inputs.
	c := map[string]int64{"files": int64(len(srcs)), "accepted": 0}
	for _, src := range srcs {
		s, errs := nativegala.RecoverWithStats(src)
		if errs == 0 {
			c["accepted"]++
		}
		c["predictions"] += int64(s.Predictions)
		c["full-context"] += int64(s.FullContext)
	}
	sll, full := nativegala.CacheStates()
	c["sll-states"], c["full-context-states"] = int64(sll), int64(full)
	c["allocs-per-pass"] = warmAllocs(func() {
		for _, src := range srcs {
			nativegala.ParseWithRecovery(src)
		}
	})
	return c
}

// recoveryANTLRCounters parses srcs once with the antlr flavor's recovering
// entry method (see antlrgala.RecoverGalop), in a fresh process, and counts
// the files it found no error in; then warm passes count the allocations
// (see warmAllocs). The antlr flavor's parsers are single-use, so this counts
// what a drop-in for ANTLR's parser allocates on input with a syntax error:
// the failed first pass, the recovering parse and its replay's scratch.
func recoveryANTLRCounters(srcs []string) map[string]int64 {
	c := map[string]int64{"files": int64(len(srcs)), "accepted": 0}
	for _, src := range srcs {
		if antlrgala.RecoverGalop(gala.GalopTokens(src)) == 0 {
			c["accepted"]++
		}
	}
	c["allocs-per-pass"] = warmAllocs(func() {
		for _, src := range srcs {
			antlrgala.RecoverGalop(gala.GalopTokens(src))
		}
	})
	return c
}

// allocPasses is how many warm passes warmAllocs counts.
const allocPasses = 3

// warmAllocs counts the allocations of a warm pass: the fewest of
// allocPasses passes. The count is process-wide, so the Go runtime's own
// allocations during a pass add a few at random; they only ever add, while
// a parser that allocates more does so in every pass.
//
// The passes run on one P. The generated parsers reuse themselves through a
// sync.Pool, whose last object only the P that put it there can get back: on
// more than one P, a goroutine that moves between Ps mid-pass makes a new
// parser, about 200 allocations more, at random. The counters run in a
// process of their own, so this changes nothing else.
func warmAllocs(pass func()) int64 {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	fewest := uint64(math.MaxUint64)
	for range allocPasses {
		fewest = min(fewest, measure.Once(pass).Allocs)
	}
	return int64(fewest)
}

// milvusCounters parses Milvus's expressions once with parse (a galop
// flavor), in a fresh process, then counts the allocations of a warm pass
// (see warmAllocs). The expressions are short, so the antlr flavor's count
// is mostly what setting up a parse allocates.
func milvusCounters(qs []string, parse func(string) bool) map[string]int64 {
	c := map[string]int64{"files": int64(len(qs))}
	for _, q := range qs {
		if parse(q) {
			c["accepted"]++
		}
	}
	c["allocs-per-pass"] = warmAllocs(func() {
		for _, q := range qs {
			parse(q)
		}
	})
	return c
}

// chainCounters parses srcs once with Chain.g4's parser, in a fresh process,
// and counts its work and what the prediction caches hold after it: states,
// contexts and restarts. Their contexts are the ones their states hold; a
// cache that kept every context it made while building them would hold
// several times as many, and start over (galop#132). Then warm passes count
// the allocations (see warmAllocs).
func chainCounters(srcs []string) map[string]int64 {
	c := map[string]int64{"files": int64(len(srcs))}
	for _, src := range srcs {
		s, err := chain.Parse(src)
		if err == nil {
			c["accepted"]++
		}
		c["predictions"] += int64(s.Predictions)
		c["full-context"] += int64(s.FullContext)
	}
	caches := chain.CachesNow()
	c["sll-states"], c["sll-contexts"], c["sll-resets"] = int64(caches.SLLStates), int64(caches.SLLContexts), int64(caches.SLLResets)
	c["full-context-states"], c["full-context-contexts"], c["full-context-resets"] = int64(caches.FullStates), int64(caches.FullContexts), int64(caches.FullResets)
	c["allocs-per-pass"] = warmAllocs(func() {
		for _, src := range srcs {
			chain.ParseProg(chain.ChainLex(src))
		}
	})
	return c
}

// flowCounters parses srcs once with Flow.g4's antlr flavor parser, in a
// fresh process, and counts its work: the files its SLL walk did not settle
// (replayed-files, which a slower parse would show first), its predictions
// and full-context predictions. Then warm passes count the allocations (see
// warmAllocs).
func flowCounters(srcs []string) map[string]int64 {
	c := map[string]int64{"files": int64(len(srcs)), "replayed-files": 0}
	for _, src := range srcs {
		s, ok := flow.ParseWithStats(src)
		if ok {
			c["accepted"]++
		}
		if s.Passes > 1 {
			c["replayed-files"]++
		}
		c["predictions"] += int64(s.Predictions)
		c["full-context"] += int64(s.FullContext)
	}
	c["allocs-per-pass"] = warmAllocs(func() {
		for _, src := range srcs {
			flow.Galop(src)
		}
	})
	return c
}

// actionCounters parses srcs once with parse, the native parser of Attrs.g4 or
// Pass.g4, in a fresh process, and counts the actions its code ran (each
// traces a line, and the workload's test holds the count to ANTLR's). Then
// warm passes count the allocations (see warmAllocs).
func actionCounters(srcs []string, parse func(string) (errors, actions int)) map[string]int64 {
	c := map[string]int64{"files": int64(len(srcs))}
	for _, src := range srcs {
		errs, actions := parse(src)
		if errs == 0 {
			c["accepted"]++
		}
		c["actions"] += int64(actions)
	}
	c["allocs-per-pass"] = warmAllocs(func() {
		for _, src := range srcs {
			parse(src)
		}
	})
	return c
}

// deferredCounters parses srcs once with parse, a native parser of
// //differential/deferred, in a fresh process, and counts the inputs that
// parse and the actions run (the deferred test holds both to ANTLR's). Then
// warm passes count the allocations (see warmAllocs).
func deferredCounters(srcs []string, parse func(string) (bool, int)) map[string]int64 {
	c := map[string]int64{"files": int64(len(srcs))}
	for _, src := range srcs {
		ok, actions := parse(src)
		if ok {
			c["accepted"]++
		}
		c["actions"] += int64(actions)
	}
	c["allocs-per-pass"] = warmAllocs(func() {
		for _, src := range srcs {
			parse(src)
		}
	})
	return c
}

// cypherCounters parses the openCypher queries once with the antlr flavor,
// in a fresh process, and counts its first passes' work: predictions, and
// the queries the first pass did not settle alone (replayed-files) and its
// replays of them. A first pass that guessed among a decision's
// alternatives and replayed the query when the guess failed would build
// ANTLR's contexts once per replay (see docs/DESIGN.md, "Guessing"). Then
// warm passes of a drop-in parse count the allocations (see warmAllocs).
func cypherCounters(qs []string) map[string]int64 {
	c := map[string]int64{"files": int64(len(qs)), "replayed-files": 0, "replays": 0}
	for _, q := range qs {
		s, ok := cypher.GalopWithStats(q)
		if ok {
			c["accepted"]++
		}
		c["predictions"] += int64(s.Predictions)
		c["full-context"] += int64(s.FullContext)
		if s.Passes > 1 {
			c["replayed-files"]++
			c["replays"] += int64(s.Passes - 1)
		}
	}
	c["allocs-per-pass"] = warmAllocs(func() {
		for _, q := range qs {
			cypher.Galop(q)
		}
	})
	return c
}

// minSample is the shortest warm sample: shorter ones are mostly timer and
// scheduling noise.
const minSample = 50 * time.Millisecond

// calibrate warms the caches with two untimed passes, then times a warm one
// and returns how many passes make a sample last at least minSample.
func calibrate(srcs []string, do func(string), workers int) int {
	for range 2 {
		measure.Pass(srcs, do, workers)
	}
	one := max(measure.Once(func() { measure.Pass(srcs, do, workers) }).Elapsed, time.Microsecond)
	return int((minSample + one - 1) / one)
}

// warm is one warm pass in ms: passes run in batches of reps, each batch on
// one set of goroutines (measure.Passes), until they have lasted at least
// minSample, and their time is averaged.
func warm(srcs []string, do func(string), workers, reps int) float64 {
	start := time.Now()
	n := 0
	for n == 0 || time.Since(start) < minSample {
		measure.Passes(srcs, do, workers, reps)
		n += reps
	}
	return ms(time.Since(start)) / float64(n)
}

// first is the first pass of a fresh process over the input in file, in ms.
func first(input, phase string, workers int, file string) float64 {
	var v float64
	check(measure.Child(&v, fmt.Sprintf("-child=time:%s:%s:%d", input, phase, workers), "-input_file="+file))
	return v
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func median(xs []float64) float64 {
	s := slices.Clone(xs)
	slices.Sort(s)
	return s[len(s)/2]
}

// loadInputs reads the inputs, and makes chain's, flow's, attrs's, cypher's and
// plsql's (postgres's are embedded scripts);
// gala-actions is the corpus subset and plan-actions Milvus's expressions. The corpus subset and the mutants are
// fixed by -every, -mutants and the mutator's seed, so every run measures the
// same text.
func loadInputs() (map[string][]string, error) {
	files, err := corpus.Source{Manifest: *manifest}.Load()
	if err != nil {
		return nil, err
	}
	var subset []string
	for i, f := range files {
		if i%*every == 0 {
			subset = append(subset, gala.StripBOM(f.Src))
		}
	}
	gen, err := corpus.FromSamples(*samples)
	if err != nil {
		return nil, err
	}
	generated := make([]string, len(gen))
	for i, f := range gen {
		generated[i] = f.Src
	}
	exprs, err := milvus.Load(corpus.Locate(*milvusExprs))
	if err != nil {
		return nil, err
	}
	grammar, err := os.ReadFile(corpus.Locate(*plsqlLexer))
	if err != nil {
		return nil, err
	}
	inputs := map[string][]string{"corpus": subset, "generated": generated, "mutants": mutants(subset, *mutantCount), "large": {largeInput(subset)}, "recovery": recoveryInput(subset), "milvus": exprs, "chain": chaininput.Input(chaininput.Files, chaininput.Statements), "cypher": cypher.Input(cypher.Queries), "flow": flow.Input(flow.Files, flow.Items), "attrs": workload.Input(workload.Files, workload.Statements), "gala-actions": subset, "plan-actions": exprs, "codepass": passload.Input(passload.Files, passload.Statements), "postgres": postgres.Input(),
		"plsql": plsqlinput.Input(plsqlinput.Keywords(string(grammar)), plsqlinput.Files, plsqlinput.Lines)}
	for in, srcs := range inputs {
		if len(srcs) == 0 {
			return nil, fmt.Errorf("input %s is empty: check -every and -mutants", in)
		}
	}
	return inputs, nil
}

// largeInput is one large GALA file: a package clause, then the top-level
// declarations of srcs in order, those of the corpus subset (about 400 KB).
// Some of them need the first pass's search, as they do in their own files;
// galop's parsers once settled such a file with several passes over all of
// it, the repair and full-context predictions, and now settle it item by item
// (see docs/DESIGN.md, "Searching item by item"). The declarations are cut
// from the native parser's trees, which the parity tests hold to ANTLR's.
func largeInput(srcs []string) string {
	var b strings.Builder
	b.WriteString("package large\n\n")
	for _, src := range srcs {
		n, err := nativegala.Parse(src)
		if err != nil {
			continue
		}
		for _, d := range n.AllTopLevelDeclaration() {
			b.WriteString(d.SourceText())
			b.WriteString("\n\n")
		}
	}
	return b.String()
}

// recoveryInput is the smaller of srcs (under 20 KB, as for the mutants),
// each with a declaration left unfinished before a function in its second
// half, as an editor sends a file being typed in: the GALA compiler's
// broken-file benchmark makes its input so. The parse fails there, and
// error recovery parses the rest of the file. A file with no function in
// its second half is left out.
func recoveryInput(srcs []string) []string {
	var out []string
	for _, src := range srcs {
		half := len(src) / 2
		at := strings.Index(src[half:], "\nfunc ")
		if len(src) >= 20000 || at < 0 {
			continue
		}
		at += half
		out = append(out, src[:at]+"\nfunc broken(a int = a +\n"+src[at:])
	}
	return out
}

// mutants makes n mutants of the smaller sources with the diff tests'
// mutator, from a fixed seed.
func mutants(srcs []string, n int) []string {
	var small []string
	for _, s := range srcs {
		if len(s) < 20000 {
			small = append(small, s)
		}
	}
	if len(small) == 0 {
		return nil
	}
	r := rand.New(rand.NewSource(1))
	out := make([]string, n)
	for i := range out {
		out[i] = mutate.Mutate(r, small[r.Intn(len(small))])
	}
	return out
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "perfgate:", err)
		os.Exit(2)
	}
}

// measureConversion adds the warm time of converting the input's ANTLR trees
// to the native tree, on one goroutine, to r's Info: galop's antlr flavor's
// tree where it accepts the file, ANTLR's error-recovered one where it does
// not. It is reported, not judged.
func measureConversion(r perf.Report, srcs []string, name string) {
	type parsed struct {
		root   antlr.ParserRuleContext
		stream *antlr.CommonTokenStream
		src    string
	}
	trees := make([]parsed, len(srcs))
	for i, src := range srcs {
		src = gala.StripBOM(src)
		stream := gala.GalopTokens(src)
		var root antlr.ParserRuleContext
		root, err := antlrgala.NewgalaGalopParser(stream).ParseSourceFile()
		if err != nil {
			stream = gala.Tokens(src)
			root, _ = gala.Lenient(stream)
		}
		trees[i] = parsed{root, stream, src}
	}
	// One pass over the single input "" converts every tree, so the
	// conversion is sampled as the other phases are.
	all := []string{""}
	convert := func(string) {
		for _, t := range trees {
			antlrgala.GalaToNative(t.root, t.stream, t.src)
		}
	}
	reps := calibrate(all, convert, 1)
	var samples []float64
	for range *passes {
		samples = append(samples, warm(all, convert, 1, reps))
	}
	r.Info[name+"/w1/convert/warm-ms"] = median(samples)
}

// genTargets are the target and flavor options generation is timed with.
var genTargets = [][]string{
	{"-Dflavor=native"},
	{"-Dflavor=antlr"},
	{"-Dlanguage=Python3", "-Dflavor=native"},
	{"-Dlanguage=Python3", "-Dflavor=antlr"},
}

// extraTargets are the options some guard grammars are also timed with: the
// targets that took far longer than genTargets' to generate them.
var extraTargets = map[string][][]string{
	"Arguments.g4":  {{"-Dlanguage=TypeScript", "-Dflavor=native"}, {"-Dlanguage=Java", "-Dflavor=native"}},
	"Statements.g4": {{"-Dlanguage=TypeScript", "-Dflavor=native"}},
}

// guards are the guard grammars (differential/perf/grammars): each reproduces
// a generation time galop once regressed on, and the baseline holds it to a
// fixed bar. The others are the corpus grammars, also judged by their total
// ("generate/corpus/w1/seconds"): most take a fraction of a second, too
// short to judge one by one against a baseline.
var guards = map[string]bool{"Arguments.g4": true, "Keywords.g4": true, "Letters.g4": true, "Nested.g4": true, "PostgreSQLLexer.g4": true, "PostgreSQLParser.g4": true, "Shell.g4": true, "Stacks.g4": true, "Statements.g4": true}

// timedOnce are the guard grammars timed by one run per target, not the best
// of -gen_runs: PostgreSQL's take about a minute each, and their baselines
// are judged within twice the time, so the best of three would only add
// minutes to the gate. Arguments.g4 and Statements.g4 take seconds for each of
// more targets, far from their bars.
var timedOnce = map[string]bool{"Arguments.g4": true, "PostgreSQLLexer.g4": true, "PostgreSQLParser.g4": true, "Statements.g4": true}

// tokenVocab finds the tokenVocab option of a parser grammar.
var tokenVocab = regexp.MustCompile(`tokenVocab\s*=\s*(\w+)`)

// measureGeneration times galop generating each of grammars for every target
// and flavor, and for the grammar's extraTargets, keeping the best of
// -gen_runs runs of each (one run for the timedOnce grammars) and summing
// them per grammar. The grammars are copied into one directory, which is also
// -lib (for the grammars one imports) and the output directory. A parser
// grammar whose tokenVocab names one of them is generated with that lexer
// grammar on the same command line, as galop takes it.
func measureGeneration(r perf.Report, grammars []string) {
	dir, err := os.MkdirTemp("", "perfgate-gen-")
	check(err)
	defer os.RemoveAll(dir)
	srcs := map[string]string{}
	for _, g := range grammars {
		src, err := os.ReadFile(corpus.Locate(g))
		check(err)
		name := filepath.Base(g)
		check(os.WriteFile(filepath.Join(dir, name), src, 0o644))
		srcs[name] = string(src)
	}
	bin := corpus.Locate(*galop)
	corpusTotal := 0.0
	for _, name := range slices.Sorted(maps.Keys(srcs)) {
		files := []string{filepath.Join(dir, name)}
		if m := tokenVocab.FindStringSubmatch(srcs[name]); m != nil {
			if _, ok := srcs[m[1]+".g4"]; ok {
				files = append([]string{filepath.Join(dir, m[1]+".g4")}, files...)
			}
		}
		total := 0.0
		for _, opts := range slices.Concat(genTargets, extraTargets[name]) {
			best := 0.0
			runs := *genRuns
			if timedOnce[name] {
				runs = 1
			}
			for i := 0; i < runs; i++ {
				args := append(slices.Concat(opts, []string{"-lib", dir, "-o", dir}), files...)
				cmd := exec.Command(bin, args...)
				cmd.Dir = dir
				start := time.Now()
				out, err := cmd.CombinedOutput()
				d := time.Since(start).Seconds()
				if err != nil {
					check(fmt.Errorf("galop %s: %v\n%s", strings.Join(args, " "), err, out))
				}
				if i == 0 || d < best {
					best = d
				}
			}
			total += best
		}
		r.Ratios["generate/"+strings.TrimSuffix(name, ".g4")+"/w1/seconds"] = total
		if !guards[name] {
			corpusTotal += total
		}
	}
	r.Ratios["generate/corpus/w1/seconds"] = corpusTotal
}
