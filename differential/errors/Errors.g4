// A grammar whose decisions galop settles without runtime prediction, with
// the constructs ANTLR's error strategy treats differently: rule-level token
// sets, set matches, optional blocks, `*` and `+` loops with one or several
// alternatives or a block first, non-greedy loops, a block of alternatives that
// name one token, nullable rules, labels, wildcards, comments on a hidden
// channel and a token only a parser rule defines: DIGITS, a fragment rule,
// which ANTLR makes a token no lexer rule produces (warning 125), so it is
// expected in errors and never matched. errors_test.go checks galop's syntax
// errors against ANTLR's on mutations of a few programs.
grammar Errors;

prog : decl* EOF ;
// snippet is a second entry rule, with no EOF and called by no rule: ANTLR's
// lookahead at its end is EOF.
snippet : 'eval' name ('+' | '-') literal? ;
decl : 'let' name ('=' expr)? ';'           # Let
     | 'fn' name '(' params? ')' block       # Fn
     | 'type' name ('{' field+ '}' | '=' type) # TypeDecl
     ;
params : param (',' param)* ;
param : name ':' type ;
field : name type ';' ;
type : name ('[' type ']')? | '*' type ;
block : '{' stmt* '}' ;
stmt : 'return' expr? ';'
     | 'if' expr block ('else' (block | stmt))?
     | 'loop' (stmt | block)+ 'end'
     | expr ('=' expr)? ';'
     | 'pair' ((name | INT) ('+' | '-'))+ ';'
     | 'each' (name | '(' expr ')')+? 'do' block
     | 'skip' (name ',')*? 'until' name ';'
     | 'mark' ('end' | 'end') name ';'
     | ';'
     ;
expr : unary (op unary)* ;
unary : ('-' | '!')* primary ;
primary : name args? | literal | '(' expr ')' | '[' ~']'* ']' | '#' . ;
args : '(' (expr (',' expr)*)? ')' ;
op : '+' | '-' | '*' | '/' | '==' | '<' ;
literal : INT | STRING | 'true' | 'false' | DIGITS ;
name : ID | 'type' ;

ID : [a-zA-Z_] [a-zA-Z_0-9]* ;
INT : DIGITS ;
fragment DIGITS : [0-9]+ ;
STRING : '"' ~["\n]* '"' ;
COMMENT : '//' ~[\n]* -> channel(HIDDEN) ;
WS : [ \t\r\n]+ -> skip ;
