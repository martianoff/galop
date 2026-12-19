// An entry rule without EOF whose ends are subrules the parse may leave on any
// token: an optional block, a closure, a positive closure, blocks and nested
// subrules, and a called rule that ends in one. ANTLR's parse leaves the
// subrule on a token none of its alternatives takes and stops there, with
// no error, even where EOF is all that could follow the rule: "a b ," and
// "d" followed by another sentence parse. Two decisions need more than one
// token (j's and k's), so their exits are predicted at runtime.
grammar Stops;

prog
    : 'a' ID*
    | 'b' ID?
    | 'c' (ID | NUM)+
    | 'd' (ID (',' ID)*)?
    | 'e' item
    | 'f' (ID NUM? | '(' prog ')')*
    | 'g' (ID | NUM ID?)? ('.' item)*
    | 'h' prog?
    | 'j' (ID ID ',' | ID ID ';')*
    | 'k' item (ID ID ',' | ID ';')?
    ;

item : ID ('.' ID)* ;

ID : [a-z]+ ;
NUM : [0-9]+ ;
WS : [ \t\r\n]+ -> skip ;
