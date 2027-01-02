// A program may call a parser's rule methods more than once. In ANTLR's parsers
// the error strategy then goes on in the state the call before left it in: see
// calls_test.go, and the tests of this grammar in ../java, ../python and
// ../typescript.
grammar Calls;

stat : A list C | '(' stat ')' | B+ C ;
list : (A | B B)* ;

A : 'a' ;
B : 'b' ;
C : 'c' ;
WS : [ \r\n]+ -> skip ;
