// When lexer actions run against parser actions, for galop's native flavor
// against ANTLR's Go target (see order_test.go). Each token's lexer action
// counts it in Lexed; each statement's parser action records Lexed in Seen.
// ANTLR's token stream lexes as its parser reads ahead, so its parser
// actions see the tokens lexed so far; galop's native parser reads tokens
// its lexer made before the parse, so its actions see them all (see
// docs/DESIGN.md).
grammar Order;

@lexer::members {
// Lexed counts the tokens the lexer has made.
var Lexed int
}

@parser::members {
// Seen records Lexed when each statement's action runs.
var Seen []int
}

prog : (stmt { Seen = append(Seen, Lexed) })* EOF ;

stmt : ID SEMI ;

ID : [a-z]+ { Lexed++ } ;
SEMI : ';' { Lexed++ } ;
WS : [ \t\r\n]+ -> skip ;
