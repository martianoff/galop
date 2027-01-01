// An entry rule without EOF where ANTLR's prediction finds no viable alternative
// and falls back on one that left the decision's rule on the way. Which did is
// kept in the DFA states, so it matters which states are one state.
grammar Reuse;

// `b a a c`: the loop is predicted twice, at each `a`. The two predictions
// reach the same configurations, but in one of them alternative 1 had left e
// and come back into its loop.
e : e A | e C C | B? ;
ee : ( e A )* e EOF ;

A : 'a' ;
B : 'b' ;
C : 'c' ;
W : [ \r\n]+ -> skip ;
