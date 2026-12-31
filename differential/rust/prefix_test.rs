// Tests of galop's Rust parser on Prefix.g4, built in as the crate grammar,
// where it gives another tree than ANTLR's Go parser, the reference of the
// other tests: from again, an entry rule that can call itself, it builds the
// tree ANTLR's Java parser builds once its DFA is warm (see "Entry rules that
// do not end with EOF" in docs/DESIGN.md). A change that gives such entries an
// SLL pass has to keep this tree.

use grammar::prefix_parser::parse_again;

#[test]
fn self_calling_entry() {
    let tree = parse_again("OPEN OPEN LEAF LEAF LEAF").unwrap();
    assert_eq!(
        tree.to_string_tree(),
        "(again (twice OPEN (again (twice OPEN (again LEAF)) LEAF)) LEAF)"
    );
}
