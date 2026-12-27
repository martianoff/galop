// Command perfgate is the Rust performance gate: it times galop's Rust lexers
// and parsers against ANTLR 4.13.1's Go lexers and parsers for the same
// grammars, and has perfjudge judge the numbers against
// differential/perf/rust_baseline.json, with the rules of the other gates
// (see docs/FUZZ_AND_PERF.md).
//
// Usage: perfgate -judge=<perfjudge> -baseline=<file> [-json=<file>]
// [-update=<path>] [-enforce] [-rounds=N] -workload=<w>..., each workload
// four comma-separated fields: its name, the ANTLR lexer (a key of lexers)
// or, for a parsing workload, "parse:" and the ANTLR parser (a key of
// parsers), or "recover:" and the parser for one that parses inputs with
// syntax errors, galop's bench program (bench.rs, by runfiles location) and
// the inputs:
// "json:<rloc>" (a JSON array of strings), "join:<bytes>:<n>:<rloc>" (n
// inputs of about that many bytes joined from them with OR),
// "nth:<n>:<rloc>" (every nth file of a corpus manifest) or
// "mutants:<n>:<inputs>" (n inputs with syntax errors made from those
// inputs; see mutants).
//
// ANTLR's lexer runs at its fastest: its NextToken loop with no error
// listener, its DFA cache shared by every lexer of the process as ANTLR
// shares it. galop's runs lex. A parsing workload lexes and parses: ANTLR's
// parser at its fastest, in two stages (SLL prediction, then LL over the
// same tokens where SLL reports a syntax error), with its DFAs shared as
// ANTLR shares them, against galop's parse_<rule>. It keeps the inputs
// ANTLR's parser parses without an error. A recovering workload parses
// inputs with syntax errors: ANTLR's parser at its fastest there, SLL
// prediction with its default error strategy, which recovers and reports
// every error, against galop's parse_<rule>_with_recovery (bench --recover).
// It keeps the inputs ANTLR's parser finds a syntax error in, as galop's
// does (the differential tests check that they report the same errors).
//
//   - Ratio "<name>/w1/warm/native-vs-antlr": galop's warm time over ANTLR's
//     in the same round, the median over rounds, after a second of passes
//     each; a sample lasts at least 50 ms. A workload whose ratio is worse
//     than the baseline is timed again, and judged on the better of the two.
//   - Ratio "<name>/w1/cold/native-vs-antlr": one pass in a fresh process
//     (ANTLR's ATN deserialization and the Rust lexer's first use included),
//     galop over ANTLR, the medians of seven processes each.
//   - Counter "native/<name>/bytes-per-pass": the bytes galop's lexer (or
//     lexer and parser) allocates in one warm pass, counted by the bench
//     program's allocator.
//     It does not depend on the machine's speed or load.
//
// With -versus it times galop's parsers against another Rust parser instead,
// and judges nothing (see versus.go).
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/antlr4-go/antlr/v4"

	"github.com/martianoff/galop/differential/corpus"
	"github.com/martianoff/galop/differential/perf"
	filterquery "github.com/martianoff/galop/differential/rust/filterquery/antlr"
	filterqueryparser "github.com/martianoff/galop/differential/rust/filterquery_parser/antlr"
	gala "github.com/martianoff/galop/differential/rust/gala/antlr"
	galaparser "github.com/martianoff/galop/differential/rust/gala_parser/antlr"
)

// lexers are ANTLR's lexers the workloads name.
var lexers = map[string]func(antlr.CharStream) antlr.Lexer{
	"filterquery": filterquery.NewLexer,
	"gala":        gala.NewLexer,
}

// parser is ANTLR's lexer and parser of a grammar, and its start rule.
type parser struct {
	newLexer  func(antlr.CharStream) antlr.Lexer
	newParser func(antlr.TokenStream, bool) antlr.Parser
	start     func(antlr.Parser) antlr.ParserRuleContext
}

// parsers are ANTLR's parsers the parsing workloads name.
var parsers = map[string]parser{
	"filterquery": {filterqueryparser.NewLexer, filterqueryparser.NewParser, func(p antlr.Parser) antlr.ParserRuleContext {
		return p.(interface {
			Query() filterqueryparser.IQueryContext
		}).Query()
	}},
	"gala": {galaparser.NewLexer, galaparser.NewParser, func(p antlr.Parser) antlr.ParserRuleContext {
		return p.(interface {
			SourceFile() galaparser.ISourceFileContext
		}).SourceFile()
	}},
}

var (
	judge    = flag.String("judge", "", "perfjudge (runfiles location)")
	baseline = flag.String("baseline", "", "baseline file (runfiles location or path)")
	jsonOut  = flag.String("json", "", "also write the report here")
	update   = flag.String("update", "", "write the report as the baseline to this path (relative to the workspace)")
	enforce  = flag.Bool("enforce", false, "exit 1 when a number regresses or is missing (default: report only)")
	rounds   = flag.Int("rounds", 7, "warm samples per engine")
	cold     = flag.String("cold", "", "internal: time one pass of this ANTLR lexer (or parse:<parser>, recover:<parser>) over -cold_inputs in this fresh process")
	coldIn   = flag.String("cold_inputs", "", "internal: the inputs of -cold")
)

// workloads are the -workload flags, each name,lexer,bench,inputs. A flag
// rather than positional arguments, so that flags bazel run appends after
// the BUILD file's arguments are still parsed.
var workloads [][]string

func init() {
	flag.Func("workload", "a workload: name,lexer,bench,inputs (repeatable)", func(v string) error {
		f := strings.Split(v, ",")
		if len(f) != 4 && len(f) != 7 {
			return fmt.Errorf("a workload has four comma-separated fields (seven with -versus), got %q", v)
		}
		workloads = append(workloads, f)
		return nil
	})
}

const (
	sample   = 50 * time.Millisecond
	coldRuns = 7
)

func main() {
	flag.Parse()
	if *cold != "" {
		texts, err := corpus.FromSamples(*coldIn)
		check(err)
		srcs := make([]string, len(texts))
		for i, f := range texts {
			srcs[i] = f.Src
		}
		do := engine(*cold)
		t0 := time.Now()
		do(srcs)
		fmt.Println(ms(time.Since(t0)))
		return
	}
	if *versus != "" {
		os.Exit(runVersus())
	}
	os.Exit(run())
}

func run() int {
	if flag.NArg() != 0 || len(workloads) == 0 {
		check(fmt.Errorf("want one or more -workload flags and no arguments, got %d workloads and arguments %q", len(workloads), flag.Args()))
	}
	b, err := perf.ReadBaseline(corpus.Locate(*baseline))
	check(err)
	r := perf.Report{Counters: map[string]int64{}, Ratios: map[string]float64{}, Info: map[string]float64{}}
	dir, err := os.MkdirTemp("", "perfgate-rust-")
	check(err)
	defer os.RemoveAll(dir)
	for _, wl := range workloads {
		if len(wl) != 4 {
			check(fmt.Errorf("without -versus a workload has four fields, got %q", strings.Join(wl, ",")))
		}
		name, key, bench, spec := wl[0], wl[1], corpus.Locate(wl[2]), wl[3]
		do := engine(key)
		texts, err := inputs(spec)
		check(err)
		var args []string
		if p, ok := strings.CutPrefix(key, "parse:"); ok {
			texts = valid(parsers[p], texts)
		} else if p, ok := strings.CutPrefix(key, "recover:"); ok {
			texts = invalid(parsers[p], texts)
			args = []string{"--recover"}
		}
		file := filepath.Join(dir, name+".txt")
		check(corpus.WriteSamples(file, texts))
		fmt.Fprintf(os.Stderr, "%s: %d inputs, %d bytes\n", name, len(texts), bytes(texts))
		r.Counters["native/"+name+"/files"] = int64(len(texts))

		w := startBench(bench, append(args, file)...)
		warmName := name + "/w1/warm/native-vs-antlr"
		ratio, antlrMs, nativeMs := warm(do, w, texts)
		if want, ok := b.Ratios[warmName]; ok && ratio > want {
			again, a2, n2 := warm(do, w, texts)
			if again < ratio {
				ratio, antlrMs, nativeMs = again, a2, n2
			}
		}
		r.Ratios[warmName] = ratio
		r.Info[name+"/w1/warm/antlr-ms"] = antlrMs
		r.Info[name+"/w1/warm/native-ms"] = nativeMs
		allocs := make([]float64, 7)
		for k := range allocs {
			allocs[k] = w.number("alloc")
		}
		r.Counters["native/"+name+"/bytes-per-pass"] = int64(median(allocs))
		w.close()

		var antlrCold, nativeCold []float64
		for k := 0; k < coldRuns; k++ {
			antlrCold = append(antlrCold, runCold(os.Args[0], "-cold="+key, "-cold_inputs="+file))
			nativeCold = append(nativeCold, runCold(bench, append([]string{"--cold"}, append(args, file)...)...))
		}
		r.Ratios[name+"/w1/cold/native-vs-antlr"] = median(nativeCold) / median(antlrCold)
		r.Info[name+"/w1/cold/antlr-ms"] = median(antlrCold)
		r.Info[name+"/w1/cold/native-ms"] = median(nativeCold)
	}

	report := filepath.Join(dir, "report.json")
	data, err := json.MarshalIndent(r, "", "  ")
	check(err)
	check(os.WriteFile(report, data, 0o644))
	if *jsonOut != "" {
		check(os.WriteFile(*jsonOut, data, 0o644))
	}
	cmd := exec.Command(corpus.Locate(*judge),
		"-report="+report, "-baseline="+corpus.Locate(*baseline), "-title=galop Rust performance gate",
		"-note=galop's native Rust lexers and parsers against ANTLR 4.13.1's Go lexers and parsers",
		"-update="+*update, "-enforce="+strconv.FormatBool(*enforce))
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			return exit.ExitCode()
		}
		check(err)
	}
	return 0
}

// warm times both engines warm, a sample of each per round, and gives the
// median ratio, galop's time over ANTLR's, and each one's median
// milliseconds per pass.
func warm(do func([]string), w *benchProcess, texts []string) (ratio, antlrMs, nativeMs float64) {
	until := time.Now().Add(time.Second)
	for passes := 0; time.Now().Before(until) || passes < 3; passes++ {
		do(texts)
	}
	t0 := time.Now()
	do(texts)
	reps := max(1, int(math.Ceil(float64(sample)/float64(max(time.Since(t0), time.Nanosecond)))))
	w.command("warm")
	var ratios, as, ns []float64
	for k := 0; k < *rounds; k++ {
		t0 := time.Now()
		for j := 0; j < reps; j++ {
			do(texts)
		}
		a := ms(time.Since(t0)) / float64(reps)
		n := w.number("sample")
		ratios, as, ns = append(ratios, n/a), append(as, a), append(ns, n)
	}
	return median(ratios), median(as), median(ns)
}

var sink int

// engine is the pass of ANTLR's engine key names: a lexer, or "parse:" or
// "recover:" and a parser.
func engine(key string) func([]string) {
	if p, ok := strings.CutPrefix(key, "parse:"); ok {
		pr, ok := parsers[p]
		if !ok {
			check(fmt.Errorf("no ANTLR parser %q", p))
		}
		return func(texts []string) { parsePass(pr, texts) }
	}
	if p, ok := strings.CutPrefix(key, "recover:"); ok {
		pr, ok := parsers[p]
		if !ok {
			check(fmt.Errorf("no ANTLR parser %q", p))
		}
		return func(texts []string) {
			for _, t := range texts {
				sink += recoverParse(pr, t).GetChildCount()
			}
		}
	}
	newLexer, ok := lexers[key]
	if !ok {
		check(fmt.Errorf("no ANTLR lexer %q", key))
	}
	return func(texts []string) { pass(newLexer, texts) }
}

// pass lexes every input with ANTLR's lexer.
func pass(newLexer func(antlr.CharStream) antlr.Lexer, texts []string) {
	for _, t := range texts {
		lexer := newLexer(antlr.NewInputStream(t))
		lexer.RemoveErrorListeners()
		for lexer.NextToken().GetTokenType() != antlr.TokenEOF {
			sink++
		}
	}
}

// parsePass lexes and parses every input with ANTLR's parser at its
// fastest, as differential/milvus drives it: SLL prediction first, and LL
// prediction again over the same tokens (with a parser of its own, as
// antlr.Parser cannot be given them again) only where SLL reports a syntax
// error. (BailErrorStrategy is no use here: in ANTLR's Go runtime it only
// marks the parser as failed, and the generated rules clear the mark.)
func parsePass(pr parser, texts []string) {
	for _, t := range texts {
		tokens := tokenStream(pr, t)
		p := pr.newParser(tokens, false)
		p.RemoveErrorListeners()
		errs := &errorCount{}
		p.AddErrorListener(errs)
		p.GetInterpreter().SetPredictionMode(antlr.PredictionModeSLL)
		tree := pr.start(p)
		if errs.n > 0 {
			tokens.Seek(0)
			p = pr.newParser(tokens, false)
			p.RemoveErrorListeners()
			p.GetInterpreter().SetPredictionMode(antlr.PredictionModeLL)
			tree = pr.start(p)
		}
		sink += tree.GetChildCount()
	}
}

func tokenStream(pr parser, t string) *antlr.CommonTokenStream {
	lexer := pr.newLexer(antlr.NewInputStream(t))
	lexer.RemoveErrorListeners()
	return antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
}

// errorCount counts a parser's syntax errors.
type errorCount struct {
	antlr.DefaultErrorListener
	n int
}

func (e *errorCount) SyntaxError(antlr.Recognizer, any, int, int, string, antlr.RecognitionException) {
	e.n++
}

// valid are the texts ANTLR's parser parses without a syntax error. An input
// on which ANTLR's parser panics (its Go runtime does in MatchWildcard at
// EOF) is not valid.
func valid(pr parser, texts []string) []string {
	var out []string
	for _, t := range texts {
		if parses(pr, t) {
			out = append(out, t)
		}
	}
	return out
}

// parses is whether ANTLR's parser parses t without a syntax error or a
// panic.
func parses(pr parser, t string) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	p := pr.newParser(tokenStream(pr, t), false)
	p.RemoveErrorListeners()
	errs := &errorCount{}
	p.AddErrorListener(errs)
	pr.start(p)
	return errs.n == 0
}

// recoverParse lexes and parses t with ANTLR's parser at its fastest on
// input with syntax errors: SLL prediction with its default error strategy,
// which recovers and reports every error (to no listener).
func recoverParse(pr parser, t string) antlr.ParserRuleContext {
	p := pr.newParser(tokenStream(pr, t), false)
	p.RemoveErrorListeners()
	p.GetInterpreter().SetPredictionMode(antlr.PredictionModeSLL)
	return pr.start(p)
}

// invalid are the texts ANTLR's parser finds a syntax error in, and parses
// with error recovery, in SLL and LL mode, without a panic.
func invalid(pr parser, texts []string) []string {
	var out []string
	for _, t := range texts {
		if rejects(pr, t) {
			out = append(out, t)
		}
	}
	return out
}

// rejects is whether ANTLR's parser finds a syntax error in t, and parses it
// without a panic in either prediction mode.
func rejects(pr parser, t string) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	recoverParse(pr, t)
	p := pr.newParser(tokenStream(pr, t), false)
	p.RemoveErrorListeners()
	errs := &errorCount{}
	p.AddErrorListener(errs)
	pr.start(p)
	return errs.n > 0
}

// benchProcess is a bench program serving the gate.
type benchProcess struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

func startBench(bench string, args ...string) *benchProcess {
	cmd := exec.Command(bench, args...)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	check(err)
	out, err := cmd.StdoutPipe()
	check(err)
	check(cmd.Start())
	return &benchProcess{cmd: cmd, in: in, out: bufio.NewReader(out)}
}

// command sends a command and gives the line it answers.
func (b *benchProcess) command(c string) string {
	_, err := fmt.Fprintln(b.in, c)
	check(err)
	line, err := b.out.ReadString('\n')
	check(err)
	return strings.TrimSpace(line)
}

// number sends a command and gives the number it answers.
func (b *benchProcess) number(c string) float64 {
	v, err := strconv.ParseFloat(b.command(c), 64)
	check(err)
	return v
}

func (b *benchProcess) close() {
	b.in.Close()
	check(b.cmd.Wait())
}

// runCold runs a fresh process that prints the milliseconds of one pass.
func runCold(prog string, args ...string) float64 {
	cmd := exec.Command(prog, args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	check(err)
	v, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	check(err)
	return v
}

// inputs are the texts spec names (see the package comment).
func inputs(spec string) ([]string, error) {
	kind, rest, _ := strings.Cut(spec, ":")
	switch kind {
	case "json":
		return jsonStrings(rest)
	case "join":
		parts := strings.SplitN(rest, ":", 3)
		if len(parts) != 3 {
			return nil, fmt.Errorf("malformed inputs %q", spec)
		}
		size, err1 := strconv.Atoi(parts[0])
		n, err2 := strconv.Atoi(parts[1])
		exprs, err := jsonStrings(parts[2])
		if err1 != nil || err2 != nil || err != nil || len(exprs) == 0 {
			return nil, fmt.Errorf("malformed inputs %q", spec)
		}
		return join(exprs, size, n), nil
	case "nth":
		every, manifest, _ := strings.Cut(rest, ":")
		k, err := strconv.Atoi(every)
		if err != nil {
			return nil, err
		}
		files, err := corpus.FromManifest(manifest)
		if err != nil {
			return nil, err
		}
		var out []string
		for i := 0; i < len(files); i += k {
			out = append(out, files[i].Src)
		}
		return out, nil
	case "mutants":
		count, from, _ := strings.Cut(rest, ":")
		n, err := strconv.Atoi(count)
		if err != nil {
			return nil, fmt.Errorf("malformed inputs %q", spec)
		}
		texts, err := inputs(from)
		if err != nil || len(texts) == 0 {
			return nil, fmt.Errorf("malformed inputs %q", spec)
		}
		return mutants(texts, n), nil
	}
	return nil, fmt.Errorf("unknown inputs %q", spec)
}

// mutants is count inputs made from texts, in turn, each with one to three
// edits at places a fixed seed picks: a punctuation character or a space
// inserted, a character removed, or two swapped. Most have a syntax error.
// They are the TypeScript and Java gates' mutants
// (differential/typescript/engines.mjs, differential/java/PerfGate.java).
func mutants(texts []string, count int) []string {
	seed := uint32(1)
	next := func(n int) int {
		// xorshift32
		seed ^= seed << 13
		seed ^= seed >> 17
		seed ^= seed << 5
		return int(seed % uint32(n))
	}
	alphabet := []rune("(){}[];,.=+:\" \n")
	out := make([]string, 0, count)
	for k := 0; k < count; k++ {
		s := []rune(texts[k%len(texts)])
		for n := 1 + next(3); n > 0; n-- {
			i := next(len(s) + 1)
			switch next(3) {
			case 0:
				s = slices.Insert(s, i, alphabet[next(len(alphabet))])
			case 1:
				if i < len(s) {
					s = slices.Delete(s, i, i+1)
				}
			default:
				if i+1 < len(s) {
					s[i], s[i+1] = s[i+1], s[i]
				}
			}
		}
		out = append(out, string(s))
	}
	return out
}

func jsonStrings(rloc string) ([]string, error) {
	data, err := os.ReadFile(corpus.Locate(rloc))
	if err != nil {
		return nil, err
	}
	var out []string
	return out, json.Unmarshal(data, &out)
}

// join makes n inputs of about size bytes each, the expressions in turn,
// each parenthesized, joined with OR (as the Java gate's Inputs.join).
func join(exprs []string, size, n int) []string {
	var out []string
	k := 0
	for len(out) < n {
		var parts []string
		for total := 0; total < size; {
			e := "(" + exprs[k%len(exprs)] + ")"
			k++
			parts = append(parts, e)
			total += len(e) + 4
		}
		out = append(out, strings.Join(parts, " OR "))
	}
	return out
}

func bytes(texts []string) int {
	n := 0
	for _, t := range texts {
		n += len(t)
	}
	return n
}

func median(xs []float64) float64 {
	s := slices.Clone(xs)
	slices.Sort(s)
	m := len(s) / 2
	if len(s)%2 == 1 {
		return s[m]
	}
	return (s[m-1] + s[m]) / 2
}

func ms(d time.Duration) float64 { return float64(d) / 1e6 }

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "perfgate:", err)
		os.Exit(2)
	}
}
