package perf

import (
	"strings"
	"testing"
)

func TestJudge(t *testing.T) {
	b := Baseline{
		Report: Report{
			Counters: map[string]int64{
				"native/corpus/predictions":     100,
				"native/corpus/replays-max":     36,
				"native/corpus/allocs-per-pass": 1000,
			},
			Ratios: map[string]float64{
				"corpus/w1/warm/galop-vs-antlr":  0.10,
				"corpus/w32/warm/galop-vs-lexer": 5,
				"milvus/w32/warm/galop-vs-antlr": 0.02,
			},
		},
		Rules: []Rule{
			{Pattern: "*/*/allocs-per-pass", Tolerance: 0.01},
			{Pattern: "*/w32/*/galop-vs-lexer", ReportOnly: true},
			{Pattern: "milvus/w32/warm/galop-vs-antlr", Max: 0.1},
			{Pattern: "*/*/*/*", Tolerance: 0.3},
		},
	}
	cases := []struct {
		name    string
		r       Report
		verdict string
	}{
		{"the same count is ok", Report{Counters: map[string]int64{"native/corpus/predictions": 100}}, "ok"},
		{"one more prediction fails", Report{Counters: map[string]int64{"native/corpus/predictions": 101}}, "worse"},
		{"one more replay of the worst file fails", Report{Counters: map[string]int64{"native/corpus/replays-max": 37}}, "worse"},
		{"fewer is better", Report{Counters: map[string]int64{"native/corpus/predictions": 0}}, "better"},
		{"allocations within their tolerance", Report{Counters: map[string]int64{"native/corpus/allocs-per-pass": 1005}}, "ok"},
		{"allocations past their tolerance", Report{Counters: map[string]int64{"native/corpus/allocs-per-pass": 1011}}, "worse"},
		{"a ratio within the tolerance", Report{Ratios: map[string]float64{"corpus/w1/warm/galop-vs-antlr": 0.129}}, "ok"},
		{"a ratio past the tolerance", Report{Ratios: map[string]float64{"corpus/w1/warm/galop-vs-antlr": 0.131}}, "worse"},
		{"a report-only ratio never fails", Report{Ratios: map[string]float64{"corpus/w32/warm/galop-vs-lexer": 50}}, "reported"},
		{"a ratio under its bar is ok, though worse than the baseline", Report{Ratios: map[string]float64{"milvus/w32/warm/galop-vs-antlr": 0.09}}, "ok"},
		{"a ratio over its bar fails", Report{Ratios: map[string]float64{"milvus/w32/warm/galop-vs-antlr": 0.11}}, "worse"},
		{"a number the baseline lacks is new", Report{Counters: map[string]int64{"native/generated/predictions": 5}}, "new"},
	}
	t.Run("a number the run lacks is missing", func(t *testing.T) {
		fs := Judge(Report{}, Baseline{Report: Report{Counters: map[string]int64{"native/corpus/predictions": 1}}})
		if len(fs) != 1 || fs[0].Verdict != "missing" || !Failed(fs) {
			t.Fatalf("findings %+v, want one failing missing finding", fs)
		}
	})
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// The baseline's other numbers come back missing; judge only the
			// one this case measures.
			var fs []Finding
			for _, f := range Judge(c.r, b) {
				if f.Verdict != "missing" {
					fs = append(fs, f)
				}
			}
			if len(fs) != 1 || fs[0].Verdict != c.verdict {
				t.Fatalf("findings %+v, want one with verdict %q", fs, c.verdict)
			}
			if Failed(fs) != (c.verdict == "worse") {
				t.Errorf("Failed = %v", Failed(fs))
			}
		})
	}
}

func TestMarkdownNamesTheCPU(t *testing.T) {
	md := Markdown(nil, Report{CPU: "AMD EPYC 7763 64-Core Processor"})
	if !strings.HasPrefix(md, "CPU: AMD EPYC 7763 64-Core Processor\n\n| Measure") {
		t.Errorf("Markdown = %q", md)
	}
	if md := Markdown(nil, Report{}); !strings.HasPrefix(md, "| Measure") {
		t.Errorf("without a CPU, Markdown = %q", md)
	}
}
