// A test grammar for the state a sync of ANTLR's Java runtime notes (see
// Expected.g4) where a token is deleted before a loop. Before the first
// iteration of a `+` loop over several alternatives, the generated code syncs
// twice, for the loop and for the block. After the first deletes a token, the
// second forgets the noted state, so in `row f loc ( x , y ;` the mismatched
// ',' is reported as "expecting {';', 'b', ID}", what loc's loop expects, and
// not with what e's loop expected before. A `*` loop syncs twice as well; a `+`
// loop over one alternative syncs once and keeps the noted state.
// PlusLoops.samples holds its inputs.
grammar PlusLoops;

prog : stmt* EOF ;

stmt
    : 'row' e ';'
    | 'loc' loc ';'
    | 'one' one ';'
    | 'star' star ';'
    | '(' ',' ')'
    ;

loc : (ID ID? | B)+ ;
one : (ID B?)+ ;
star : (ID ID? | B)* ;
e : e 'in' ID | ID ;

B : 'b' ;
ID : [a-z]+ ;
WS : [ \t\r\n]+ -> skip ;
