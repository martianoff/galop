// A decision of r3 whose static lookahead automaton has loops that are
// entered at more than one state. galop's Go target wrote it with goto, which
// Go up to 1.24.7, and 1.25.0 and 1.25.1, can compile wrongly
// (golang/go#75569): the fail-fast parse function then rejected valid input,
// or never returned. Whether they do depends on the machine code around the
// loops: the same grammar with its tokens written as literals passes. Found by
// fuzzing random grammars.
grammar Loops;

prog : (r1 SEMI)* EOF ;

r1 : (SEMI D (SEMI r2 D | B r5)?)+ (B | B D)+ D
   | r5 (A r3 | C)+
   | C A
   ;

r2 : (A D)? A | SEMI | C A ;

r3 : r5 SEMI (r5 | r5 (B | B C)+ C (C SEMI SEMI | A))*
   | r4
   | r4 (D | D B)+ B D
   ;

r4 : A A r5 ;

r5 : D
   | (D C ((A A)? A D B | B A)+)?
     ((SEMI C B | C)+ (D C C | A* A) C | B SEMI B) A
   ;

A : 'a' ;
B : 'b' ;
C : 'c' ;
D : 'd' ;
SEMI : ';' ;

WS : [ \t\r\n]+ -> skip ;
