// The README's Rust snippets, checked: each rust and antlr block of the
// README is one of this package's files, byte for byte, and the lines of
// each starlark block are, in order, lines of one of its Starlark files,
// which Bazel builds (see BUILD.bazel); the programs among them run, and
// their assertions are what the README says they show.
package readme_test

import (
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/martianoff/galop/differential/corpus"
)

var (
	readme   = flag.String("readme", "", "the README (runfiles location)")
	calc     = flag.String("calc", "", "differential/convert/grammars/Calc.g4 (runfiles location)")
	snippets = flag.String("snippets", "", "the files the README's blocks are, comma-separated (runfiles locations)")
	programs = flag.String("programs", "", "the programs to run, comma-separated (runfiles locations)")
)

// block is a fenced code block of the README.
type block struct {
	lang string
	line int
	text string
}

var fence = regexp.MustCompile("^```([a-z]*)\\s*$")

// blocks reads the fenced code blocks of a Markdown file.
func blocks(t *testing.T, file string) []block {
	t.Helper()
	data, err := os.ReadFile(corpus.Locate(file))
	if err != nil {
		t.Fatal(err)
	}
	var out []block
	var open *block
	for i, line := range strings.Split(string(data), "\n") {
		switch m := fence.FindStringSubmatch(line); {
		case open == nil && m != nil:
			open = &block{lang: m[1], line: i + 1}
		case open != nil && m != nil && m[1] == "":
			out = append(out, *open)
			open = nil
		case open != nil:
			open.text += line + "\n"
		}
	}
	if open != nil {
		t.Fatalf("%s: the block at line %d is not closed", file, open.line)
	}
	return out
}

// subsequence is whether the lines of b are, in order, lines of s.
func subsequence(b, s string) bool {
	lines := strings.Split(s, "\n")
	i := 0
	for _, l := range strings.Split(strings.TrimSuffix(b, "\n"), "\n") {
		for i < len(lines) && lines[i] != l {
			i++
		}
		if i == len(lines) {
			return false
		}
		i++
	}
	return true
}

func TestBlocks(t *testing.T) {
	files := map[string]string{}
	for _, f := range strings.Split(*snippets, ",") {
		data, err := os.ReadFile(corpus.Locate(f))
		if err != nil {
			t.Fatal(err)
		}
		files[filepath.Base(f)] = string(data)
	}
	upstream, err := os.ReadFile(corpus.Locate(*calc))
	if err != nil {
		t.Fatal(err)
	}
	if files["Calc.g4"] != string(upstream) {
		t.Error("Calc.g4 is not differential/convert/grammars/Calc.g4")
	}
	used := map[string]bool{"Calc.g4": true}
	for _, b := range blocks(t, *readme) {
		var match func(name, content string) bool
		switch b.lang {
		case "rust", "antlr":
			match = func(_, content string) bool { return content == b.text }
		case "starlark":
			match = func(name, content string) bool {
				return (name == "BUILD.bazel" || strings.HasSuffix(name, ".bzl")) && subsequence(b.text, content)
			}
		default:
			continue
		}
		found := false
		for name, content := range files {
			if match(name, content) {
				used[name], found = true, true
			}
		}
		if !found {
			t.Errorf("README line %d: the %s block is none of differential/readme's files:\n%s", b.line, b.lang, b.text)
		}
	}
	for name := range files {
		if !used[name] {
			t.Errorf("differential/readme/%s is in no block of the README", name)
		}
	}
}

func TestPrograms(t *testing.T) {
	for _, p := range strings.Split(*programs, ",") {
		out, err := exec.Command(corpus.Locate(p)).CombinedOutput()
		if err != nil {
			t.Errorf("%s: %v\n%s", filepath.Base(p), err, out)
			continue
		}
		t.Logf("%s:\n%s", filepath.Base(p), out)
	}
}
