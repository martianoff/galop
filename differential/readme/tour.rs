use calc_lexer::{lex, token};
use calc_parser::{parse_prog, parse_prog_with_recovery, ParseErrorKind, Stat};

fn main() {
    // Tokens: ANTLR's, the default channel's in `tokens`, ending with EOF,
    // with byte spans into the source and ANTLR's line and column.
    let toks = lex("x = 10;");
    assert_eq!(toks.tokens[2].kind, token::INT);
    assert_eq!(toks.text(2), "10");

    // A tree: Copy node handles, a type per rule and labeled alternative,
    // with ANTLR's getters (`stat_all()` is ANTLR's `stat()` list).
    let tree = parse_prog("x = 1; print x, 2;").unwrap();
    for stat in tree.root().stat_all() {
        match stat.typed() {
            Stat::Assign(a) => assert_eq!(a.target().unwrap().text(), "x"),
            Stat::Print(p) => assert_eq!(p.args().count(), 2),
            _ => {}
        }
    }

    // The first syntax error, as ANTLR reports it.
    let err = parse_prog("x = ;").unwrap_err();
    assert_eq!(err.kind, ParseErrorKind::InputMismatch);
    assert_eq!(
        err.to_string(),
        "line 1:4 mismatched input ';' expecting {'-', '(', ID, INT}"
    );

    // Recovery, as ANTLR's default error strategy recovers: every error it
    // reports, and the tree it builds, with its error nodes.
    let tree = parse_prog_with_recovery("x = ; print 1;");
    assert_eq!(tree.syntax_errors().len(), 1);
    println!("{}", tree.to_string_tree());
}
