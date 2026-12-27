package main

// The comparison with another Rust parser (bazel run
// //differential/rust:vs_antlr4rust): with -versus=<its name>, each
// -workload has three more fields, the other parser's bench program (bench.rs
// over it), galop's dump program and the other's (differential/antlr4rust's
// dump.rs), and perfgate times galop's bench program against the other's
// on the gate's inputs: warm (the medians of the rounds' samples, a sample
// of each per round) and in fresh processes (the medians of seven). It counts the bytes each allocates in a
// pass, compares their trees (and, recovering, their errors), and prints a
// Markdown table. It judges nothing.
//
// A parsing workload keeps the inputs ANTLR's Go parser parses (as the gate
// does) and the other parser parses too, so that it is timed where it
// works; the table says how many it dropped.

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/martianoff/galop/differential/corpus"
)

var versus = flag.String("versus", "", "time galop against another Rust parser of this name, the workloads' extra fields (see versus.go)")

// row is a workload's line of the comparison's table.
type row struct {
	name                   string
	inputs, dropped, sz    int
	warmOther, warmGalop   float64
	coldOther, coldGalop   float64
	bytesOther, bytesGalop int64
	agree                  string
}

func runVersus() int {
	var rows []row
	dir, err := os.MkdirTemp("", "perfgate-versus-")
	check(err)
	defer os.RemoveAll(dir)
	for _, wl := range workloads {
		if len(wl) != 7 {
			check(fmt.Errorf("with -versus a workload has seven fields, got %q", strings.Join(wl, ",")))
		}
		name, key, bench, spec := wl[0], wl[1], corpus.Locate(wl[2]), wl[3]
		other, galopDump, otherDump := corpus.Locate(wl[4]), corpus.Locate(wl[5]), corpus.Locate(wl[6])
		texts, err := inputs(spec)
		check(err)
		var args []string
		recovering := false
		if p, ok := strings.CutPrefix(key, "parse:"); ok {
			texts = valid(parsers[p], texts)
		} else if p, ok := strings.CutPrefix(key, "recover:"); ok {
			texts = invalid(parsers[p], texts)
			args = []string{"--recover"}
			recovering = true
		} else {
			check(fmt.Errorf("with -versus a workload parses (parse: or recover:), got %q", key))
		}
		file := filepath.Join(dir, name+".txt")
		check(corpus.WriteSamples(file, texts))
		r := row{name: name}
		if !recovering {
			trees := parsedDump(runDump(otherDump, file))
			var kept []string
			for i, t := range texts {
				if trees[i] != nil {
					kept = append(kept, t)
				}
			}
			r.dropped = len(texts) - len(kept)
			texts = kept
			check(corpus.WriteSamples(file, texts))
		}
		r.inputs, r.sz = len(texts), bytes(texts)
		fmt.Fprintf(os.Stderr, "%s: %d inputs, %d bytes\n", name, r.inputs, r.sz)
		r.agree = agreement(recovering, runDump(galopDump, append(args, file)...), runDump(otherDump, append(args, file)...))

		g, o := startBench(bench, append(args, file)...), startBench(other, append(args, file)...)
		g.command("warm")
		o.command("warm")
		var gs, others []float64
		for k := 0; k < *rounds; k++ {
			gm, om := g.number("sample"), o.number("sample")
			gs, others = append(gs, gm), append(others, om)
		}
		r.warmGalop, r.warmOther = median(gs), median(others)
		r.bytesGalop, r.bytesOther = int64(g.number("alloc")), int64(o.number("alloc"))
		g.close()
		o.close()
		var gc, oc []float64
		for k := 0; k < coldRuns; k++ {
			gc = append(gc, runCold(bench, append([]string{"--cold"}, append(args, file)...)...))
			oc = append(oc, runCold(other, append([]string{"--cold"}, append(args, file)...)...))
		}
		r.coldGalop, r.coldOther = median(gc), median(oc)
		rows = append(rows, r)
	}
	fmt.Printf("## galop against %s\n\n", *versus)
	fmt.Printf("galop's Rust parsers against %s's, release builds, the performance gate's inputs; the cell in parentheses is how many times faster galop's is.\n\n", *versus)
	fmt.Printf("| Workload | Inputs | %[1]s, warm | galop, warm | %[1]s, fresh process | galop, fresh process | %[1]s, bytes per pass | galop, bytes per pass | Same trees |\n", *versus)
	fmt.Println("|---|---:|---:|---:|---:|---:|---:|---:|---|")
	for _, r := range rows {
		inputs := fmt.Sprintf("%d, %d KB", r.inputs, (r.sz+512)/1024)
		if r.dropped > 0 {
			inputs += fmt.Sprintf(" (%d dropped)", r.dropped)
		}
		fmt.Printf("| %s | %s | %.3g ms | %.3g ms (%.3g×) | %.3g ms | %.3g ms (%.3g×) | %s | %s | %s |\n",
			r.name, inputs, r.warmOther, r.warmGalop, r.warmOther/r.warmGalop,
			r.coldOther, r.coldGalop, r.coldOther/r.coldGalop, mb(r.bytesOther), mb(r.bytesGalop), r.agree)
	}
	return 0
}

// agreement says how many inputs galop's and the other parser's dumps agree
// on: their trees, and recovering, their trees and errors too.
func agreement(recovering bool, galop, other []byte) string {
	if !recovering {
		g, o := parsedDump(galop), parsedDump(other)
		sameLength(len(g), len(o))
		return fmt.Sprintf("%d of %d", same(g, o), len(g))
	}
	g, o := recoveredDump(galop), recoveredDump(other)
	sameLength(len(g), len(o))
	trees, all := 0, 0
	for i := range g {
		if *g[i][0] == *o[i][0] {
			trees++
			if strings.Join(deref(g[i][1:]), "\n") == strings.Join(deref(o[i][1:]), "\n") {
				all++
			}
		}
	}
	return fmt.Sprintf("trees %d of %d, errors too %d of %d", trees, len(g), all, len(g))
}

// sameLength stops the run if the two dumps hold different numbers of inputs.
func sameLength(g, o int) {
	if g != o {
		check(fmt.Errorf("galop's dump has %d inputs, the other's %d", g, o))
	}
}

// mb is n bytes in megabytes, to three significant figures.
func mb(n int64) string { return fmt.Sprintf("%.3g MB", float64(n)/1e6) }

// same counts the inputs both dumps parse to the same tree or both reject.
func same(g, o []*string) int {
	n := 0
	for i := range g {
		if (g[i] == nil) == (o[i] == nil) && (g[i] == nil || *g[i] == *o[i]) {
			n++
		}
	}
	return n
}

// deref is the strings ps points to.
func deref(ps []*string) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = *p
	}
	return out
}

// runDump runs a dump program and gives its output.
func runDump(prog string, args ...string) []byte {
	cmd := exec.Command(prog, args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	check(err)
	return out
}

// parsedDump reads a dump program's output without --recover: each input's
// tree, or nil for one with a syntax error.
func parsedDump(out []byte) []*string {
	r := bufio.NewReader(strings.NewReader(string(out)))
	var trees []*string
	for {
		line, err := r.ReadString('\n')
		if line == "" && err != nil {
			return trees
		}
		line = strings.TrimSuffix(line, "\n")
		if line == "X" {
			trees = append(trees, nil)
			continue
		}
		n, err := strconv.Atoi(strings.TrimPrefix(line, "T "))
		check(err)
		trees = append(trees, readRecord(r, n))
	}
}

// recoveredDump reads a dump program's output with --recover: for each
// input its tree, then its errors, each "<line>:<column> <message>".
func recoveredDump(out []byte) [][]*string {
	r := bufio.NewReader(strings.NewReader(string(out)))
	var inputs [][]*string
	for {
		line, err := r.ReadString('\n')
		if line == "" && err != nil {
			return inputs
		}
		f := strings.Fields(line)
		if len(f) != 3 || f[0] != "R" {
			check(fmt.Errorf("malformed dump line %q", line))
		}
		n, err1 := strconv.Atoi(f[1])
		errs, err2 := strconv.Atoi(f[2])
		check(err1)
		check(err2)
		in := []*string{readRecord(r, n)}
		for k := 0; k < errs; k++ {
			head, err := r.ReadString('\n')
			check(err)
			at, size, _ := strings.Cut(strings.TrimSuffix(head, "\n"), " ")
			m, err := strconv.Atoi(size)
			check(err)
			msg := at + " " + *readRecord(r, m)
			in = append(in, &msg)
		}
		inputs = append(inputs, in)
	}
}

// readRecord reads n bytes and the newline after them.
func readRecord(r *bufio.Reader, n int) *string {
	b := make([]byte, n+1)
	_, err := io.ReadFull(r, b)
	check(err)
	s := string(b[:n])
	return &s
}
