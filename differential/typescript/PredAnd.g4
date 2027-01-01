// Conjunctions of predicates as the operands of one OR, met in two orders: in x
// p1&&p2, p3&&p4 and p5&&p6 after A and the other way round after B, and in y
// the reverse. In each pair the first holds and the second fails. So the trace
// shows the order of the pairs and the order within one, and none may depend on
// what the process parsed before.
//
// ANTLR's JavaScript runtime seeds the order of the pairs at random in each
// process, and galop takes the configurations' (see pred_and_test.mjs).
grammar PredAnd;

@header {
/** trace is the predicates evaluated, in order. */
export const trace: string[] = [];
}

@parser::members {
  is(n: number, holds: boolean): boolean {
    trace.push("p" + n);
    return holds;
  }
}

// The action keeps the parser from walking in SLL mode first, which evaluates
// predicates again.
prog : ( X x | Y y )+ EOF {trace.push("end");} ;
x : ( p1 p2 A | p3 p4 A | p5 p6 A | p5 p6 B | p3 p4 B | p1 p2 B ) C D | ( A | B ) C D ;
y : ( p5 p6 A | p3 p4 A | p1 p2 A | p1 p2 B | p3 p4 B | p5 p6 B ) C D | ( A | B ) C D ;
p1 : {this.is(1, true)}? ;
p2 : {this.is(2, false)}? ;
p3 : {this.is(3, true)}? ;
p4 : {this.is(4, false)}? ;
p5 : {this.is(5, true)}? ;
p6 : {this.is(6, false)}? ;
A : 'a' ;
B : 'b' ;
C : 'c' ;
D : 'd' ;
X : 'x' ;
Y : 'y' ;
WS : ' '+ -> skip ;
