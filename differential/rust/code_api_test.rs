// Tests of the API of a galop Rust lexer with code that ANTLR's lexer has no
// counterpart for, on RsActions.g4's lexer with its superclass
// (-DsuperClass=RsActionsBase), built in as the crate lexer: a Lexer that
// lexes several inputs and keeps its fields, the texts the actions set, the
// superclass the Lexer derefs to, and popMode with no saved mode from an
// action.

use lexer::{mode, token, LexErrorKind, LexOptions, Lexer};

// A Lexer keeps what its fields hold from one input to the next; lex makes
// a new one each time.
#[test]
fn lexer_keeps_its_fields() {
    let mut lx = Lexer::new();
    lx.lex("<a>");
    lx.lex("<b>");
    assert_eq!(
        lx.log,
        ["tag \"<\" @1 1:3 from 0", "tag \"<\" @1 1:3 from 0"]
    );
    let ts = lexer::lex("<a>");
    assert_eq!(ts.tokens[0].kind, token::TAG);
}

// A text an action sets is its token's text; the token's span is still its
// slice of the source.
#[test]
fn texts_the_actions_set() {
    let ts = lexer::lex("x ABC y");
    let kinds: Vec<i32> = ts.tokens.iter().map(|t| t.kind).collect();
    assert_eq!(kinds, [token::ID, token::UPPER, token::ID, token::EOF]);
    assert_eq!(ts.texts, [(1, "abc".to_string())]);
    assert_eq!(ts.text(1), "abc");
    assert_eq!(&ts.src[ts.tokens[1].span()], "ABC");
    assert_eq!(ts.text(0), "x");
    assert_eq!(ts.text(3), "<EOF>");
}

// The Lexer derefs to its superclass, whose fields a program reaches
// through it.
#[test]
fn lexer_derefs_to_its_superclass() {
    let mut lx = Lexer::new();
    lx.count += 2;
    assert_eq!(lx.base.count, 2);
    assert_eq!(lx.count, 2);
}

// An action's popMode with no saved mode ends lexing with the located
// error, as a popMode command's does, after the token's actions.
#[test]
fn pop_mode_from_an_action_with_no_saved_mode() {
    let mut lx = Lexer::new();
    let ts = lx.lex_with("a }", LexOptions::default().mode(mode::BLOCK));
    assert!(ts.stopped);
    let e = ts.errors.last().unwrap();
    assert_eq!(e.kind, LexErrorKind::PopModeWithNoSavedMode);
    assert_eq!((e.line, e.column), (1, 2));
    assert_eq!(e.message, "popMode with no saved mode at: '}'");
    let kinds: Vec<i32> = ts.tokens.iter().map(|t| t.kind).collect();
    assert_eq!(kinds, [token::SHALLOW_ID, token::EOF]);
    assert_eq!(lx.mode(), mode::BLOCK);
    assert!(lx.mode_stack().is_empty());
}
