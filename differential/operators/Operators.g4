// Operators of a left-recursive rule that start with the same rule, or with the
// same token, and have different precedence. ANTLR's precedence filter knows one
// context of a state, that of the last operator that reaches it, so where two reach
// one (`e cmp e | e cmp ANY ID`), a configuration that leaves the loop can stay, and
// decides what an unfinished operator is reported as, and recovered to (see
// "Left recursion" in docs/DESIGN.md).
//
// Each rule e1 to e8 is a grammar of its own, chosen by the first token: prog has
// it end with EOF, and part does not.
grammar Operators;

prog : one EOF ;
part : one ;
one : '1' e1 | '2' e2 | '3' e3 | '4' e4 | '5' e5 | '6' e6 | '7' e7 | '8' e8 ;

// One operator that is a rule.
e1 : e1 cmp e1 | ID ;
// Two that start with the same rule.
e2 : e2 cmp e2 | e2 cmp ANY ID | ID ;
// With one of lower precedence between.
e3 : e3 cmp e3 | e3 cmp ANY ID | e3 AND e3 | ID ;
// The same with tokens.
e4 : e4 LT e4 | e4 (LT | LT LT) ANY ID | ID ;
// The rule as one alternative of a block.
e5 : e5 cmp e5 | e5 (cmp | LT LT) ANY ID | ID ;
e6 : e6 cmp e6 | e6 (cmp | LT LT) ANY ID | e6 AND e6 | ID ;
// A rule and its token.
e7 : e7 cmp e7 | e7 LT ANY ID | ID | '[' e7 ']' ;
// Operands and operators of several tokens.
e8 : e8 comp e8 | e8 (comp | other) any id | e8 AND e8 | operand ;

cmp : LT ;
comp : LT | AND LT ;
other : ANY '[' comp ']' ;
any : ANY | ID ANY ;
id : ID ;
operand : ID | operand '[' e8 ']' | '[' e8 (AND e8)* ']' ;

LT : '<' ;
AND : 'and' ;
ANY : 'any' ;
ID : [a-z] ;
WS : [ \n]+ -> skip ;
