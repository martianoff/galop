// dump lexes inputs with one of galop's Rust lexers, built in as the crate
// lexer, and prints what it gives for //differential/rust's tests to compare
// with ANTLR's Go lexer (see rustlex.go).
//
// Usage: dump <inputs>, where inputs holds each input as its length in
// bytes, a newline, the input and a newline. It prints the lexer's names,
// "N <type>\t<literal>\t<symbolic>\t<token_name>" for each type and for EOF
// and a type past the last, then for each input "I", the tokens and errors
// lex gives, "S" and those of lex_with stopping at the first error, and "O"
// and those of lex_with from line 3, column 4. Tokens come in input order,
// the off-channel ones among them, each as "T <type> <channel> <line>
// <column> <start> <end> <bytes>" and its text on the next line; errors
// follow as "E <kind> <line> <column> <token index> <bytes>" and the
// message; "stopped <bool>" ends each.
//
// With the feature "log", for a lexer whose grammar's actions log what they
// see in a field log of its Lexer (differential/rust/RsActions.g4), the
// first lexing is a new Lexer's, and its log follows it, each line as
// "L <bytes>" and the line.

use std::env;
use std::fmt::Write as _;
use std::fs;
use std::io::{self, Write as _};

fn main() {
    let path = env::args().nth(1).expect("usage: dump <inputs>");
    let data = fs::read(path).expect("read the inputs");
    let mut out = String::new();
    let types = lexer::LITERAL_NAMES.len();
    for t in 0..types {
        let name = lexer::token_name(t as i32);
        let (literal, symbolic) = (lexer::LITERAL_NAMES[t], lexer::SYMBOLIC_NAMES[t]);
        writeln!(out, "N {t}\t{literal}\t{symbolic}\t{name}").unwrap();
    }
    writeln!(out, "N -1\t\t\t{}", lexer::token_name(lexer::token::EOF)).unwrap();
    writeln!(out, "N {types}\t\t\t{}", lexer::token_name(types as i32)).unwrap();
    let mut at = 0;
    while at < data.len() {
        let nl = at
            + data[at..]
                .iter()
                .position(|&b| b == b'\n')
                .expect("a length");
        let n: usize = std::str::from_utf8(&data[at..nl]).unwrap().parse().unwrap();
        let src = std::str::from_utf8(&data[nl + 1..nl + 1 + n]).expect("UTF-8 input");
        at = nl + 1 + n + 1;
        out.push_str("I\n");
        #[cfg(not(feature = "log"))]
        dump(&mut out, &lexer::lex(src));
        #[cfg(feature = "log")]
        {
            let mut lx = lexer::Lexer::new();
            let ts = lx.lex(src);
            dump(&mut out, &ts);
            for line in &lx.log {
                writeln!(out, "L {}", line.len()).unwrap();
                writeln!(out, "{line}").unwrap();
            }
        }
        out.push_str("S\n");
        let opts = lexer::LexOptions::default().stop_at_error(true);
        dump(&mut out, &lexer::lex_with(src, opts));
        out.push_str("O\n");
        let opts = lexer::LexOptions::default().line(3).column(4);
        dump(&mut out, &lexer::lex_with(src, opts));
    }
    io::stdout().write_all(out.as_bytes()).unwrap();
}

fn dump(out: &mut String, ts: &lexer::Tokens<'_>) {
    let mut h = 0;
    for (i, t) in ts.tokens.iter().enumerate() {
        while h < ts.hidden.len() && ts.hidden[h].next == i {
            let ht = &ts.hidden[h];
            token(out, &ht.token, ht.channel, ts.hidden_text(h));
            h += 1;
        }
        token(out, t, lexer::channel::DEFAULT_CHANNEL, ts.text(i));
    }
    for e in &ts.errors {
        let kind = match e.kind {
            lexer::LexErrorKind::TokenRecognition => "recognition",
            lexer::LexErrorKind::PopModeWithNoSavedMode => "popmode",
            lexer::LexErrorKind::InputTooLarge => "toolarge",
            _ => "other",
        };
        assert_eq!(
            e.to_string(),
            format!("line {}:{} {}", e.line, e.column, e.message)
        );
        let (line, column, index) = (e.line, e.column, e.token_index);
        writeln!(out, "E {kind} {line} {column} {index} {}", e.message.len()).unwrap();
        writeln!(out, "{}", e.message).unwrap();
    }
    writeln!(out, "stopped {}", ts.stopped).unwrap();
}

fn token(out: &mut String, t: &lexer::Token, channel: i32, text: &str) {
    let (kind, line, column, start, end) = (t.kind, t.line, t.column, t.start, t.end);
    writeln!(
        out,
        "T {kind} {channel} {line} {column} {start} {end} {}",
        text.len()
    )
    .unwrap();
    writeln!(out, "{text}").unwrap();
}
