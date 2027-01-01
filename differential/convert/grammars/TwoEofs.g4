// A grammar for galop's tests of a rule that ends with EOF and is called by one
// that does too: the input ends only after both.
grammar TwoEofs;

prog : items EOF ;
// Only the token after an item's last `n` tells plain from closed, and at the
// end of the input that is EOF.
items : ( N | plain | closed )* EOF ;
plain : A N* ;
closed : A N* B ;

A : 'a' ;
B : 'b' ;
N : 'n' ;
WS : [ \n]+ -> skip ;
