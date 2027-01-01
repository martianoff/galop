// Pins what galop's Rust parser gives on the input ANTLR parses in two ways (see
// //differential/mergecache:MergeCache.g4): the answer of ANTLR's second parse,
// every time. ANTLR has no Rust runtime to pin its own two answers with; the
// tests of the other targets do.

use grammar::mergecache_parser::{parse_x, parse_y3, parse_z0};

macro_rules! answer {
    ($parse:ident, $src:expr) => {
        match $parse($src) {
            Ok(tree) => tree.to_string_tree(),
            Err(_) => "error".to_string(),
        }
    };
}

#[test]
fn answers() {
    for _ in 0..2 {
        assert_eq!(answer!(parse_x, "ababbb"), "(x a b (x a b b) b)");
        assert_eq!(answer!(parse_y3, "aabcb"), "(y3 (y0 a (y3 a b c) b))");
        assert_eq!(answer!(parse_y3, "aabcba"), "error");
        assert_eq!(
            answer!(parse_z0, "bbbababb"),
            "(z0 (z1 b) (z0 (z1 b) (z0 b) a b) a b)"
        );
    }
}
