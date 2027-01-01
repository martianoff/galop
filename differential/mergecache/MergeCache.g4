// Rules ANTLR can parse in two ways from, depending on whether the process has
// parsed the input before: its full-context prediction finds contexts its SLL
// prediction merged in the same call, but only while the DFA does not hold the
// SLL prediction's states yet. galop parses as ANTLR does in a later parse (see
// "ANTLR's merge cache" in docs/DESIGN.md). Each block is the part of a random
// grammar that showed it.
grammar MergeCache;

xtop : x EOF ;
x : ( A+ B ( x | B A A? | A? x?? B ) )* ;

ytop : y3 EOF ;
y0 : A+ y3? B+ ;
y1 : | ( y2? ( C* B C )? | C* )? C ( B+ B | C A y2?? | C A y1 )?? ;
y2 : B C?? | y0? | ;
y3 : ( C+ | ( y0?? A A?? )+ B+ | B* y0 ( A* A A )? )+ | B | A ;

ztop : z0 EOF ;
z0 : ( z1+ ( z1 z1 z0+ | z1 A+ z1+ | z0 A A?? ) )* B ;
z1 : B B | B ;

A : 'a' ;
B : 'b' ;
C : 'c' ;
W : [ \r\n]+ -> skip ;
