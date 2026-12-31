// Parser rules of single tokens, which ANTLR's tool matches as one set (its
// BlockSetTransformer) and so does galop: of tokens, literals, a token listed
// twice, EOF, and with an alternative's option. lab looks like one and is not,
// since its alternatives are labeled. The tests' mutants fail the set matches
// first, last and inside loops.
grammar RuleSets;
prog : stat* end ;
stat
    : 'let' name '=' value (',' value)* ';'
    | type name ';'
    | op=binop value ';'
    | dup name? ';'
    | 'opt' word? ';'
    | '(' (name | word)+ ')' ';'
    | lab ';'
    ;
name : ID | 'let' | 'opt' | 'int' ;
word : ID | 'yes' ;
value : INT | ID | 'yes' | 'no' ;
type : 'int' | 'str' | <assoc=right> 'bool' ;
binop : '+' | '-' | '*' ;
dup : 'dup' | 'dup' ;
lab : 'a' # la | 'b' # lb ;
end : EOF | '.' ;

ID : [c-z]+ ;
INT : [0-9]+ ;
WS : [ \t\r\n]+ -> skip ;
