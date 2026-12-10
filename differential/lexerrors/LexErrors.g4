// A lexer grammar for galop's tests of how the native lexers end lexing: a
// popMode in the default mode, which has no saved mode to return to (ANTLR's
// lexer panics there with "Empty Stack"), and characters no rule matches.
lexer grammar LexErrors;

OPEN  : '{' -> pushMode(INNER) ;
CLOSE : '}' -> popMode ;
WORD  : [a-z]+ ;
WS    : [ \t\n]+ -> skip ;

mode INNER;
INNER_CLOSE : '}' -> popMode ;
INNER_WORD  : [a-z]+ ;
INNER_WS    : [ \t\n]+ -> skip ;
