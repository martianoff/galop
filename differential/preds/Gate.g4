// Gate.g4: semantic predicates for galop's native flavor, which runs
// predicates as plain Go in the generated package: they read Gate and call
// Closed and Small, which the packages the test builds define. Gate is set
// before each parse, and no predicate has side effects. The rules' names
// differ from Preds.g4's, whose ANTLR parser shares a package with this one's.
grammar Gate;

gate : gstmt* EOF ;

gstmt
    : {Gate}? ID '+' ID ';'
    | ID ID ';'
    | 'kw' {Closed()}? ID ';'
    | 'kw' ID ID ';'
    | 'n' INT {Small()}?<fail='too\tsmall \u00e9'> ';'
    | 'e' gexpr ';'
    | 'c' gcc ';'
    | 'd' gcc 'e' ';'
    | ('w' {Gate}? ID)+ ';'
    ;

// gcc's decision is an SLL conflict that full-context prediction settles.
gcc : {Gate}? ID | ID 'e' ;

gexpr
    : gexpr {Gate}? '+' gexpr
    | gexpr '*' gexpr
    | {!Gate}? ID
    | ID
    | INT
    ;

ID : [a-z]+ ;
INT : [0-9]+ ;
WS : [ \t\r\n]+ -> skip ;
