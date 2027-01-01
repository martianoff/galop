// Predicates that prediction evaluates together, as the operands of one OR, met in
// two orders: after A, p1 to p6, and after B, p6 to p1. Both tokens lead to the
// same configurations, in another order. ANTLR keeps that order apart, and where
// operands share a bucket of its hash set, their evaluation shows it. So galop
// must not take the order over from the input it parsed first: x and y are the
// same rule, which the programs reach after A and after B first.
grammar RsPredOrder;

@parser::structmembers {
    // trace is the predicates evaluated, in order.
    pub trace: Vec<String>,
    // panic_at is the number of predicates evaluated before one panics.
    pub panic_at: Option<usize>,
}

@parser::members {
impl<'a> Parser<'a> {
    fn no(&mut self, n: u8) -> bool {
        if self.panic_at == Some(self.trace.len()) {
            std::panic::resume_unwind(Box::new("predicate"));
        }
        self.trace.push(format!("p{n}"));
        false
    }
}
}

// The action keeps the parser from walking in SLL mode first, which evaluates
// predicates again.
prog : ( X x | Y y )+ EOF { self.trace.push(String::from("end")); } ;
x : ( p1 A | p2 A | p3 A | p4 A | p5 A | p6 A | p6 B | p5 B | p4 B | p3 B | p2 B | p1 B ) C D | ( A | B ) C D ;
y : ( p1 A | p2 A | p3 A | p4 A | p5 A | p6 A | p6 B | p5 B | p4 B | p3 B | p2 B | p1 B ) C D | ( A | B ) C D ;
p1 : {self.no(1)}? ;
p2 : {self.no(2)}? ;
p3 : {self.no(3)}? ;
p4 : {self.no(4)}? ;
p5 : {self.no(5)}? ;
p6 : {self.no(6)}? ;
A : 'a' ;
B : 'b' ;
C : 'c' ;
D : 'd' ;
X : 'x' ;
Y : 'y' ;
WS : ' '+ -> skip ;
