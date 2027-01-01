// Conjunctions of predicates as the operands of one OR, met in two orders: in x
// p1&&p2, p3&&p4 and p5&&p6 after A and the other way round after B, and in y
// the reverse. In each pair the first holds and the second fails. So the trace
// shows the order of the pairs and the order within one, and none may depend on
// what the process parsed before.
//
// ANTLR's Python runtime seeds the order of the pairs at random in each process;
// galop's parser gives the same one there.
grammar PredAnd;

@header {
# trace is the predicates evaluated, in order.
trace = []
}

@parser::members {
def is_(self, n, holds):
    trace.append("p%d" % n)
    return holds
}

// The action keeps the parser from walking in SLL mode first, which evaluates
// predicates again.
prog : ( X x | Y y )+ EOF {trace.append("end")} ;
x : ( p1 p2 A | p3 p4 A | p5 p6 A | p5 p6 B | p3 p4 B | p1 p2 B ) C D | ( A | B ) C D ;
y : ( p5 p6 A | p3 p4 A | p1 p2 A | p1 p2 B | p3 p4 B | p5 p6 B ) C D | ( A | B ) C D ;
p1 : {self.is_(1, True)}? ;
p2 : {self.is_(2, False)}? ;
p3 : {self.is_(3, True)}? ;
p4 : {self.is_(4, False)}? ;
p5 : {self.is_(5, True)}? ;
p6 : {self.is_(6, False)}? ;
A : 'a' ;
B : 'b' ;
C : 'c' ;
D : 'd' ;
X : 'x' ;
Y : 'y' ;
WS : ' '+ -> skip ;
