// A lexer grammar for galop's tests of a more command that runs into the end
// of the input: an unterminated string. ANTLR's lexer then emits EOF from
// where the string started, and its EOF token holds the string's text
// (`"abc`) instead of `<EOF>`, in trees and error messages alike.
lexer grammar MoreLexer;

ID : [a-z]+ ;
GT : '>' ;
WS : [ \t\n]+ -> skip ;
STRSTART : '"' -> more, mode(STR) ;

mode STR;
STRING : '"' -> mode(DEFAULT_MODE) ;
STRCH : . -> more ;
