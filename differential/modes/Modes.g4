// A lexer grammar for galop's tests of lexer modes: pushMode nested several
// levels deep, popMode, mode() replacing the mode on top of the stack, more
// across a mode switch, type(), skip and channel() in modes, the same text
// giving different tokens in different modes, a recursive fragment in a mode
// other than the first (the tests generate it with -DlexerDepth=2, so nested
// blocks are matched on the ATN), and recognition errors inside a mode. No
// input pops more modes than it pushed.
lexer grammar Modes;

channels { NOTES }

TEXT : ~[<${'\\\n]+ ;
NL : '\n' ;
ESC : '\\' . ;
TAG_OPEN : '<' -> pushMode(TAG) ;
INTER_OPEN : '${' -> pushMode(INTER) ;
QUOTE : '\'' -> more, mode(QUOTED) ;
STRAY : '$' ;

mode TAG;
TAG_CLOSE : '>' -> popMode ;
SLASH : '/' ;
NAME : [a-z]+ ;
EQ : '=' ;
VALUE_OPEN : '"' -> pushMode(VALUE) ;
TAG_WS : [ \t\r\n]+ -> skip ;
TAG_NOTE : '#' ~[>#]* -> channel(NOTES) ;

mode VALUE;
VALUE_TEXT : ~["$\n]+ ;
VALUE_INTER : '${' -> type(INTER_OPEN), pushMode(INTER) ;
VALUE_CLOSE : '"' -> popMode ;
DOLLAR : '$' ;

mode INTER;
INTER_CLOSE : '}' -> popMode ;
NESTED_OPEN : '{' -> pushMode(INTER) ;
ID : [a-z]+ ;
DOT : '.' ;
COLON : ':' -> mode(ARGS) ;
INTER_WS : ' '+ -> skip ;
BLOCK : '[' NEST ']' ;
fragment NEST : ( '[' NEST ']' | ~[[\]] )* ;

mode ARGS;
ARG : [a-z0-9]+ ;
COMMA : ',' ;
ARGS_CLOSE : '}' -> popMode ;
ARGS_WS : ' '+ -> skip ;
ARGS_NOTE : '#' [a-z]* -> channel(HIDDEN) ;

mode QUOTED;
QUOTED_TEXT : ~['\n]* '\'' -> mode(DEFAULT_MODE) ;
QUOTED_LINE : '\n' -> type(TEXT), mode(DEFAULT_MODE) ;
