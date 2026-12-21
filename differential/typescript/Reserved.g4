// A test grammar whose rules are named like JavaScript reserved words and
// collected by list labels: ANTLR's TypeScript target escapes the rules'
// names (type_, delete_) and the fields its code stores a list label's
// element in first (_type_, _delete_).
grammar Reserved;

prog : (xs+=type | ys+=delete)* EOF ;
type : ID | '[' ts+=type (',' ts+=type)* ']' ;
delete : 'del' ID ;

ID : [a-z]+ ;
WS : [ \t\n]+ -> skip ;
