// The dump program of RsAttrs.g4's Rust parser, or with feature "preds" of
// RsPreds.g4's, for rscode/rscode_test.go. For each input (in
// galop-sample's format, in the file its argument names) it writes what
// the parse with recovery gave (prog's count, -1 for RsPreds.g4, the trace
// the actions recorded, the tree, the syntax errors and merged_errors),
// then what parse_prog gave (the trace, the error, empty for none, and the
// count), each text a line with its length and a line with the text.

use std::io::Write as _;

#[cfg(not(feature = "preds"))]
mod grammar_parse {
    use grammar::rsattrs_lexer::lex;
    use grammar::rsattrs_parser::{Parsed, Parser, ProgNode};

    type Prog<'s> = Parsed<'s, ProgNode<'static>>;

    // new is a parser of src.
    pub fn new(src: &str) -> Parser<'_> {
        Parser::new(lex(src))
    }

    // count is prog's count.
    pub fn count(p: &Parser<'_>, parsed: &Prog<'_>) -> i32 {
        parsed.ctx.map_or(-1, |c| p.prog_attrs(c).count)
    }

    pub fn recover<'s>(p: &mut Parser<'s>) -> Prog<'s> {
        p.parse_prog_with_recovery(5)
    }

    pub fn first<'s>(p: &mut Parser<'s>) -> Result<Prog<'s>, String> {
        p.parse_prog(5).map_err(|e| e.to_string())
    }
}

#[cfg(feature = "preds")]
mod grammar_parse {
    use grammar::rspreds_lexer::lex;
    use grammar::rspreds_parser::{Parsed, Parser, ProgNode};

    type Prog<'s> = Parsed<'s, ProgNode<'static>>;

    // new is a parser of src.
    pub fn new(src: &str) -> Parser<'_> {
        Parser::new(lex(src))
    }

    // count is -1: prog has no return value.
    pub fn count(_: &Parser<'_>, _: &Prog<'_>) -> i32 {
        -1
    }

    pub fn recover<'s>(p: &mut Parser<'s>) -> Prog<'s> {
        p.parse_prog_with_recovery()
    }

    pub fn first<'s>(p: &mut Parser<'s>) -> Result<Prog<'s>, String> {
        p.parse_prog().map_err(|e| e.to_string())
    }
}

fn put(out: &mut String, s: &str) {
    out.push_str(&format!("{}\n{}\n", s.len(), s));
}

fn put_all(out: &mut String, ss: &[String]) {
    put(out, &ss.len().to_string());
    for s in ss {
        put(out, s);
    }
}

fn main() {
    let path = std::env::args().nth(1).expect("usage: code_dump <inputs>");
    let data = std::fs::read(path).expect("read the inputs");
    let mut out = String::new();
    let mut at = 0;
    while at < data.len() {
        let nl = at
            + data[at..]
                .iter()
                .position(|&b| b == b'\n')
                .expect("a length");
        let n: usize = std::str::from_utf8(&data[at..nl]).unwrap().parse().unwrap();
        let src = std::str::from_utf8(&data[nl + 1..nl + 1 + n]).expect("UTF-8 input");
        at = nl + 1 + n + 1;

        let mut p = grammar_parse::new(src);
        let parsed = grammar_parse::recover(&mut p);
        put(&mut out, &grammar_parse::count(&p, &parsed).to_string());
        put_all(&mut out, &p.trace);
        put(&mut out, &parsed.tree.to_string_tree());
        let errors: Vec<String> = parsed
            .tree
            .syntax_errors()
            .iter()
            .map(|e| e.to_string())
            .collect();
        put_all(&mut out, &errors);
        let merged: Vec<String> = parsed
            .tree
            .merged_errors()
            .iter()
            .map(|e| e.to_string())
            .collect();
        put_all(&mut out, &merged);

        let mut p = grammar_parse::new(src);
        let first = grammar_parse::first(&mut p);
        put_all(&mut out, &p.trace);
        match first {
            Ok(parsed) => {
                put(&mut out, "");
                put(&mut out, &grammar_parse::count(&p, &parsed).to_string());
            }
            Err(e) => {
                put(&mut out, &e);
                put(&mut out, "-1");
            }
        }
    }
    std::io::stdout().write_all(out.as_bytes()).unwrap();
}
