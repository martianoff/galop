// An entry rule, stat, that does not end with EOF and whose decisions meet
// SLL conflicts. galop parses it in SLL mode first, and again in LL mode where
// that pass met a conflict and did not read the whole input: see "Entry rules
// that do not end with EOF" in docs/DESIGN.md.
grammar Prefix;

file : stat (';' stat)* EOF ;
guarded : stat body ;
stat : e | name | PICK some INT | TAKE some ;

// Both of e's CASE alternatives go on together to their END, so the conflict
// lasts as long as the construct, at every level of nested ones: full-context
// prediction at each reads all the levels inside it again. Cypher's simple and
// extended CASE expressions are of this shape.
e : simple | extended | INT ;
simple : CASE e END ;
extended : CASE e (ELSE e)? END ;

// SLL takes the first alternative, no body, which ends stat early; LL takes
// the body, which ends it further on.
name : ID body?? ;
body : '{' '}' ;

// SLL gives some both INTs; after PICK only LL leaves one.
some : INT INT? ;

// An entry rule that can call itself: galop parses it in LL mode alone. On
// OPEN OPEN LEAF LEAF LEAF ANTLR's LL parse gives one tree in a fresh process
// and another once its DFA is warm.
again : (LEAF | twice twice)?? twice?? LEAF | ;
twice : OPEN again ;

CASE : 'CASE' ;
ELSE : 'ELSE' ;
END : 'END' ;
PICK : 'PICK' ;
TAKE : 'TAKE' ;
OPEN : 'OPEN' ;
LEAF : 'LEAF' ;
ID : [a-z]+ ;
INT : [0-9]+ ;
WS : [ \t\r\n]+ -> skip ;
