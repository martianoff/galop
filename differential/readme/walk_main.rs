// The crate root of walk.rs, a snippet of the README: the modules, declared
// as calc.rs declares galop_parser's, and the snippet.
#[allow(dead_code)]
mod calc_rs {
    pub mod calc_lexer;
    pub mod calc_parser;
}

use calc_rs::calc_parser;

include!("walk.rs");
