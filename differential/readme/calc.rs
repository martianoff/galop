// calc.rs
#[allow(dead_code)]
mod calc_rs {
    pub mod calc_lexer;
    pub mod calc_parser;
}

use calc_rs::calc_parser;

fn main() {
    match calc_parser::parse_prog("x = 1; print x * 2;") {
        Ok(tree) => println!("{}", tree.to_string_tree()),
        Err(e) => eprintln!("{e}"), // line 1:4 mismatched input ...
    }
}
