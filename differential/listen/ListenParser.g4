// The parser grammar for ListenLexer.g4 (see there).
parser grammar ListenParser;

options { tokenVocab = ListenLexer; }

prog : (ID | NUM | ARROW | TAG)* EOF ;
