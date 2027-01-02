// For OverflowTest.java: a stack overflow while prediction makes what it keeps
// for later parses.
grammar Overflow;

// Fallback.g4's e0 (see //differential/reuse) as a rule of operators: some of its
// decisions have states that ANTLR takes for one, and a start state for each
// precedence the rule is called with. Through deep these take a deep closure to
// build, which a stack can run out in.
e0 : e0 MUL e0 | e0 ADD e0 | C+ e2 | (e1 (e1 C* e2 )+ B | e1?? (e1 A* | A? e1 e2+ | e2?? e2 )* ) (C?? (C B+ C?? | ) | B ) e2?? | e0 B e1 ;
e1 : B+ | deep D ;
e2 : A A (A e2? A? (e1 e1 e1* | e1 ) | C C ) ;

// The same without the deep part, which loads the parser's classes.
w0 : w0 MUL w0 | w0 ADD w0 | C+ w2 | (w1 (w1 C* w2 )+ B | w1?? (w1 A* | A? w1 w2+ | w2?? w2 )* ) (C?? (C B+ C?? | ) | B ) w2?? | w0 B w1 ;
w1 : B+ ;
w2 : A A (A w2? A? (w1 w1 w1* | w1 ) | C C ) ;

deep : deep1 ;
deep1 : deep2 ;
deep2 : deep3 ;
deep3 : deep4 ;
deep4 : deep5 ;
deep5 : deep6 ;
deep6 : deep7 ;
deep7 : deep8 ;
deep8 : deep9 ;
deep9 : deep10 ;
deep10 : deep11 ;
deep11 : deep12 ;
deep12 : deep13 ;
deep13 : deep14 ;
deep14 : deep15 ;
deep15 : deep16 ;
deep16 : deep17 ;
deep17 : deep18 ;
deep18 : deep19 ;
deep19 : deep20 ;
deep20 : deep21 ;
deep21 : deep22 ;
deep22 : deep23 ;
deep23 : deep24 ;
deep24 : deep25 ;
deep25 : deep26 ;
deep26 : deep27 ;
deep27 : deep28 ;
deep28 : deep29 ;
deep29 : deep30 ;
deep30 : deep31 ;
deep31 : deep32 ;
deep32 : deep33 ;
deep33 : deep34 ;
deep34 : deep35 ;
deep35 : deep36 ;
deep36 : deep37 ;
deep37 : deep38 ;
deep38 : deep39 ;
deep39 : deep40 ;
deep40 : X X ;

A : 'a' ;
B : 'b' ;
C : 'c' ;
D : 'd' ;
X : 'x' ;
ADD : '+' ;
MUL : '*' ;
