// Command rename writes a copy of a grammar whose parser rules named like a
// Rust keyword get a trailing underscore, for antlr4rust's tool: it names a
// rule's method after the rule, and rejects such a grammar (error 134,
// "symbol type conflicts with generated code in target language or
// runtime"). The rule `type` of the GALA grammar is one. The copy means
// what the grammar means; only those rules' names differ.
//
// Usage: rename -o <grammar copy> -renamed <file> <grammar>. It writes the
// renamed rules to -renamed as Rust tuples, a line each ("(\"type_\",
// \"type\"),"), for the parser's crate to print trees with the grammar's
// names (see api.rs).
//
// A rule's name is renamed where it is a name: not inside a quoted literal,
// a character set, a comment or an action.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

// keywords are Rust's keywords, strict and reserved (Rust 2021).
var keywords = map[string]bool{}

func init() {
	for _, k := range strings.Fields(`as break const continue crate else enum extern false fn for
		if impl in let loop match mod move mut pub ref return self Self static struct super trait
		true type unsafe use where while async await dyn abstract become box do final macro
		override priv typeof unsized virtual yield try`) {
		keywords[k] = true
	}
}

func main() {
	out := flag.String("o", "", "the grammar copy to write")
	renamed := flag.String("renamed", "", "the file to list the renamed rules in")
	flag.Parse()
	if *out == "" || *renamed == "" || flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: rename -o <grammar copy> -renamed <file> <grammar>")
		os.Exit(2)
	}
	src, err := os.ReadFile(flag.Arg(0))
	check(err)
	text, names := rename(string(src))
	check(os.WriteFile(*out, []byte(text), 0o644))
	var list strings.Builder
	for _, n := range names {
		fmt.Fprintf(&list, "(%q, %q),\n", n+"_", n)
	}
	check(os.WriteFile(*renamed, []byte(list.String()), 0o644))
}

// span is a piece of a grammar: an identifier, or text that is not one.
type span struct {
	text  string
	ident bool
	// line0 is whether an identifier starts its line.
	line0 bool
}

// rename gives src with its parser rules named like Rust keywords renamed,
// and those rules' names.
func rename(src string) (string, []string) {
	spans := scan(src)
	var names []string
	defined := map[string]bool{}
	for i, s := range spans {
		if s.ident && s.line0 && keywords[s.text] && isLower(s.text[0]) && !defined[s.text] && definesRule(spans[i+1:]) {
			defined[s.text] = true
			names = append(names, s.text)
		}
	}
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.text)
		if s.ident && defined[s.text] {
			b.WriteByte('_')
		}
	}
	return b.String(), names
}

// definesRule is whether the spans after a name at the start of a line make
// it a rule's definition: the next one that is not space is ':' (or what may
// come between a rule's name and its colon).
func definesRule(rest []span) bool {
	for _, s := range rest {
		t := strings.TrimSpace(s.text)
		if t == "" {
			continue
		}
		return strings.HasPrefix(t, ":") || strings.HasPrefix(t, "[") ||
			(s.ident && (t == "returns" || t == "locals" || t == "options"))
	}
	return false
}

// scan splits src into identifiers and the text between them, keeping
// quoted literals, character sets, comments and actions whole in the
// latter.
func scan(src string) []span {
	var spans []span
	other := 0 // the start of the text since the last identifier
	flush := func(end int) {
		if end > other {
			spans = append(spans, span{text: src[other:end]})
		}
	}
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\'':
			i = skipQuoted(src, i, '\'')
		case c == '[':
			i = skipQuoted(src, i, ']')
		case strings.HasPrefix(src[i:], "//"):
			if j := strings.IndexByte(src[i:], '\n'); j >= 0 {
				i += j
			} else {
				i = len(src)
			}
		case strings.HasPrefix(src[i:], "/*"):
			if j := strings.Index(src[i+2:], "*/"); j >= 0 {
				i += 2 + j + 2
			} else {
				i = len(src)
			}
		case c == '{':
			i = skipAction(src, i)
		case isLetter(c):
			j := i
			for j < len(src) && (isLetter(src[j]) || src[j] >= '0' && src[j] <= '9') {
				j++
			}
			flush(i)
			spans = append(spans, span{text: src[i:j], ident: true, line0: i == 0 || src[i-1] == '\n'})
			other, i = j, j
		default:
			i++
		}
	}
	flush(len(src))
	return spans
}

// skipQuoted gives the index past the text from i (an opening quote or
// bracket) to the close character, past backslash escapes.
func skipQuoted(src string, i int, close byte) int {
	for j := i + 1; j < len(src); j++ {
		switch src[j] {
		case '\\':
			j++
		case close:
			return j + 1
		}
	}
	return len(src)
}

// skipAction gives the index past the action that opens at i, its braces
// nested.
func skipAction(src string, i int) int {
	depth := 0
	for j := i; j < len(src); j++ {
		switch src[j] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return j + 1
			}
		}
	}
	return len(src)
}

func isLetter(c byte) bool { return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

func isLower(c byte) bool { return c >= 'a' && c <= 'z' }

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "rename:", err)
		os.Exit(1)
	}
}
