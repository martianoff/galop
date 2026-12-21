// A parser grammar over JavaCodeLexer.g4's tokens, whose lexer has code and
// a superclass: the Java antlr flavor's parser reads the tokens of galop's
// lexer running that code, and ANTLR's parser those of ANTLR's lexer. The
// rules have labels, a list label and a left-recursive rule.
parser grammar JavaCodeParser;

options { tokenVocab = JavaCodeLexer; }

file : line* EOF ;
line : item* NL ;
item : block | expr | DIRECTIVE | HASH | STOP | DOT | STR_END ;
block : open=(OPEN | NESTED) (block | ids+=DEEP_ID | ids+=SHALLOW_ID)* CLOSE ;
expr
    : left=expr EQ right=expr  # Assign
    | ID (DOT ID)*             # Path
    | NUM                      # Number
    | UPPER                    # Upper
    ;
