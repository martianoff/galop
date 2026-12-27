// dump prints the trees a parser builds, built in as the crate grammar:
// galop's Rust parser, or with the feature "antlr4rust" antlr4rust's (see
// api.rs), for the comparison of the two (agree_test.go, and the perfgate's
// -versus mode).
//
// Usage: dump [--recover] <inputs>, where inputs holds each input as the
// bench program reads them (its length in bytes, a newline, the input and a
// newline). For each input it prints, without --recover, parse_start's tree
// as "T <bytes>", a newline, the tree in ANTLR's LISP form and a newline, or
// "X" and a newline for an input with a syntax error; with --recover,
// parse_start_with_recovery's tree as "R <bytes> <errors>", the tree and a
// newline, then each error as "<line>:<column> <bytes>", a newline, its
// message and a newline.

use std::env;
use std::fmt::Write as _;
use std::fs;
use std::io::{self, Write as _};

fn main() {
    let mut args: Vec<String> = env::args().skip(1).collect();
    let recover = args.first().is_some_and(|a| a == "--recover");
    if recover {
        args.remove(0);
    }
    let [path] = args.as_slice() else {
        panic!("usage: dump [--recover] <inputs>");
    };
    #[cfg(feature = "antlr4rust")]
    grammar::keep_trees();
    let mut out = String::new();
    for text in read(path) {
        if recover {
            let parsed = grammar::parse_start_with_recovery(&text);
            let tree = parsed.to_string_tree();
            let errors = parsed.syntax_errors();
            writeln!(out, "R {} {}\n{tree}", tree.len(), errors.len()).unwrap();
            for e in errors {
                writeln!(
                    out,
                    "{}:{} {}\n{}",
                    e.line,
                    e.column,
                    e.message.len(),
                    e.message
                )
                .unwrap();
            }
        } else {
            match grammar::parse_start(&text) {
                Ok(parsed) => {
                    let tree = parsed.to_string_tree();
                    writeln!(out, "T {}\n{tree}", tree.len()).unwrap();
                }
                Err(_) => out.push_str("X\n"),
            }
        }
    }
    io::stdout().write_all(out.as_bytes()).unwrap();
}

// read reads the inputs file.
fn read(path: &str) -> Vec<String> {
    let data = fs::read(path).expect("read the inputs");
    let mut texts = Vec::new();
    let mut at = 0;
    while at < data.len() {
        let nl = at + data[at..].iter().position(|&b| b == b'\n').unwrap();
        let n: usize = std::str::from_utf8(&data[at..nl]).unwrap().parse().unwrap();
        texts.push(String::from_utf8(data[nl + 1..nl + 1 + n].to_vec()).unwrap());
        at = nl + 1 + n + 1;
    }
    texts
}
