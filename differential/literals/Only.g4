// A test grammar for the vocabulary of a combined grammar's lexer: ANTLR's
// lexer knows only the token types its lexer rules and implicit literals
// define, not those only the parser does: a `tokens {}` name (DECL), a
// fragment rule a parser rule uses (FRAG) and a token nothing defines
// (UNDEF). literals_test.go checks galop's Go lexer against ANTLR's.
grammar Only;

tokens { DECL }

vocab : 'k' ID FRAG UNDEF DECL EOF ;

ID : [a-z]+ ;
fragment FRAG : [0-9] ;
WS : ' ' -> skip ;
