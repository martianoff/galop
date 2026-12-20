// A combined grammar with the tokenVocab option and no lexer of its own, as
// FHIR's FSH.g4 and numscript's Numscript.g4 are: ANTLR makes it no lexer,
// and its parser takes VocLexer.g4's token types (NUM=2, ID=3, ...), not
// types in order of use (ID=1, LP=2, NUM=3, ...).
grammar Voc;

options { tokenVocab = VocLexer; }

prog : item* EOF ;
item : ID LP (NUM (COMMA NUM)*)? RP | NUM ;
