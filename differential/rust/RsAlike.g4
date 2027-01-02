// Rules that ANTLR tells apart by underscores and case alone, as PostgreSQL's
// grammar has them (target_list and target_list_), which one name in Rust would
// be (see "The Rust parser" in docs/DESIGN.md): next to each other in a node, once
// and more than once, labeled, under labels, and with a labeled alternative of the
// same name.
grammar RsAlike;

prog : stmt* EOF ;

stmt : SELECT target_list_ from_clause_ ';'              # selectStmt
     | SELECT '(' target_list ')' targetList ';'         # targets
     | WITH (with_item_ | with_item)+ with_item ';'      # withItem
     | first=from_clause rest+=from_clause_ fromClause ';' # fromClauses
     ;

target_list_ : target_list | ;
target_list : ID (',' ID)* ;
targetList : '[' target_list_ ']' # target__list
           | '{' targetList '}'   # target_LIST
           ;

from_clause_ : from_clause | ;
fromClause : FROM FROM ID # one
           | FROM ID ID   # two
           ;
from_clause : FROM ID ;

with_item_ : ID '=' ID ;
with_item : ID ;

SELECT : 'select' ;
FROM : 'from' ;
WITH : 'with' ;
ID : [a-z]+ ;
WS : [ \r\n]+ -> skip ;
