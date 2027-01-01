// Entry rules without EOF where ANTLR's prediction finds no viable alternative
// and falls back on one that left the decision's rule on the way. Which one did
// depends on the prediction states ANTLR built earlier in the parse, and must
// not depend on earlier parses. Each block is a random grammar of its own, the
// smallest found where galop's answers once did (see fallback_answers.txt).
grammar Fallback;

dtop : (d0 A)* d0 EOF ;
dent : d0 EOF ;
d0 : d0 A | ((A d1* C? | B )+ (B+ | B )* C )* | | (d1? C+ ) B? ((B C ) d1 d1* | (d1? | d1 d1+ d1? | A C )? d1?? d1+ | (A?? d1+ | C+ | A C* d1* ) d1 ) ;
d1 : C?? A ;

etop : (e0 A)* e0 EOF ;
eent : e0 EOF ;
e0 : C+ e2 | (e1 (e1 C* e2 )+ B | e1?? (e1 A* | A? e1 e2+ | e2?? e2 )* ) (C?? (C B+ C?? | ) | B ) e2?? | e0 B e1 ;
e1 : B+ ;
e2 : (A ) A ((A e2? A? ) (e1 e1 e1* | e1 ) ) | (C C ) ;

ftop : f0 EOF ;
f0 : A (f1?? | A* f0 | B+ f0 ) | B+ ;
f1 : (A f1?? f1 | A | (B* f0 )? ) B+ ;

gtop : (g0 A)* g0 EOF ;
gent : g0 EOF ;
g0 : g1 (g2 (A ) g1 ) | A* ( | g1 B ( | B | ) | g1? g2 ) ;
g1 : B g2 g1* ;
g2 : g1+ | C (g2 | (g1* g1 g1* | C+ g2?? ) (g2 ) )? A ;

htop : (h0 A)* h0 EOF ;
hent : h0 EOF ;
h0 : h1 B | h1 | h2 ;
h1 : B h3?? | B ;
h2 : A+ A ;
h3 : (h2 (B h3+ | A A B ) (A B | A A* A+ | ) | (B? B+ A | h1 h3 ) (A?? h2* )? A )?? B+ ;

// Not one of them: operators of several precedences, for what the check of a
// fallback scans.
itop : i EOF ;
i : i A i | i B i | i C | D ;

A : 'a' ;
B : 'b' ;
C : 'c' ;
D : 'd' ;
W : [ \r\n]+ -> skip ;
