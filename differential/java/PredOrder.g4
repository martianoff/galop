// Predicates that prediction evaluates together, as the operands of one OR, met in
// two orders: after A, p1 to p6, and after B, p6 to p1. Both tokens lead to the
// same configurations, in another order. ANTLR keeps that order apart, and where
// operands share a bucket of its hash set, their evaluation shows it. So galop
// must not take the order over from the input it parsed first: x and y are the
// same rule, which the programs reach after A and after B first.
grammar PredOrder;

@lexer::members {
/** unused is code that is not Go, as the grammars left out for the Go target have. */
boolean unused;
}

@parser::members {
/** trace is the predicates evaluated, in order. */
public final List<String> trace = new ArrayList<>();

boolean no(int n) {
  trace.add("p" + n);
  return false;
}
}

// The action keeps the parser from walking in SLL mode first, which evaluates
// predicates again.
prog : ( X x | Y y )+ EOF {trace.add("end");} ;
x : ( p1 A | p2 A | p3 A | p4 A | p5 A | p6 A | p6 B | p5 B | p4 B | p3 B | p2 B | p1 B ) C D | ( A | B ) C D ;
y : ( p1 A | p2 A | p3 A | p4 A | p5 A | p6 A | p6 B | p5 B | p4 B | p3 B | p2 B | p1 B ) C D | ( A | B ) C D ;
p1 : {no(1)}? ;
p2 : {no(2)}? ;
p3 : {no(3)}? ;
p4 : {no(4)}? ;
p5 : {no(5)}? ;
p6 : {no(6)}? ;
A : 'a' ;
B : 'b' ;
C : 'c' ;
D : 'd' ;
X : 'x' ;
Y : 'y' ;
WS : ' '+ -> skip ;
