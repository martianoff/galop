// Preds.g4 (differential/preds) with its code in Rust: semantic predicates
// that decide alternatives, in SLL and full-context prediction, past
// actions, in loops and in a left-recursive rule, with and without a fail
// option, for galop's Rust parser against ANTLR's Go parser of Preds.g4
// (see rscode_test.go). The rules are Preds.g4's; its globals Keywords and
// Plus are the Parser's fields keywords and minus (Plus is !minus, so that
// a new Parser starts as Preds.g4's reset does), and the actions record
// what they see in the Parser's trace.
grammar RsPreds;

@parser::header {
use std::collections::HashSet;
}

@parser::structmembers {
    pub trace: Vec<String>,
    pub keywords: HashSet<String>,
    pub minus: bool,
}

@parser::members {
impl<'a> Parser<'a> {
    // tr records what an action saw.
    fn tr(&mut self, s: String) {
        self.trace.push(s);
    }

    // text_at is the text of the token i ahead, or behind for i < 0.
    fn text_at(&self, i: isize) -> String {
        self.lt(i).map_or(String::new(), |t| t.text)
    }

    // adjacent says the token before the current one ends where it starts.
    fn adjacent(&self) -> bool {
        match (self.lt(-1), self.lt(1)) {
            (Some(a), Some(b)) => a.stop + 1 == b.start,
            _ => false,
        }
    }
}
}

prog : (s=stmt { let text = $s.text; self.tr(format!("stmt {}", text)); })* EOF ;

stmt
    : 'kw' ID ';' { self.keywords.insert($ID.text); }                                         # Kw
    | 'plus' ';' { self.minus = !self.minus; }                                                # Flip
    | {self.keywords.contains(&self.text_at(1))}? ID expr? ';' { self.tr(format!("cmd {}", $ID.text)); } # Cmd
    | expr ';' { let text = $expr.text; self.tr(format!("expr {}", text)); }                 # ExprStmt
    | 'if' expr stmt ('else' stmt)?                                                           # If
    | '{' stmt* '}'                                                                           # Block
    | 'n' n=INT {$n.int > 2}?<fail='too\tsmall \'n\' \u00e9 \\'> ';'                           # Small
    | 'm' m=INT {$m.int % 2 == 0}?<fail={format!("odd {}", $m.text)}> ';'                    # Even
    | 'w' ({self.text_at(1) != "stop"}? ID | INT)+ ID? ';'                                    # Words
    | 'g' tag[1] tag[0] ';'                                                                   # Tags
    | 'a' { self.tr(String::from("before")); } {!self.minus}? ID ';'                          # After
    | ID '.' {self.adjacent()}? ID ';'                                                        # Dot
    | ID '.' ID ID ';'                                                                        # Spaced
    | 'p' list { self.tr(String::from("list")); } ';'                                         # PList
    | 'p' list {!self.minus}? ID ';'                                                          # PItem
    | 'c' cc ';'                                                                              # COne
    | 'd' cc 'e' ';'                                                                          # DTwo
    | 'c3' cd ';'                                                                             # CThree
    | 'd4' cd 'e' ';'                                                                         # DFour
    | 'c5' ce ';'                                                                             # CFive
    | 'd6' ce 'e' ';'                                                                         # DSix
    ;

// cc's decision is an SLL conflict that full-context prediction settles,
// with the predicate evaluated there.
cc : {!self.minus}? ID | ID 'e' ;

// cd's predicate reads the next token: full-context prediction evaluates it
// with the input where the decision starts.
cd : {self.text_at(1) != "e"}? ID | ID 'e' ;

// ce's conflict shows tokens past where it starts.
ce : {self.text_at(1) != ";"}? ID ID | ID ID 'e' ;

tag[k: i32]
    : {$k > 0}? ID
    | ID INT
    | INT
    ;

list : ID (',' ID)* ;

expr
    : expr op=('*' | '/') expr { self.tr(format!("muldiv {}", $op.text)); }
    | expr '+' {!self.minus}? expr
    | {!self.keywords.contains(&self.text_at(1))}? ID
    | INT
    | '(' expr ')'
    ;

INT : [0-9]+ ;
ID : [a-z]+ ;
WS : [ \t\r\n]+ -> skip ;
