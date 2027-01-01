// The lexer grammar for AddedParser.g4 (see there). SHARED is in both grammars'
// tokens {}: it is this lexer's token.
lexer grammar AddedLexer;

tokens { SHARED }

ID : [a-z]+ ;
LP : '(' ;
RP : ')' ;
DOLLAR : '$' -> type(SHARED) ;
WS : [ \t\n]+ -> skip ;
