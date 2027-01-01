// Token sets that ANTLR 4.13.1's Go runtime computes wrongly (see gosets_test.go).
grammar GoSets;

// Any token but one between the first and the last can follow name.
one : name (~LPAREN .*)? EOF ;
// Any token but two that have other tokens' numbers between them.
two : name (~(DOT | LPAREN) .*)? EOF ;
// Any token but two with adjacent numbers, and any but the first token.
near : name (~(X | Y) .*)? EOF ;
edge : name (~A .*)? EOF ;
name : USE ID ;

// The tokens that can start the loop's body, as ANTLR collects them: B, D and F, then
// A to G.
list : (B X | D X | F X | (A | B | C | D | E | F | G) Y)+ EOF ;

A : 'a' ;
B : 'b' ;
C : 'c' ;
D : 'd' ;
E : 'e' ;
F : 'f' ;
G : 'g' ;
X : 'x' ;
Y : 'y' ;
USE : 'use' ;
DOT : '.' ;
RPAREN : ')' ;
LPAREN : '(' ;
ID : 'id' ;
WS : ' '+ -> skip ;
