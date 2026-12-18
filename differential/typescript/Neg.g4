// A test grammar with `~` sets that ANTLR's JavaScript runtime gets wrong:
// ~(';' | 'x') excludes the token types 1 and 2, a run that starts at type 1,
// and the runtime's IntervalSet.removeRange then drops the whole complement
// (see parser_test.mjs, --negated-sets).
grammar Neg;

prog : stat* EOF ;
stat : ~(';' | 'x')+ '!' | ';' | 'x' ID ( ',' ~(';' | 'x' | '!')* )? ';' ;

ID : [a-z]+ ;
INT : [0-9]+ ;
WS : [ \t\n]+ -> skip ;
