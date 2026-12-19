// A grammar written for a case-insensitive input stream: its keywords and
// names are upper case, and the input is read through a stream whose LA
// upper-cases each character (ANTLR's documented CaseChangingStream), as
// cloudevents' CESQL is read. Token texts keep the input's own case. HEX's
// lower-case digits can only match through a stream that lower-cases.
grammar Caseless;

prog : stmt* EOF ;
stmt : SELECT expr (FROM ID)? (WHERE expr)? ';' ;
expr
    : NOT expr
    | expr ('=' | '<>' | LIKE) expr
    | expr AND expr
    | expr OR expr
    | '(' expr ')'
    | ID
    | STRING
    | NUMBER
    | HEX
    | TRUE
    | FALSE
    ;

SELECT : 'SELECT' ;
FROM : 'FROM' ;
WHERE : 'WHERE' ;
AND : 'AND' ;
OR : 'OR' ;
NOT : 'NOT' ;
LIKE : 'LIKE' ;
TRUE : 'TRUE' ;
FALSE : 'FALSE' ;
HEX : '0x' [0-9a-f]+ ;
ID : [A-Z_] [A-Z_0-9]* ;
STRING : '\'' ~'\''* '\'' ;
NUMBER : [0-9]+ ;
WS : [ \t\r\n]+ -> channel(HIDDEN) ;
