// The lexer grammar Voc.g4's tokenVocab option names. Its token types are
// not those Voc.g4 would give its tokens itself, in order of use (see there).
lexer grammar VocLexer;

WS : [ \t\r\n]+ -> skip ;
NUM : [0-9]+ ;
ID : [a-z]+ ;
LP : '(' ;
RP : ')' ;
COMMA : ',' ;
