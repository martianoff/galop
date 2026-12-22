// Command perfjudge judges a performance report another gate measured against
// a baseline, with the rules the Go gate (perfgate) uses: it prints the
// findings (and adds them to the GitHub job summary), writes the report as the
// baseline with -update, and exits 1 on a regression with -enforce. The Python
// gate (//differential/python:perfgate) measures and runs it; see
// docs/FUZZ_AND_PERF.md.
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/martianoff/galop/differential/corpus"
	"github.com/martianoff/galop/differential/perf"
)

var (
	reportFile = flag.String("report", "", "the report to judge (perf.Report as JSON)")
	baseline   = flag.String("baseline", "", "baseline file, by runfiles location or path")
	title      = flag.String("title", "galop performance gate", "the heading of the findings")
	note       = flag.String("note", "", "where the numbers come from: printed under the heading and kept in a baseline -update writes")
	update     = flag.String("update", "", "write the report as the baseline to this path (relative to the workspace), keeping the baseline's rules")
	enforce    = flag.Bool("enforce", false, "exit 1 when a number regresses or is missing (default: report only)")
)

func main() {
	flag.Parse()
	os.Exit(run())
}

func run() int {
	data, err := os.ReadFile(*reportFile)
	check(err)
	var r perf.Report
	check(json.Unmarshal(data, &r))
	// The gates run the judge on the machine they measured on.
	if r.CPU == "" {
		r.CPU = perf.CPUModel()
	}
	b, err := perf.ReadBaseline(corpus.Locate(*baseline))
	check(err)
	findings := perf.Judge(r, b)
	md := fmt.Sprintf("## %s (%s)\n\n%s\n\n%s", *title,
		map[bool]string{true: "enforcing", false: "report only"}[*enforce], *note, perf.Markdown(findings, r))
	fmt.Println(md)
	if summary := os.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
		if f, err := os.OpenFile(summary, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644); err == nil {
			fmt.Fprintln(f, md)
			f.Close()
		}
	}
	if *update != "" {
		path := *update
		if ws := os.Getenv("BUILD_WORKSPACE_DIRECTORY"); ws != "" && !filepath.IsAbs(path) {
			path = filepath.Join(ws, path)
		}
		check(perf.WriteBaseline(path, r, b.Rules, *note))
		fmt.Println("wrote", path)
	}
	if perf.Failed(findings) {
		if *enforce {
			fmt.Println("perfjudge: a number regressed or is missing")
			return 1
		}
		fmt.Println("perfjudge: a number regressed or is missing (report only)")
	}
	return 0
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "perfjudge:", err)
		os.Exit(2)
	}
}
