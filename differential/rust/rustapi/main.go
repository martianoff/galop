// Command rustapi writes the parse dump program of one of galop's Rust
// parsers: a Rust program that parses inputs with the parser and prints what
// it gives, for rustparse to compare with ANTLR's Go parser.
//
// Usage: rustapi -start <rule> -o <main.rs> <parser.rs>
//
// Rust has no reflection, so the program is written for the parser: rustapi
// reads the generated module's typed API (its node types, their getters by
// their doc comments, the labeled rules' enums, the listener's and the
// visitor's methods) and writes code that calls each. The program is built
// with the module's crate as `grammar` (see rust_parser_test in defs.bzl).
//
// The program reads its inputs as dump.rs does (each input's length in
// bytes, a newline, the input and a newline) and prints for each input "I",
// then either the parse error, "E <kind> <line> <column> <token index or -1>
// <bytes>" and its message, or the tree:
//
//   - "P <bytes>" and the tree as to_string_tree writes it;
//   - for each node, in preorder (its number): "N <number> <type> <start>
//     <stop or -1> <parent or -1> <child count> <bytes>" and its text, where
//     type is its labeled alternative's name, or its rule's;
//   - "G <number> <getter> <value>" for each getter of the node's type: the
//     getter as <kind><shape>:<name>, kind R (rule), T (token) or L (label),
//     shape "" (one), "*" (all) or "[i]" (the i-th, for i up to the number
//     of children), and the value as #<node>, t<token> or -, space-separated
//     for "*";
//   - "W <event>" for each event of a walk with a listener that records them
//     (every <node>, enter <node> <type>, term t<token>, exit <node> <type>,
//     exitevery <node>);
//   - "V <event>" for each call of a visitor that records them (visit <node>
//     <type>, term t<token>, err <token>), and "R <count>", its result: the
//     tokens it visited, summed by aggregate_result.
//
// Then, for the parse with error recovery, "J <n>", the n syntax errors it
// reports, each as "X <kind> <line> <column> <token index> <bytes>" and its
// message; "M <n>", the n errors of merged_errors, each as "Y <line>
// <column> <bytes>" and its message; and its tree as above, where the walk's events include "err
// <token>" for an error token (visit_error_node).
//
// Tokens are numbered by their index in Tokens::tokens: t<index>, or
// m<type> for a token error recovery made up.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// getter is a getter of a node type.
type getter struct {
	fn    string // the method's name
	kind  string // R, T or L
	shape string // "", "*" or "[i]"
	name  string // the rule, token or label it gets, as the grammar names it
	many  bool   // whether it returns an iterator
}

// api is what rustapi reads of the module.
type api struct {
	types     []string            // node types (ProgNode), in order
	names     map[string]string   // a node type: its rule or labeled alternative, as the grammar names it
	getters   map[string][]getter // by node type
	enums     map[string][]string // a labeled rule's node type: its enum's variants, by alt
	enumName  map[string]string   // a labeled rule's node type: its enum
	variants  map[string]string   // <enum>.<variant>: the variant's node type
	listener  string
	listenFns [][3]string // enter/exit, method, node type
	visitor   string
	visitFns  [][2]string // method, node type
	entry     string
	root      string
}

var (
	reStruct  = regexp.MustCompile(`^pub struct (\w+Node_*)<'t>\(Node<'t>\);$`)
	reImpl    = regexp.MustCompile(`^impl<'t> (\w+Node_*)<'t> \{$`)
	reFn      = regexp.MustCompile(`^(?:pub )?fn (\w+)\((.*?)\)(?: -> (.*?))? *\{`)
	reTrait   = regexp.MustCompile(`^pub trait (\w+)(Listener|Visitor)<'t> \{$`)
	reEnum    = regexp.MustCompile(`^pub enum (\w+)<'t> \{$`)
	reVariant = regexp.MustCompile(`^    (\w+)\((\w+Node_*)<'t>\),$`)
	reNode    = regexp.MustCompile(`^(\w+) is a node of rule (\w+)(?:'s labeled alternative (\w+))?[.,]`)
	reTyped   = regexp.MustCompile(`^(\d+|_) => (\w+)::(\w+)\((?:\w+Node_*\(self\.0\)|self)\),?$`)
	docs      = []struct {
		re          *regexp.Regexp
		kind, shape string
		many        bool
	}{
		{regexp.MustCompile(`^\w+ is the node's (\w+) children\.$`), "R", "*", true},
		{regexp.MustCompile(`^\w+ is the node's i-th (\w+) child, from 0\.$`), "R", "[i]", false},
		{regexp.MustCompile(`^\w+ is the node's (\w+) child\.$`), "R", "", false},
		{regexp.MustCompile(`^\w+ is the node's (\w+) tokens\.$`), "T", "*", true},
		{regexp.MustCompile(`^\w+ is the node's i-th (\w+) token, from 0\.$`), "T", "[i]", false},
		{regexp.MustCompile(`^\w+ is the node's (\w+) token\.$`), "T", "", false},
		{regexp.MustCompile(`^\w+ is the nodes stored under label (\w+)\.$`), "L", "*", true},
		{regexp.MustCompile(`^\w+ is the node stored under label (\w+): its last match\.$`), "L", "", false},
		{regexp.MustCompile(`^\w+ is the tokens stored under label (\w+)\.$`), "L", "*", true},
		{regexp.MustCompile(`^\w+ is the token stored under label (\w+): its last match\.$`), "L", "", false},
	}
)

func main() {
	start := flag.String("start", "", "the rule to parse inputs as")
	out := flag.String("o", "", "the program to write")
	flag.Parse()
	if *start == "" || *out == "" || flag.NArg() != 1 {
		log.Fatal("usage: rustapi -start <rule> -o <main.rs> <parser.rs>")
	}
	src, err := os.ReadFile(flag.Arg(0))
	if err != nil {
		log.Fatal(err)
	}
	a, err := read(string(src), *start)
	if err != nil {
		log.Fatal(err)
	}
	module := strings.TrimSuffix(filepath.Base(flag.Arg(0)), ".rs")
	if err := os.WriteFile(*out, []byte(program(a, module)), 0o644); err != nil {
		log.Fatal(err)
	}
}

// lines are the module's lines with each signature joined onto one.
func lines(src string) []string {
	var out []string
	sc := bufio.NewScanner(strings.NewReader(src))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	var pending []string
	for sc.Scan() {
		line := sc.Text()
		t := strings.TrimSpace(line)
		if pending != nil {
			pending = append(pending, t)
			if strings.HasSuffix(t, "{") || strings.HasSuffix(t, "{}") || strings.HasSuffix(t, ";") {
				j := strings.Join(pending, " ")
				j = strings.ReplaceAll(strings.ReplaceAll(j, "( ", "("), ", )", ")")
				out = append(out, j)
				pending = nil
			}
			continue
		}
		if (strings.HasPrefix(t, "fn ") || strings.HasPrefix(t, "pub fn ")) && !strings.Contains(t, "{") && !strings.HasSuffix(t, ";") {
			pending = []string{t}
			continue
		}
		out = append(out, line)
	}
	return out
}

// read reads the module's API.
func read(src, start string) (*api, error) {
	a := &api{names: map[string]string{}, getters: map[string][]getter{}, enums: map[string][]string{}, enumName: map[string]string{}}
	ls := lines(src)
	impl, trait, enum := "", "", ""
	doc := ""
	variants := map[string]string{} // enum name . variant -> node type
	for _, line := range ls {
		t := strings.TrimSpace(line)
		if m := reStruct.FindStringSubmatch(line); m != nil {
			a.types = append(a.types, m[1])
			continue
		}
		if m := reImpl.FindStringSubmatch(line); m != nil {
			impl = m[1]
			continue
		}
		if m := reTrait.FindStringSubmatch(line); m != nil {
			trait = m[2]
			if trait == "Listener" {
				a.listener = m[1] + m[2]
			} else {
				a.visitor = m[1] + m[2]
			}
			continue
		}
		if m := reEnum.FindStringSubmatch(line); m != nil {
			enum = m[1]
			continue
		}
		if line == "}" {
			impl, trait, enum = "", "", ""
			continue
		}
		if strings.HasPrefix(t, "/// ") {
			doc = strings.TrimPrefix(t, "/// ")
			if m := reNode.FindStringSubmatch(doc); m != nil {
				a.names[m[1]] = m[2]
				if m[3] != "" {
					a.names[m[1]] = m[3]
				}
			}
			if strings.HasPrefix(doc, "parse_") && strings.HasSuffix(doc, " lexes src and parses it as rule "+start+" (see "+strings.Fields(doc)[0]+"_tokens).") {
				a.entry = strings.Fields(doc)[0]
			}
			continue
		}
		if enum != "" {
			if m := reVariant.FindStringSubmatch(line); m != nil {
				variants[enum+"."+m[1]] = m[2]
			}
			continue
		}
		if impl != "" {
			if m := reTyped.FindStringSubmatch(t); m != nil {
				a.enumName[impl] = m[2]
				a.enums[impl] = append(a.enums[impl], m[3])
				continue
			}
			m := reFn.FindStringSubmatch(t)
			if m == nil {
				continue
			}
			for _, d := range docs {
				if dm := d.re.FindStringSubmatch(doc); dm != nil {
					a.getters[impl] = append(a.getters[impl], getter{fn: m[1], kind: d.kind, shape: d.shape, name: dm[1], many: d.many})
					break
				}
			}
			doc = ""
			continue
		}
		if trait != "" {
			m := reFn.FindStringSubmatch(t)
			if m == nil {
				continue
			}
			p := strings.Split(m[2], ": ")
			node := strings.TrimSuffix(p[len(p)-1], "<'t>")
			if !strings.HasSuffix(strings.TrimRight(node, "_"), "Node") || node == "Node" {
				continue
			}
			switch {
			case trait == "Listener" && strings.HasPrefix(m[1], "enter_"):
				a.listenFns = append(a.listenFns, [3]string{"enter", m[1], node})
			case trait == "Listener" && strings.HasPrefix(m[1], "exit_"):
				a.listenFns = append(a.listenFns, [3]string{"exit", m[1], node})
			case trait == "Visitor" && strings.HasPrefix(m[1], "visit_"):
				a.visitFns = append(a.visitFns, [2]string{m[1], node})
			}
		}
	}
	if a.entry == "" {
		return nil, fmt.Errorf("no entry for rule %s", start)
	}
	if a.listener == "" || a.visitor == "" {
		return nil, fmt.Errorf("the module has no listener or no visitor (generate it with -listener -visitor)")
	}
	for typ, vs := range a.enums {
		for _, v := range vs {
			if a.names[variants[a.enumName[typ]+"."+v]] == "" {
				return nil, fmt.Errorf("enum %s has no variant %s of a node type", a.enumName[typ], v)
			}
		}
	}
	a.variants = variants
	return a, nil
}

// program is the Rust dump program.
func program(a *api, module string) string {
	var b strings.Builder
	w := func(format string, args ...any) { fmt.Fprintf(&b, format, args...) }
	w(`// The parse dump program of %s, written by //differential/rust/rustapi.

#![allow(non_snake_case)]

use grammar::%s::*;
use std::collections::HashMap;
use std::fmt::Write as _;
use std::io::Write as _;

struct Ids<'t>(HashMap<Node<'t>, usize>);

impl<'t> Ids<'t> {
    fn node(&self, n: Node<'t>) -> String {
        format!("#{}", self.0[&n])
    }
}

fn main() {
    let path = std::env::args().nth(1).expect("usage: parse_dump <inputs>");
    let data = std::fs::read(path).expect("read the inputs");
    let mut out = String::new();
    let mut at = 0;
    while at < data.len() {
        let nl = at + data[at..].iter().position(|&b| b == b'\n').expect("a length");
        let n: usize = std::str::from_utf8(&data[at..nl]).unwrap().parse().unwrap();
        let src = std::str::from_utf8(&data[nl + 1..nl + 1 + n]).expect("UTF-8 input");
        at = nl + 1 + n + 1;
        out.push_str("I\n");
        match %s(src) {
            Err(e) => {
                assert_eq!(e.to_string(), format!("line {}:{} {}", e.line, e.column, e.message));
                let index = e.token_index.map_or(-1, |i| i as i64);
                writeln!(out, "E {:?} {} {} {} {}", e.kind, e.line, e.column, index, e.message.len()).unwrap();
                writeln!(out, "{}", e.message).unwrap();
            }
            Ok(tree) => dump(&mut out, tree.root().into(), &tree.to_string_tree()),
        }
        let tree = %s_with_recovery(src);
        writeln!(out, "J {}", tree.syntax_errors().len()).unwrap();
        for e in tree.syntax_errors() {
            let index = e.token_index.map_or(-1, |i| i as i64);
            writeln!(out, "X {:?} {} {} {} {}", e.kind, e.line, e.column, index, e.message.len()).unwrap();
            writeln!(out, "{}", e.message).unwrap();
        }
        let merged = tree.merged_errors();
        writeln!(out, "M {}", merged.len()).unwrap();
        for e in merged {
            assert_eq!(e.to_string(), format!("line {}:{} {}", e.line(), e.column(), e.message()));
            writeln!(out, "Y {} {} {}", e.line(), e.column(), e.message().len()).unwrap();
            writeln!(out, "{}", e.message()).unwrap();
        }
        dump(&mut out, tree.root().into(), &tree.to_string_tree());
    }
    std::io::stdout().write_all(out.as_bytes()).unwrap();
}

fn dump(out: &mut String, root: Node<'_>, tree: &str) {
    writeln!(out, "P {}\n{}", tree.len(), tree).unwrap();
    let mut order = Vec::new();
    let mut stack = vec![root];
    while let Some(n) = stack.pop() {
        order.push(n);
        let kids: Vec<Node<'_>> = n.children().filter_map(|c| c.node()).collect();
        stack.extend(kids.into_iter().rev());
    }
    let ids = Ids(order.iter().enumerate().map(|(i, &n)| (n, i)).collect());
    for &n in &order {
        let stop = n.stop().map_or(-1, |t| t.index() as i64);
        let parent = n.parent().map_or("-1".to_string(), |p| ids.0[&p].to_string());
        let text = n.text();
        writeln!(out, "N {} {} {} {} {} {} {}\n{}", ids.0[&n], kind(n), n.start().index(), stop, parent, n.child_count(), text.len(), text).unwrap();
        getters(out, &ids, n);
    }
    let mut rec = Rec { out: String::new(), ids: &ids };
    walk(&mut rec, root);
    out.push_str(&rec.out);
    rec.out.clear();
    let count = rec.visit(root);
    out.push_str(&rec.out);
    writeln!(out, "R {count}").unwrap();
}

struct Rec<'a, 't> {
    out: String,
    ids: &'a Ids<'t>,
}

impl<'t> Rec<'_, 't> {
    fn log(&mut self, event: &str, n: Node<'t>, typ: &str) {
        writeln!(self.out, "{event} {} {typ}", self.ids.node(n)).unwrap();
    }
}

`, module, module, a.entry, a.entry)
	w("// kind is the name of n's labeled alternative, or of its rule.\nfn kind(n: Node<'_>) -> &'static str {\n")
	var labeled []string
	for t := range a.enums {
		labeled = append(labeled, t)
	}
	sort.Strings(labeled)
	for _, t := range labeled {
		w("    if let Some(x) = %s::cast(n) {\n        return match x.typed() {\n", t)
		for _, v := range a.enums[t] {
			w("            %s::%s(_) => %q,\n", a.enumName[t], v, a.names[a.variants[a.enumName[t]+"."+v]])
		}
		w("            _ => \"?\",\n        };\n    }\n")
	}
	w("    n.rule_name()\n}\n\n")
	w("trait Show<'t> {\n    fn show(self, ids: &Ids<'t>) -> String;\n}\n\n")
	w("impl<'t> Show<'t> for Terminal<'t> {\n    fn show(self, _ids: &Ids<'t>) -> String {\n        if self.is_missing() {\n            format!(\"m{}\", self.kind())\n        } else {\n            format!(\"t{}\", self.index())\n        }\n    }\n}\n")
	for _, t := range a.types {
		w("\nimpl<'t> Show<'t> for %s<'t> {\n    fn show(self, ids: &Ids<'t>) -> String {\n        ids.node(self.node())\n    }\n}\n", t)
	}
	w("\nfn getters<'t>(out: &mut String, ids: &Ids<'t>, n: Node<'t>) {\n    let id = ids.0[&n];\n")
	for _, t := range a.types {
		gs := a.getters[t]
		if len(gs) == 0 {
			continue
		}
		w("    if let Some(x) = %s::cast(n) {\n", t)
		for _, g := range gs {
			key := g.kind + g.shape + ":" + g.name
			switch {
			case g.many:
				w("        let all: Vec<String> = x.%s().map(|v| %s).collect();\n", g.fn, value(g, "v"))
				w("        writeln!(out, \"G {} %s {}\", id, all.join(\" \")).unwrap();\n", key)
			case g.shape == "[i]":
				w("        for i in 0..=n.child_count() {\n            let v = x.%s(i).map_or(\"-\".to_string(), |v| %s);\n", g.fn, value(g, "v"))
				w("            writeln!(out, \"G {} %s:{} {}\", id, i, v).unwrap();\n        }\n", strings.TrimSuffix(key, ":"+g.name)+":"+g.name)
			default:
				w("        let v = x.%s().map_or(\"-\".to_string(), |v| %s);\n", g.fn, value(g, "v"))
				w("        writeln!(out, \"G {} %s {}\", id, v).unwrap();\n", key)
			}
		}
		w("    }\n")
	}
	w("}\n\n")
	w("impl<'t> %s<'t> for Rec<'_, 't> {\n", a.listener)
	w("    fn enter_every_rule(&mut self, n: Node<'t>) {\n        self.log(\"W every\", n, \"\");\n    }\n\n")
	w("    fn exit_every_rule(&mut self, n: Node<'t>) {\n        self.log(\"W exitevery\", n, \"\");\n    }\n\n")
	w("    fn visit_terminal(&mut self, t: Terminal<'t>) {\n        writeln!(self.out, \"W term t{}\", t.index()).unwrap();\n    }\n\n")
	w("    fn visit_error_node(&mut self, t: Terminal<'t>) {\n        let s = t.show(self.ids);\n        writeln!(self.out, \"W err {s}\").unwrap();\n    }\n")
	for _, f := range a.listenFns {
		w("\n    fn %s(&mut self, n: %s<'t>) {\n        self.log(\"W %s\", n.node(), %q);\n    }\n", f[1], f[2], f[0], a.names[f[2]])
	}
	w("}\n\n")
	w("impl<'t> %s<'t> for Rec<'_, 't> {\n    type Output = usize;\n\n", a.visitor)
	w("    fn default_result(&mut self) -> usize {\n        0\n    }\n\n")
	w("    fn aggregate_result(&mut self, aggregate: usize, next: usize) -> usize {\n        aggregate + next\n    }\n\n")
	w("    fn visit_terminal(&mut self, t: Terminal<'t>) -> usize {\n        writeln!(self.out, \"V term t{}\", t.index()).unwrap();\n        1\n    }\n\n")
	w("    fn visit_error_node(&mut self, t: Terminal<'t>) -> usize {\n        let s = t.show(self.ids);\n        writeln!(self.out, \"V err {s}\").unwrap();\n        1\n    }\n")
	for _, f := range a.visitFns {
		w("\n    fn %s(&mut self, n: %s<'t>) -> usize {\n        self.log(\"V visit\", n.node(), %q);\n        self.visit_children(n.node())\n    }\n", f[0], f[1], a.names[f[1]])
	}
	w("}\n")
	return b.String()
}

// value is the Rust expression that renders v, a value of getter g.
func value(_ getter, v string) string {
	return v + ".show(ids)"
}
