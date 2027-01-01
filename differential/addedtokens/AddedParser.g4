// A parser grammar with tokens of its own, which its lexer never makes, as one
// whose program changes token types before parsing has: CALL and INDEX come after
// the lexer's types, and galop's parser has to declare them itself. They are in
// its trees' accessors, its lookahead and its error messages, and after a ')'
// the parse has to match one, whatever the lexer gave.
parser grammar AddedParser;

options { tokenVocab = AddedLexer; }

tokens { CALL, SHARED, INDEX }

prog : item* EOF ;

item
    : ID CALL ID* RP
    | ID LP ID* RP
    | SHARED (ID | INDEX) RP
    | RP INDEX
    ;
