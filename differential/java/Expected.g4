// A test grammar for the expected tokens of ANTLR's Java runtime: a sync
// that passes because e can end notes its state, and a mismatched token
// later reports what that state expects (docs/DESIGN.md, "The Java target"):
// `a b` is "mismatched input 'b' expecting {';', '+'}" in Java, "expecting
// ';'" in JavaScript. Expected.samples holds its inputs.
grammar Expected;

s : e ';' ;
e : ID ('+' ID)* ;

ID : [a-z]+ ;
WS : [ \t\n]+ -> skip ;
