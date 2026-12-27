// The crate root of sum.rs, a snippet of the README: its grammar's modules,
// declared as main.rs declares Calc's, and the snippet.
#[allow(dead_code)]
mod sum_lexer;
#[allow(dead_code)]
mod sum_parser;

include!("sum.rs");
