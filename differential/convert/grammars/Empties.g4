// A grammar for galop's tests of ANTLR's state numbers, which the antlr
// flavor's contexts and errors carry: rules with empty alternatives, of whose
// states ANTLR's tool drops one more or one fewer than of other elements. An
// error in the count shifts every later state's number, so the rules that call
// others, whose contexts say where they were called from, come last.
grammar Empties;

// `()` ends an alternative of a block in a block.
nested : ( ( A () | B ) | C D ) E ;
// `()` ends an alternative of a rule that a later rule's block starts with.
first : D | E () ;
// An empty primary alternative that is not the first one.
sum : A C* | | sum PLUS sum ;
call : ( first | B ) nested | C sum ;
prog : ( call SEMI )* EOF ;

A : 'a' ;
B : 'b' ;
C : 'c' ;
D : 'd' ;
E : 'e' ;
PLUS : '+' ;
SEMI : ';' ;
WS : [ \n]+ -> skip ;
