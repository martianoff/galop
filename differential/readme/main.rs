// src/main.rs
#[allow(dead_code)]
mod calc_lexer;
#[allow(dead_code)]
mod calc_parser;

fn main() {
    match calc_parser::parse_prog("x = 1; print x * 2;") {
        Ok(tree) => println!("{}", tree.to_string_tree()),
        Err(e) => eprintln!("{e}"), // line 1:4 mismatched input ...
    }
}
