// A test grammar whose tokens are named like the classes galop's Java
// classes use (lexgen.JavaReserved), which get a trailing underscore, and
// whose rules are named like the members of galop's Node, whose getters do.
grammar Globals;

prog : item* EOF ;
item : List | Arrays | Set | Math | Integer | HashMap | BitSet | Tree | Node | Terminal | ParseError | Recovered | parent | childCount | start | index | alt | '(' item* ')' ;
parent : 'parent' item? ;
childCount : 'children' item* ';' ;
start : 'start' ;
index : 'index' ;
alt : 'alt' ;

List : 'list' ;
Arrays : 'arrays' ;
Set : 'set' ;
Math : 'math' ;
Integer : 'integer' ;
HashMap : 'hashmap' ;
BitSet : 'bitset' ;
Tree : 'tree' ;
Node : 'node' ;
Terminal : 'terminal' ;
ParseError : 'parseerror' ;
Recovered : 'recovered' ;
WS : [ \t\n]+ -> skip ;
