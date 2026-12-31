// Code in parser rules that reads tokens ahead of what the parse and its
// prediction read, for galop's Go target against ANTLR's (see
// codereads_test.go): ANTLR's lexer then lexes that far, and reports the token
// recognition errors on the way before the syntax errors reported later.
grammar Reads;

@parser::members {
// Trace records what the actions read.
var Trace []string
}


// textAhead and hiddenAhead are methods beside each parser (reads.go).
prog : stmt* EOF ;

stmt
    : 'p' ({p.GetTokenStream().LA(3) != ReadsParserB}? A)? B ';'
    | 'l' { Trace = append(Trace, p.GetTokenStream().LT(3).GetText()) } A B ';'
    | 't' { Trace = append(Trace, p.textAhead()) } A B ';'
    | 'h' { Trace = append(Trace, p.hiddenAhead()) } A B ';'
    ;

A : 'a' ;
B : 'b' ;
WS : [ \t\r\n]+ -> channel(HIDDEN) ;
