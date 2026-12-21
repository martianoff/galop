// Flow is a small dataflow language written for galop's tests, shaped like
// the languages that made galop parse grammars with semantic predicates fast:
// a predicate on every flow node and call (whether a name touches the '('
// after it), items with no separator between them, and alternatives that
// match the same input, which ANTLR's prediction settles with full context
// on most statements. Its predicates call Go code (see touches.go).
grammar Flow;

program
    : item* EOF
    ;

item
    : FUNC ID LPAREN params? RPAREN type? block
    | stage
    | flow
    | decl
    | assign
    | INLINE target
    ;

stage
    : STAGE ID? body
    ;

body
    : LBRACE (entry (COMMA? entry)* COMMA?)? RBRACE
    ;

entry
    : stage
    | decl
    | assign
    | flow
    | INLINE target
    | call
    | expr
    ;

target
    : stage
    | call
    | {!p.Touches()}? name
    ;

flow
    : (table | node) (op (table | node))+
    ;

op
    : ARROW
    | WHEN
    ;

table
    : LBRACE route (COMMA route)* COMMA? RBRACE
    ;

route
    : (ID | TRUE | FALSE) COLON node (op node)*
    ;

node
    : {!p.Touches()}? name
    | call path?
    | expr
    | stage
    | INLINE target
    | NEXT
    ;

name
    : ID
    | ID (DOT ID)+
    ;

path
    : (DOT ID)+
    ;

call
    : {p.Touches()}? name LPAREN args? RPAREN
    ;

args
    : arg (COMMA arg)* COMMA?
    ;

arg
    : ID ASSIGN expr
    | expr
    ;

params
    : param (COMMA param)* COMMA?
    ;

param
    : ID type (ASSIGN literal)?
    ;

decl
    : ID DECLARE expr
    | ID type DECLARE expr
    | ID KEEP expr
    ;

assign
    : name (ASSIGN | ADD_ASSIGN | SUB_ASSIGN) expr
    | ID LBRACKET expr RBRACKET ASSIGN expr
    ;

block
    : LBRACE stmt* RBRACE
    ;

stmt
    : decl
    | assign
    | IF expr block (ELSE IF expr block)* (ELSE block)?
    | RETURN expr?
    | expr
    ;

type
    : F64
    | I64
    | STR
    | BOOL
    | CHAN type
    ;

expr
    : conj (OR conj)*
    ;

conj
    : cmp (AND cmp)*
    ;

cmp
    : sum ((EQ | NE | LT | GT | LE | GE) sum)*
    ;

sum
    : prod ((PLUS | MINUS) prod)*
    ;

prod
    : unary ((STAR | SLASH | PERCENT) unary)*
    ;

unary
    : MINUS unary
    | NOT unary
    | postfix
    ;

postfix
    : primary (LBRACKET expr RBRACKET)*
    ;

primary
    : literal
    | call
    | name
    | LPAREN expr RPAREN
    | LBRACKET (expr (COMMA expr)* COMMA?)? RBRACKET
    ;

literal
    : number
    | STRING
    | TRUE
    | FALSE
    ;

// A unit follows its number with nothing between: 2s, 10hz.
number
    : (INT | FLOAT) ({p.Adjacent()}? ID)?
    ;

FUNC : 'func' ;
STAGE : 'stage' ;
INLINE : 'inline' ;
NEXT : 'next' ;
IF : 'if' ;
ELSE : 'else' ;
RETURN : 'return' ;
TRUE : 'true' ;
FALSE : 'false' ;
F64 : 'f64' ;
I64 : 'i64' ;
STR : 'str' ;
BOOL : 'bool' ;
CHAN : 'chan' ;

ARROW : '->' ;
WHEN : '=>' ;
DECLARE : ':=' ;
KEEP : '$=' ;
ADD_ASSIGN : '+=' ;
SUB_ASSIGN : '-=' ;
EQ : '==' ;
NE : '!=' ;
LE : '<=' ;
GE : '>=' ;
OR : '||' ;
AND : '&&' ;
ASSIGN : '=' ;
LT : '<' ;
GT : '>' ;
PLUS : '+' ;
MINUS : '-' ;
STAR : '*' ;
SLASH : '/' ;
PERCENT : '%' ;
NOT : '!' ;
LPAREN : '(' ;
RPAREN : ')' ;
LBRACE : '{' ;
RBRACE : '}' ;
LBRACKET : '[' ;
RBRACKET : ']' ;
COMMA : ',' ;
COLON : ':' ;
DOT : '.' ;

ID : [a-zA-Z_] [a-zA-Z_0-9]* ;
FLOAT : [0-9]+ '.' [0-9]+ ;
INT : [0-9]+ ;
STRING : '"' (~["\\\r\n] | '\\' .)* '"' ;

COMMENT : '//' ~[\r\n]* -> skip ;
WS : [ \t\r\n]+ -> skip ;
