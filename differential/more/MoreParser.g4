// The parser grammar for MoreLexer.g4 (see there).
parser grammar MoreParser;

options { tokenVocab = MoreLexer; }

prog : cmp* EOF ;
cmp : ID GT (ID | STRING) ;
