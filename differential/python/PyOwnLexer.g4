// The lexer grammar for PyOwnParser.g4 (see there).
lexer grammar PyOwnLexer;

tokens { SHARED }

ID : [a-z]+ ;
LP : '(' ;
RP : ')' ;
DOLLAR : '$' -> type(SHARED) ;
WS : [ \t\n]+ -> skip ;
