// A decision that full-context prediction settles only after reading a whole
// block, as in graphql-java's Graphql.g4: after `type t`, a '{' starts either
// the type's fields or a query that follows the type, and a field
// `f : g (a : 1)` is also a query's selection, so prediction reads to the
// block's end. document doesn't end with EOF, so the parser predicts it with
// full context at every type, and blocks with fields in other orders are
// other token sequences: a cache that kept an automaton state per sequence
// read grew with every new block. The test programs (fullcache tests of each
// target's differential harness) parse thousands of such blocks and check
// that the memory the parser keeps does not grow with them.
grammar FullCache;

document : definition+ ;
definition : typeDef | query ;
typeDef : 'type' NAME fields? ;
fields : '{' field* '}' ;
field : NAME ':' NAME args? ;
args : '(' arg+ ')' ;
arg : NAME ':' value ;
query : '{' selection* '}' ;
selection : (NAME ':')? NAME args? ;
value : NAME | INT ;

NAME : [a-z]+ ;
INT : [0-9]+ ;
WS : [ \t\r\n]+ -> skip ;
