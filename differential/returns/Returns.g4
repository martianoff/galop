// A grammar for galop's tests of a path that returns from a call of a
// left-recursive rule into an outer call of the same rule while prediction
// builds a start state. The precedence predicates it meets there are the outer
// call's, so the decision's precedence does not apply to them. ANTLR's Go
// runtime applies it all the same, drops ways on, and reports an error on some
// of these inputs, which ANTLR's other runtimes accept.
grammar Returns;

prog : '1' e EOF | '2' f EOF | '3' g EOF ;

// `1 d c d c`: after the first `d c`, the inner e is empty, and the second
// `d c` goes on in the outer one.
e : B? | D e n C | e D | e D C e ;
n : C* ;

// `2 b d d d a d`: d is a prefix operator with an optional trailer and a
// postfix operator too.
f : f B f | B? | D f A? | f D ;

// `3 c a c b c a c b c`: an operator with an optional part, as two
// alternatives (`e 'like' e` and `e 'like' e 'escape' e`).
g : g A g | g A g B g | C ;

A : 'a' ;
B : 'b' ;
C : 'c' ;
D : 'd' ;
W : [ \r\n]+ -> skip ;
