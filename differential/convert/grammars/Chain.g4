// Expressions as the Java Language Specification writes them, without left
// recursion: a chain of rules, one per precedence level, each calling the
// next, and names that are a type's, an expression's or a package's by where
// they stand, each a rule of its own that calls itself at every dot. A
// statement may start with a type or an expression, `a < b` opens type
// arguments or compares, `(a)` is a cast or a parenthesized expression, and
// `a.b.c(d)` invokes a method on a type, on an expression or on a field. So
// prediction reads far ahead through the whole chain, with configurations
// whose contexts differ only in which rule a name went through, and merges
// them at every token. The entry rule does not end with EOF, so a parse
// predicts as ANTLR's LL mode does, with full-context prediction at every
// SLL conflict. The performance gate parses it (see docs/FUZZ_AND_PERF.md).
grammar Chain;

prog : stat* ;

stat
    : localType declarator (',' declarator)* ';'
    | statementExpression ';'
    | 'if' '(' expr ')' stat ('else' stat)?
    | '{' stat* '}'
    | 'return' expr? ';'
    ;

localType  : unannType | 'var' ;
declarator : identifier ('[' ']')* ('=' init)? ;
init       : expr | '{' (init (',' init)*)? '}' ;

statementExpression
    : assignment
    | ('++' | '--') unary
    | postfix ('++' | '--')
    | methodInvocation
    | primary '.' typeArgs? identifier '(' args? ')'
    | creation
    ;

expr        : lambda | assignmentExpression ;
lambda      : (identifier | '(' (param (',' param)*)? ')') '->' (expr | '{' stat* '}') ;
param       : localType? identifier ;
assignmentExpression : conditional | assignment ;
assignment  : leftHandSide ('=' | '+=' | '-=' | '*=') expr ;
leftHandSide: expressionName | fieldAccess | arrayAccess ;
conditional : orExpr ('?' expr ':' (conditional | lambda))? ;
orExpr      : andExpr ('||' andExpr)* ;
andExpr     : bitOr ('&&' bitOr)* ;
bitOr       : bitXor ('|' bitXor)* ;
bitXor      : bitAnd ('^' bitAnd)* ;
bitAnd      : equality ('&' equality)* ;
equality    : relational (('==' | '!=') relational)* ;
relational  : shift (('<' | '>' | '<=' | '>=') shift | 'instanceof' type)* ;
shift       : additive (('<' '<' | '>' '>' | '>' '>' '>') additive)* ;
additive    : multiplicative (('+' | '-') multiplicative)* ;
multiplicative : unary (('*' | '/' | '%') unary)* ;
unary
    : ('+' | '-' | '++' | '--') unary
    | unaryNotPlusMinus
    ;
unaryNotPlusMinus
    : ('!' | '~') unary
    | cast
    | postfix
    ;
cast
    : '(' primitive ('[' ']')* ')' unary
    | '(' classType ('[' ']')* ('&' classType)* ')' unaryNotPlusMinus
    | '(' classType ('[' ']')* ('&' classType)* ')' lambda
    ;
postfix : (primary | expressionName) ('++' | '--')* ;

primary : primaryHead primarySuffix* ;
primaryHead
    : literal
    | 'this'
    | typeName '.' 'this'
    | '(' expr ')'
    | creation
    | fieldAccess
    | arrayAccess
    | methodInvocation
    | methodReference
    | typeName ('[' ']')* '.' 'class'
    ;
primarySuffix
    : '.' identifier
    | '.' typeArgs? identifier '(' args? ')'
    | '[' expr ']'
    | '::' typeArgs? identifier
    ;
creation : 'new' classType '(' args? ')' | 'new' type ('[' expr ']')+ ('[' ']')* ;
fieldAccess : 'super' '.' identifier | typeName '.' 'super' '.' identifier ;
arrayAccess : expressionName '[' expr ']' ;
methodInvocation
    : methodName '(' args? ')'
    | typeName '.' typeArgs? identifier '(' args? ')'
    | expressionName '.' typeArgs? identifier '(' args? ')'
    | 'super' '.' typeArgs? identifier '(' args? ')'
    ;
methodReference
    : expressionName '::' typeArgs? identifier
    | classType '::' typeArgs? identifier
    | classType '::' 'new'
    ;
args : expr (',' expr)* ;

methodName     : identifier ;
typeName       : packageName ('.' identifier)? ;
packageName    : identifier ('.' packageName)? ;
expressionName : (ambiguousName '.')? identifier ;
ambiguousName  : identifier ('.' ambiguousName)? ;
identifier     : ID | 'record' | 'yield' ;

type      : (primitive | classOrInterfaceType) ('[' ']')* ;
unannType : (primitive | unannClassType) ('[' ']')* ;
classType
    : identifier typeArgs?
    | packageName '.' identifier typeArgs?
    | classOrInterfaceType '.' identifier typeArgs?
    ;
unannClassType
    : identifier typeArgs?
    | packageName '.' identifier typeArgs?
    | unannClassOrInterfaceType '.' identifier typeArgs?
    ;
classOrInterfaceType : (packageName '.')? identifier typeArgs? coit? ;
unannClassOrInterfaceType : (packageName '.')? identifier typeArgs? coit? ;
coit : '.' identifier typeArgs? coit? ;
typeArgs  : '<' (typeArg (',' typeArg)*)? '>' ;
typeArg   : type | '?' (('extends' | 'super') type)? ;
primitive : 'int' | 'long' | 'boolean' | 'double' | 'char' ;

literal : INT | STRING | 'true' | 'false' | 'null' ;

ID     : [a-zA-Z_] [a-zA-Z_0-9]* ;
INT    : [0-9]+ ;
STRING : '"' ~["\r\n]* '"' ;
WS     : [ \t\r\n]+ -> skip ;
