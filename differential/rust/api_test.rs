// Tests of the API of galop's Rust lexers that ANTLR's lexer has no
// counterpart for, on Modes.g4's lexer, built in as the crate lexer: input
// too large for the tokens' u32 positions, popMode with no saved mode,
// starting in another mode, token_name, hidden_before and LexError's
// Display.

use lexer::{channel, mode, token, LexErrorKind, LexOptions};

// Lexing from line u32::MAX - 2 leaves room for two bytes of input: every
// line, column and offset stays at most u32::MAX.
#[test]
fn input_that_fits_from_a_late_line() {
    let src = "\n\n";
    let ts = lexer::lex_with(src, LexOptions::default().line(u32::MAX - 2));
    assert!(ts.errors.is_empty(), "{:?}", ts.errors);
    assert!(!ts.stopped);
    let kinds: Vec<i32> = ts.tokens.iter().map(|t| t.kind).collect();
    assert_eq!(kinds, [token::NL, token::NL, token::EOF]);
    let eof = ts.tokens[2];
    assert_eq!(
        (eof.line, eof.column, eof.start, eof.end),
        (u32::MAX, 0, 2, 2)
    );
}

// One line later the same input could pass u32::MAX: lexing stops at once
// with a located error, and EOF at the start.
#[test]
fn input_too_large_from_a_late_line() {
    let src = "\n\n";
    let ts = lexer::lex_with(src, LexOptions::default().line(u32::MAX - 1));
    assert!(ts.stopped);
    assert_eq!(ts.errors.len(), 1);
    let e = &ts.errors[0];
    assert_eq!(e.kind, LexErrorKind::InputTooLarge);
    assert_eq!((e.line, e.column, e.token_index), (u32::MAX - 1, 0, 0));
    assert_eq!(
        e.message,
        "input too large: 2 bytes from line 4294967294, column 0 pass the tokens' 32-bit positions"
    );
    assert_eq!(ts.tokens.len(), 1);
    let eof = ts.tokens[0];
    assert_eq!((eof.kind, eof.start, eof.end), (token::EOF, 0, 0));
    assert_eq!(ts.text(0), "<EOF>");
}

// The column counts as the line does.
#[test]
fn input_too_large_from_a_late_column() {
    let ok = lexer::lex_with("ab", LexOptions::default().column(u32::MAX - 2));
    assert!(ok.errors.is_empty() && !ok.stopped);
    assert_eq!(ok.tokens[1].column, u32::MAX);
    let ts = lexer::lex_with("ab", LexOptions::default().column(u32::MAX - 1));
    assert!(ts.stopped);
    assert_eq!(ts.errors[0].kind, LexErrorKind::InputTooLarge);
    assert_eq!((ts.errors[0].line, ts.errors[0].column), (1, u32::MAX - 1));
}

// Started in mode TAG, '>' pops a mode none saved: ANTLR's lexer fails with
// "Empty Stack"; galop's reports it where the token starts and stops, after
// the tokens and errors before it.
#[test]
fn pop_mode_with_no_saved_mode() {
    let ts = lexer::lex_with("a ~\n b>c", LexOptions::default().mode(mode::TAG));
    let kinds: Vec<i32> = ts.tokens.iter().map(|t| t.kind).collect();
    assert_eq!(kinds, [token::NAME, token::NAME, token::EOF]);
    assert!(ts.stopped);
    assert_eq!(ts.errors.len(), 2);
    assert_eq!(ts.errors[0].kind, LexErrorKind::TokenRecognition);
    assert_eq!(
        ts.errors[0].to_string(),
        "line 1:2 token recognition error at: '~'"
    );
    let e = &ts.errors[1];
    assert_eq!(e.kind, LexErrorKind::PopModeWithNoSavedMode);
    assert_eq!(e.to_string(), "line 2:2 popMode with no saved mode at: '>'");
    assert_eq!(e.token_index, 2);
    let eof = ts.tokens[2];
    assert_eq!((eof.line, eof.column, eof.start, eof.end), (2, 2, 6, 6));
}

#[test]
#[should_panic(expected = "lexer mode 6 is not one of the Modes lexer's 6 modes")]
fn mode_out_of_range() {
    let _ = lexer::lex_with("", LexOptions::default().mode(6));
}

#[test]
fn token_names() {
    assert_eq!(lexer::token_name(token::EOF), "<EOF>");
    assert_eq!(lexer::token_name(0), "<INVALID>");
    assert_eq!(lexer::token_name(token::TEXT), "TEXT");
    assert_eq!(lexer::token_name(token::TAG_OPEN), "'<'");
    assert_eq!(lexer::token_name(token::QUOTE + 1), "<INVALID>");
    assert_eq!(lexer::token_name(-2), "<INVALID>");
}

// Off-channel tokens sit between the default-channel tokens they come
// between; hidden_before finds them.
#[test]
fn hidden_before() {
    let ts = lexer::lex("<a #one#two>x");
    let kinds: Vec<i32> = ts.tokens.iter().map(|t| t.kind).collect();
    assert_eq!(
        kinds,
        [
            token::TAG_OPEN,
            token::NAME,
            token::TAG_CLOSE,
            token::TEXT,
            token::EOF
        ]
    );
    assert!(ts.hidden_before(0).is_empty());
    assert!(ts.hidden_before(1).is_empty());
    let notes: Vec<&str> = ts
        .hidden_before(2)
        .iter()
        .map(|h| &ts.src[h.token.span()])
        .collect();
    assert_eq!(notes, ["#one", "#two"]);
    assert_eq!(ts.hidden_before(2)[0].channel, channel::NOTES);
    assert_eq!(ts.hidden_text(1), "#two");
    assert!(ts.hidden_before(3).is_empty());
    assert!(ts.hidden_before(4).is_empty());
}

#[test]
fn stop_at_error() {
    let ts = lexer::lex_with("<a ~ b>", LexOptions::default().stop_at_error(true));
    assert!(ts.stopped);
    assert_eq!(ts.errors.len(), 1);
    let kinds: Vec<i32> = ts.tokens.iter().map(|t| t.kind).collect();
    assert_eq!(kinds, [token::TAG_OPEN, token::NAME, token::EOF]);
    assert_eq!((ts.tokens[2].start, ts.tokens[2].column), (3, 3));
}
