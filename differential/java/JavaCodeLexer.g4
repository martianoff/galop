// The lexer grammar of JavaCodeParser.g4, for the Java antlr flavor's parser
// in front of a lexer with code: predicates on the column, on the text so
// far, on lookahead and on a member an action sets; actions that change the
// type, text and channel and skip; a mode pushed and popped from actions; a
// more command; the lexer's header and members; and a superclass,
// JavaActionsBase, which inserts a token before each newline.
lexer grammar JavaCodeLexer;

options { superClass = galopdiff.JavaActionsBase; }

@lexer::header {
// The header comes after the package declaration, before the imports.
import java.util.ArrayList;
}

@lexer::members {
/** words are the IDs the lexer made. */
public final java.util.List<String> words = new ArrayList<>();
int depth = 0;
boolean loud = false;
}

channels { QUIET }

// A '#' that starts a line begins a directive; elsewhere it is a HASH.
DIRECTIVE : {getCharPositionInLine() == 0}? '#' [a-z]+ ;
HASH : '#' ;
// A word is an ID unless the text so far is "stop" there.
ID : [a-z]+ {!getText().equals("stop")}? {words.add(getText());} ;
STOP : 'stop' ;
// A number takes a fraction only when a digit follows the dot.
NUM : [0-9]+ ( {_input.LA(2) >= '0' && _input.LA(2) <= '9'}? '.' [0-9]+ )? ;
DOT : '.' ;
EQ : '=' ;
UPPER : [A-Z]+ {setText(getText().toLowerCase());} ;
// While loud, a star is a HASH.
LOUD : '^' {loud = !loud;} ;
STAR : '*' {
  if (loud) {
    setType(HASH);
  }
} ;
TILDE : '~' [a-z]* {_channel = QUIET;} ;
DROP : '%' {skip();} ;
OPEN : '{' {depth++; pushMode(JavaCodeLexer.BLOCK);} ;
QUOTE : '"' -> more, pushMode(STR) ;
NL : '\n' ;
WS : ' '+ -> skip ;

mode BLOCK;
CLOSE : '}' {depth--; popMode();} ;
NESTED : '{' {depth++;} -> pushMode(BLOCK) ;
DEEP_ID : [a-z]+ {depth > 1}? ;
SHALLOW_ID : [a-z]+ ;
BLOCK_WS : [ \n]+ -> skip ;

mode STR;
STR_END : '"' -> popMode ;
STR_TEXT : ~["]+ -> more ;
