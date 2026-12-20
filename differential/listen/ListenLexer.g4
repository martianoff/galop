// A lexer grammar for galop's tests of what a lexer's error listeners see and
// may do: an error after part of a token ('-' without '>', '1.' without a
// digit), at once ('#'), and inside a token a more command started ('<a#').
lexer grammar ListenLexer;

ARROW : '->' ;
ID : [a-z\u00E9]+ ;
NUM : [0-9]+ ('.' [0-9]+)? ;
WS : [ \t\r\n]+ -> skip ;
OPEN : '<' -> more, pushMode(INTAG) ;

mode INTAG;
TAG : '>' -> popMode ;
TAGCH : [a-z] -> more ;
