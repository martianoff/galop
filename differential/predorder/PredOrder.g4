// Predicates that prediction evaluates together, met in different orders. In x and
// y they are the operands of one OR: after A, p1 to p6, and after B, p6 to p1. In v
// and w the operands are conjunctions: v meets q1 q2, q3 q4 and q5 q6 in that order,
// and w the other way round. x and y are the same rule, so that an input can reach it
// after A first or after B first.
grammar PredOrder;

@parser::members {
// Trace is the predicates evaluated, in order.
var Trace []string

func yes(n string) bool {
	Trace = append(Trace, n)
	return true
}

func no(n string) bool {
	Trace = append(Trace, n)
	return false
}
}

// The action keeps the parser from walking in SLL mode first, which evaluates
// predicates again.
prog : ( TX x | TY y | TV v | TW w )+ EOF {Trace = append(Trace, "end")} ;
x : ( p1 A | p2 A | p3 A | p4 A | p5 A | p6 A | p6 B | p5 B | p4 B | p3 B | p2 B | p1 B ) C D | ( A | B ) C D ;
y : ( p1 A | p2 A | p3 A | p4 A | p5 A | p6 A | p6 B | p5 B | p4 B | p3 B | p2 B | p1 B ) C D | ( A | B ) C D ;
v : ( q1 q2 A | q3 q4 A | q5 q6 A | q5 q6 B | q3 q4 B | q1 q2 B ) C D | ( A | B ) C D ;
w : ( q5 q6 A | q3 q4 A | q1 q2 A | q1 q2 B | q3 q4 B | q5 q6 B ) C D | ( A | B ) C D ;
p1 : {no("p1")}? ;
p2 : {no("p2")}? ;
p3 : {no("p3")}? ;
p4 : {no("p4")}? ;
p5 : {no("p5")}? ;
p6 : {no("p6")}? ;
q1 : {yes("q1")}? ;
q2 : {no("q2")}? ;
q3 : {yes("q3")}? ;
q4 : {no("q4")}? ;
q5 : {yes("q5")}? ;
q6 : {no("q6")}? ;
A : 'a' ;
B : 'b' ;
C : 'c' ;
D : 'd' ;
TX : 'x' ;
TY : 'y' ;
TV : 'v' ;
TW : 'w' ;
WS : ' '+ -> skip ;
