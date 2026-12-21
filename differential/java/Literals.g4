// A test grammar for literal names with escapes: ANTLR's Java target keeps a
// literal's escapes in its literal name (`'\n'` is a backslash and an n),
// which the vocabulary and the "expecting" of an error show.
grammar Literals;

s : (item ';')* EOF ;
item : '\n' | '\t' | '\\' | '\'' | '"' | '\u00e9' | ID ;

ID : [a-z]+ ;
WS : ' '+ -> skip ;
