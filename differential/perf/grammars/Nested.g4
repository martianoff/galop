lexer grammar Nested;

// A recursive fragment (GROUP) that several tokens reach through another
// fragment (BODY): each caller multiplies the lexer DFA's states at every
// level of rule-call depth.

CONTEXT  : '$$' BODY ;
PATH     : '$' BODY ;
VARIABLE : '$' NAME BODY ;

fragment BODY  : GROUP? ('.' NAME? GROUP?)* ;
fragment GROUP : '[' (GROUP | ~[\]])* ']' ;

STRING : '\'' (ESCAPE | ~['\\\u0000-\u001F])*? '\'' ;
NUMBER : '-'? [0-9]+ ('.' [0-9]+)? ;
NAME   : ([0-9a-zA-Z_] | UNICODE)+ ;
DOT    : '.' ;
COMMA  : ',' ;
LPAREN : '(' ;
RPAREN : ')' ;
WS     : [ \t\n]+ -> skip ;

fragment ESCAPE  : '\\' (UNICODE | .) ;
fragment UNICODE : 'u' HEX HEX HEX HEX ;
fragment HEX     : [0-9a-fA-F] ;
