// Tests of the API of galop's Rust parsers that the comparison with ANTLR's
// parser cannot reach, on Expr.g4's parser, built in as the crate grammar:
// tokens that do not end with EOF, or are none at all, parsed with
// recovery; and what a token error recovery skipped or made up gives,
// EOF in the tree twice included.

use grammar::expr_lexer::{lex, token};
use grammar::expr_parser::*;

// terminals are the tokens of the tree under node, in order.
fn terminals(node: Node<'_>) -> Vec<Terminal<'_>> {
    let mut out = Vec::new();
    for c in node.children() {
        match c {
            Child::Node(n) => out.extend(terminals(n)),
            Child::Terminal(t) => out.push(t),
        }
    }
    out
}

#[test]
fn tokens_without_eof() {
    let mut ts = lex("a = b ;");
    ts.tokens.pop();
    let tree = parse_prog_with_recovery_tokens(ts);
    let errors = tree.syntax_errors();
    assert_eq!(errors.len(), 1);
    assert_eq!(errors[0].kind, ParseErrorKind::NoEof);
    let root = tree.root();
    assert_eq!(root.child_count(), 0);
    assert_eq!(root.start().index(), 0);
    assert!(!root.start().is_error());
    assert!(root.stop().is_none());
}

// Without tokens, the root starts at a made-up EOF, so that start() has a
// token to give.
#[test]
fn no_tokens() {
    let mut ts = lex("");
    ts.tokens.clear();
    let tree = parse_prog_with_recovery_tokens(ts);
    assert_eq!(tree.syntax_errors()[0].kind, ParseErrorKind::NoEof);
    let start = tree.root().start();
    assert!(start.is_missing() && start.is_error());
    assert_eq!(start.text(), "<missing EOF>");
    assert_eq!(start.index(), 0);
    assert!(start.hidden_before().is_empty());
    assert_eq!(tree.root().text(), "");
}

// Single-token insertion makes up the missing ';' at EOF: an error token
// with ANTLR's text, the type it expected, the position of the token before
// EOF, an empty span where the token after the last one consumed starts,
// and the index of the token it was made up at.
#[test]
fn made_up_token() {
    let src = "a = b";
    let tree = parse_prog_with_recovery(src);
    let errors = tree.syntax_errors();
    assert_eq!(errors.len(), 1, "{errors:?}");
    assert_eq!(errors[0].kind, ParseErrorKind::MissingToken);
    assert_eq!(errors[0].message, "missing ';' at '<EOF>'");
    let missing: Vec<Terminal<'_>> = terminals(tree.root().node())
        .into_iter()
        .filter(|t| t.is_missing())
        .collect();
    assert_eq!(missing.len(), 1);
    let m = missing[0];
    assert!(m.is_error());
    assert_eq!(m.text(), "<missing ';'>");
    assert_eq!(m.index(), 3);
    let t = m.token();
    assert_eq!((t.line, t.column, t.start, t.end), (1, 4, 5, 5));
    assert_eq!(m.kind(), token::T__0);
    assert_eq!(
        tree.to_string_tree(),
        "(prog (stat a = (expr (term b)) <missing ';'>) <EOF>)"
    );
}

// Single-token deletion skips the second '=': an error token, among the
// tokens, which says so wherever it is got from.
#[test]
fn skipped_token() {
    let tree = parse_prog_with_recovery("a = = b ;");
    let errors = tree.syntax_errors();
    assert_eq!(errors.len(), 1, "{errors:?}");
    assert_eq!(errors[0].kind, ParseErrorKind::ExtraneousInput);
    assert_eq!(errors[0].token_index, Some(2));
    let skipped: Vec<Terminal<'_>> = terminals(tree.root().node())
        .into_iter()
        .filter(|t| t.is_error())
        .collect();
    assert_eq!(skipped.len(), 1);
    assert_eq!(skipped[0].index(), 2);
    assert!(!skipped[0].is_missing());
    assert_eq!(skipped[0].text(), "=");
}

// ANTLR never consumes EOF, so recovery can add it as an error token and
// the start rule then match it: two terminals of one token, only the first
// an error.
#[test]
fn eof_twice() {
    let tree = parse_prog_with_recovery("( (");
    assert_eq!(
        tree.to_string_tree(),
        "(prog (stat (expr (term ( (expr (term ( (expr term))) <EOF>)) <missing ';'>) <EOF>)"
    );
    let eofs: Vec<Terminal<'_>> = terminals(tree.root().node())
        .into_iter()
        .filter(|t| t.kind() == token::EOF)
        .collect();
    assert_eq!(eofs.len(), 2);
    assert!(eofs[0].is_error() && !eofs[0].is_missing());
    assert!(!eofs[1].is_error());
    assert_ne!(eofs[0], eofs[1]);
    assert_eq!((eofs[0].index(), eofs[1].index()), (2, 2));
    assert_eq!(eofs[0].text(), "<EOF>");
}

// A tree without errors is parse_prog's.
#[test]
fn no_errors() {
    let src = "a = b ; c ;";
    let tree = parse_prog_with_recovery(src);
    assert!(tree.syntax_errors().is_empty());
    assert_eq!(
        tree.to_string_tree(),
        parse_prog(src).unwrap().to_string_tree()
    );
}
