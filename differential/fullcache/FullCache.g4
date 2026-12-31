// A decision that full-context prediction settles only after reading a whole
// block, as in graphql-java's Graphql.g4: after `type t`, a '{' starts either
// the type's fields or a query that follows the type, and a field
// `f : g (a : 1)` is also a query's selection, so prediction reads to the
// block's end. document doesn't end with EOF, and the test programs end with
// a ')' it leaves unread, so an SLL pass does not settle them and the parser
// predicts with full context at every type. Blocks with fields in other
// orders are other token sequences: a cache that kept an automaton state per
// sequence read grew with every new block. The test programs (fullcache tests
// of each target's differential harness) parse thousands of such blocks and
// check that the memory the parser keeps does not grow with them.
//
// shape is the same decision with a working set of its own: box? conflicts
// with the box that may follow a shape, item's many alternatives give each
// state over a hundred configurations, and each depth of boxes, under each
// depth of groups the shape is in (a call stack each), is another state. The
// tests parse the same programs again and check that prediction then only
// follows edges it has cached: a cache too small for them starts over on
// every pass, and computes them all again, as galop 1.0.1's did on
// Hibernate's HqlParser.g4.
grammar FullCache;

document : definition+ ;
definition : typeDef | query | group | shape | box ;
typeDef : 'type' NAME fields? ;
fields : '{' field* '}' ;
field : NAME ':' NAME args? ;
args : '(' arg+ ')' ;
arg : NAME ':' value ;
query : '{' selection* '}' ;
selection : (NAME ':')? NAME args? ;
group : '[' definition+ ']' ;
shape : 'shape' NAME box? ;
box : '<' item* '>' ;
item
    : box
    | 'A' INT | 'B' INT | 'C' INT | 'D' INT | 'E' INT | 'F' INT
    | 'G' INT | 'H' INT | 'I' INT | 'J' INT | 'K' INT | 'L' INT
    | 'M' INT | 'N' INT | 'O' INT | 'P' INT | 'Q' INT | 'R' INT
    | 'S' INT | 'T' INT | 'U' INT | 'V' INT | 'W' INT | 'X' INT
    | 'Y' INT | 'Z' INT | 'AA' INT | 'AB' INT | 'AC' INT | 'AD' INT
    | 'AE' INT | 'AF' INT | 'AG' INT | 'AH' INT | 'AI' INT | 'AJ' INT
    | 'AK' INT | 'AL' INT | 'AM' INT | 'AN' INT | 'AO' INT | 'AP' INT
    | 'AQ' INT | 'AR' INT | 'AS' INT | 'AT' INT | 'AU' INT | 'AV' INT
    | 'AW' INT | 'AX' INT | 'AY' INT | 'AZ' INT
    ;
value : NAME | INT ;

NAME : [a-z]+ ;
INT : [0-9]+ ;
WS : [ \t\r\n]+ -> skip ;
