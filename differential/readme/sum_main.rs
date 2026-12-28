// The crate root of sum.rs, a snippet of the README: its grammar's modules,
// declared as calc.rs declares Calc's, and the snippet.
#[allow(dead_code)]
mod sum_rs {
    pub mod sum_lexer;
    pub mod sum_parser;
}

use sum_rs::{sum_lexer, sum_parser};

include!("sum.rs");
