// The parser grammar for ListenLexer.g4 (see there).
parser grammar ListenParser;

options { tokenVocab = ListenLexer; }

prog : (ID | NUM | ARROW | TAG)* EOF ;

// item stops before EOF: calls of it, one after another, parse a stream.
item : ID ARROW (NUM | TAG) | NUM ;
