grammar Stacks;

// A guard for the generation time of grammars shaped like HyperTalk's:
// an expression of many precedence levels, factors that start with chunks,
// and chunks that hold whole expressions (`u3 expr 'to' expr 'of'`) and
// follow each other (`chunk chunk`). Lookahead of three tokens rarely
// settles a decision here, and the closures meet each rule under a great
// many call stacks. The twenty units only make that number large.

script  : (stmt? NL)* EOF ;
stmt    : 'put' expr ('into' | 'after' | 'before') expr
        | 'get' expr
        | 'go' 'to'? expr
        | 'if' expr 'then' stmt ('else' stmt)?
        | 'repeat' 'with' ID '=' expr 'to' expr
        | ID expr (',' expr)*
        ;
expr    : factor
        | 'not' expr
        | '-' expr
        | expr '^' expr
        | expr ('*' | '/' | 'mod' | 'div') expr
        | expr ('+' | '-') expr
        | expr ('&' | '&&') expr
        | expr ('<' | '>' | '<=' | '>=') expr
        | expr ('=' | 'is' | 'is' 'not' | '<>') expr
        | expr ('is' 'in' | 'contains' | 'is' 'not' 'in') expr
        | expr 'and' expr
        | expr 'or' expr
        ;
factor  : atom
        | '-' atom
        | '(' expr ')'
        | ID '(' (expr (',' expr)*)? ')'
        | 'the' ID ('of' factor)?
        | chunk factor
        ;
chunk   : chunk chunk
        | ordinal 'u0' 'of'
        | 'u0' expr 'to' expr 'of'
        | 'u0' expr 'of'
        | ordinal 'u1' 'of'
        | 'u1' expr 'to' expr 'of'
        | 'u1' expr 'of'
        | ordinal 'u2' 'of'
        | 'u2' expr 'to' expr 'of'
        | 'u2' expr 'of'
        | ordinal 'u3' 'of'
        | 'u3' expr 'to' expr 'of'
        | 'u3' expr 'of'
        | ordinal 'u4' 'of'
        | 'u4' expr 'to' expr 'of'
        | 'u4' expr 'of'
        | ordinal 'u5' 'of'
        | 'u5' expr 'to' expr 'of'
        | 'u5' expr 'of'
        | ordinal 'u6' 'of'
        | 'u6' expr 'to' expr 'of'
        | 'u6' expr 'of'
        | ordinal 'u7' 'of'
        | 'u7' expr 'to' expr 'of'
        | 'u7' expr 'of'
        | ordinal 'u8' 'of'
        | 'u8' expr 'to' expr 'of'
        | 'u8' expr 'of'
        | ordinal 'u9' 'of'
        | 'u9' expr 'to' expr 'of'
        | 'u9' expr 'of'
        | ordinal 'u10' 'of'
        | 'u10' expr 'to' expr 'of'
        | 'u10' expr 'of'
        | ordinal 'u11' 'of'
        | 'u11' expr 'to' expr 'of'
        | 'u11' expr 'of'
        | ordinal 'u12' 'of'
        | 'u12' expr 'to' expr 'of'
        | 'u12' expr 'of'
        | ordinal 'u13' 'of'
        | 'u13' expr 'to' expr 'of'
        | 'u13' expr 'of'
        | ordinal 'u14' 'of'
        | 'u14' expr 'to' expr 'of'
        | 'u14' expr 'of'
        | ordinal 'u15' 'of'
        | 'u15' expr 'to' expr 'of'
        | 'u15' expr 'of'
        | ordinal 'u16' 'of'
        | 'u16' expr 'to' expr 'of'
        | 'u16' expr 'of'
        | ordinal 'u17' 'of'
        | 'u17' expr 'to' expr 'of'
        | 'u17' expr 'of'
        | ordinal 'u18' 'of'
        | 'u18' expr 'to' expr 'of'
        | 'u18' expr 'of'
        | ordinal 'u19' 'of'
        | 'u19' expr 'to' expr 'of'
        | 'u19' expr 'of'
        ;
ordinal : 'the'? ('first' | 'second' | 'last' | 'middle' | 'any') ;
atom    : ID | NUM | STR ;

ID  : [a-z]+ ;
NUM : [0-9]+ ;
STR : '"' ~'"'* '"' ;
NL  : '\n' ;
WS  : [ \t]+ -> skip ;
