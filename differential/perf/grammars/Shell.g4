lexer grammar Shell;

// A guard for the generation time of lexers shaped like earthly's: shell
// words of quoted strings and command substitutions that nest in each other,
// and line continuations that may hold comments. Inside a string, '$(' may
// be text or start a substitution; a backslash may escape a character or
// continue the line; after a continuation, '#' may start a comment or be
// text. The lexer DFA keeps every reading open, so its states multiply with
// each character at any rule-call depth, and no depth brings it within the
// state budget.

WORD    : (PLAIN | DQ | SQ | SUB)+ ;
SPACE   : [ \t] ([ \t] | CONT)* ;
NL      : [ \t]* ('\r'? '\n' | EOF) ;
COMMENT : [ \t]* '#' ~[\r\n]* ;

fragment PLAIN : ~[ \t\r\n"'\\] | '\\' . | CONT [ \t]* ;
fragment DQ    : '"' (SUB | ~["\\] | '\\' .)* '"' ;
fragment SQ    : '\'' (~['\\] | '\\' .)* '\'' ;
fragment SUB   : '$(' (~[ \t\r\n"'\\)] | '\\' . | DQ | SQ | SUB | SPACE)+ ')' ;
fragment CONT  : '\\' ([ \t]* '\r'? '\n' | [ \t]* COMMENT)+ ;
