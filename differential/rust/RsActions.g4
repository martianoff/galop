// A lexer grammar for galop's tests of embedded actions and predicates in
// lexer rules, with Rust code, for the Rust target: the rules of
// differential/actions/Actions.g4 with its Go code written in Rust, so that
// the Rust lexer's tokens, errors and the log its actions write can be
// checked against ANTLR's Go lexer of Actions.g4 (ANTLR has no Rust target).
// The actions log what they see in log, in the format Actions.g4's actions
// log in Log: note quotes the text as Go's %q quotes it. Each action's code
// is laid out as rustfmt lays it out in the generated lexer, so that the
// tests' rustfmt check holds; ANTLR reads a quote in an action as the start
// of a character literal, so the code names no lifetime. The members also
// declare RsActionsBase, the superclass the tests give the lexer with
// -DsuperClass=RsActionsBase.
lexer grammar RsActions;

@lexer::header {
use std::fmt::Write as _;
}

@lexer::structmembers {
/// What the actions saw, in order.
pub log: Vec<String>,
depth: i32,
loud: bool,
}

@lexer::members {
/// RsActionsBase is the superclass the tests give the lexer with
/// -DsuperClass=RsActionsBase: it adds a field, which the lexer derefs to.
#[derive(Default)]
pub struct RsActionsBase {
    /// A count a program keeps through the lexer.
    pub count: usize,
}

/// note is how an action's view of lx is logged.
fn note(lx: &Lexer, what: &str) -> String {
    format!(
        "{what} {} @{} {}:{} from {}",
        quote(lx.text()),
        lx.char_index(),
        lx.line(),
        lx.column(),
        lx.token_start_column()
    )
}

/// quote is s quoted as Go's %q quotes it, for the code points the tests'
/// inputs hold: printable ones as they are.
fn quote(s: &str) -> String {
    let mut q = String::from("\"");
    for c in s.chars() {
        match c {
            '"' => q.push_str("\\\""),
            '\\' => q.push_str("\\\\"),
            '\n' => q.push_str("\\n"),
            '\r' => q.push_str("\\r"),
            '\t' => q.push_str("\\t"),
            '\u{7}' => q.push_str("\\a"),
            '\u{8}' => q.push_str("\\b"),
            '\u{b}' => q.push_str("\\v"),
            '\u{c}' => q.push_str("\\f"),
            c if c < ' ' || c == '\u{7f}' => write!(q, "\\x{:02x}", c as u32).unwrap(),
            c => q.push(c),
        }
    }
    q.push('"');
    q
}
}

channels { QUIET }

// A '#' that starts a line begins a directive; elsewhere it is a HASH.
DIRECTIVE : {self.column() == 0}? '#' [a-z]+ {self.log.push(note(self, "directive"));} ;
HASH : '#' ;
// A word is an ID unless the text so far is "stop" there.
ID : [a-z]+ {self.text() != "stop"}? ;
STOP : 'stop' ;
// A number takes a fraction only when a digit follows the dot.
NUM : [0-9]+ ( {(0x30..=0x39).contains(&self.input().la(2))}? '.' [0-9]+ )? ;
DOT : '.' ;
// Actions met before the end see the text up to where they are.
TAG : '<' {self.log.push(note(self, "tag"));}
    [a-z] ( '/' {self.log.push(note(self, "slash"));} )? '>' ;
LIST : '[' ( [a-z\n] {self.log.push(note(self, "item"));} )* ']' ;
// Actions that change the text, the type and the channel, and skip.
UPPER : [A-Z]+ {self.set_text(self.text().to_lowercase());} ;
BANG : '!' {self.set_type(2);} ;
TILDE : '~' [a-z]* {self.set_channel(2);} ;
DROP : '%' {self.skip();} ;
LOUD : '^' {self.loud = !self.loud;} ;
// While loud, a star is a BANG; a type command after the action wins.
STAR : '*' {if self.loud {
    self.set_type(2);
}} ;
PLUS : '+' {self.set_type(2);} -> type(HASH) ;
// Blocks push a mode from an action and count their depth.
OPEN : '{' {self.depth += 1;
self.push_mode(mode::BLOCK);} ;
// Parentheses nest through a recursive fragment with a predicate.
PAREN : '(' NEST ')' ;
fragment NEST : ( '(' NEST ')' | {!self.loud}? [a-z] | [0-9] )* ;
// A fragment's action never runs; its predicate is evaluated.
WORD : '@' LETTERS {self.log.push(note(self, "word"));} ;
fragment LETTERS : {!self.loud}? [a-z]+ {self.log.push("never".to_string());} ;
QUOTE : '"' -> more, pushMode(STR) ;
// A prefix's action, met before its end, runs on a more; it also reads the
// input past the token's end, which is empty there at the input's end.
PREFIX : '$' {self.log.push(note(self, "prefix"));
let at = self.char_index();
let past = self.input().text(at + 1, at + 3);
self.log.push(format!("past {past}"));} '$' -> more ;
// A predicate sees no type before its token's actions run, whatever the
// token before or a more set.
TYPED : '=' {self.token_type() == 0}? '=' ;
EQ : '=' ;
NL : '\n' ;
WS : ' '+ -> skip ;

mode BLOCK;
CLOSE : '}' {self.depth -= 1;
self.pop_mode();} ;
NESTED : '{' {self.depth += 1;} -> pushMode(BLOCK) ;
DEEP_ID : [a-z]+ {self.depth > 1}? ;
SHALLOW_ID : [a-z]+ ;
BLOCK_WS : [ \n]+ -> skip ;

mode STR;
STR_END : '"' {self.log.push(note(self, "str"));} -> popMode ;
STR_TEXT : ~["]+ -> more ;
