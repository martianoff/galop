// Conjunctions of predicates as the operands of one OR, met in two orders: in x
// p1&&p2, p3&&p4 and p5&&p6 after A and the other way round after B, and in y
// the reverse. In each pair the first holds and the second fails. So the trace
// shows the order of the pairs and the order within one, and none may depend on
// what the process parsed before.
//
// ANTLR's Java runtime orders the pairs by an object's identity hash code, and
// galop by the configurations (see PredAndTest.java).
grammar PredAnd;

@lexer::members {
/** unused is code that is not Go, as the grammars left out for the Go target have. */
boolean unused;
}

@parser::members {
/** trace is the predicates evaluated, in order. */
public final List<String> trace = new ArrayList<>();

/** failAt is the number of predicates evaluated before one throws. */
public int failAt = -1;

boolean is(int n, boolean holds) {
  if (trace.size() == failAt) {
    throw new IllegalStateException("predicate");
  }
  trace.add("p" + n);
  return holds;
}
}

// The action keeps the parser from walking in SLL mode first, which evaluates
// predicates again.
prog : ( X x | Y y )+ EOF {trace.add("end");} ;
x : ( p1 p2 A | p3 p4 A | p5 p6 A | p5 p6 B | p3 p4 B | p1 p2 B ) C D | ( A | B ) C D ;
y : ( p5 p6 A | p3 p4 A | p1 p2 A | p1 p2 B | p3 p4 B | p5 p6 B ) C D | ( A | B ) C D ;
p1 : {is(1, true)}? ;
p2 : {is(2, false)}? ;
p3 : {is(3, true)}? ;
p4 : {is(4, false)}? ;
p5 : {is(5, true)}? ;
p6 : {is(6, false)}? ;
A : 'a' ;
B : 'b' ;
C : 'c' ;
D : 'd' ;
X : 'x' ;
Y : 'y' ;
WS : ' '+ -> skip ;
