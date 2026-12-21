// A lexer grammar for galop's tests of embedded actions and predicates in
// lexer rules, with Java code, for the Java target's antlr flavor: the
// grammar of //differential/actions:Actions.g4 with its code in Java.
// Predicates on the column, on the text so far, on lookahead and on a member
// the actions set; actions that change the type, text and channel, skip, and
// push and pop modes; actions met before the token's end (ANTLR's
// LexerIndexedCustomAction), in a loop among them; predicates and actions in
// fragments; a recursive fragment with a predicate, which the tests generate
// with -DlexerDepth=2 so that nested parentheses are matched on the ATN; and
// code that names the lexer's class as ANTLR's (JavaActions.BLOCK). The
// actions log what they see in log, which the tests compare with ANTLR's.
lexer grammar JavaActions;

@lexer::header {
// The header comes after the package declaration, before the imports.
import java.util.ArrayList;
}

@lexer::members {
/** log is what the actions saw. */
public final java.util.List<String> log = new ArrayList<>();
int depth = 0;
boolean loud = false;

// note logs what an action sees of the lexer.
void note(String what) {
  log.add(what + " <" + getText() + "> @" + getCharIndex() + " " + getLine() + ":" + getCharPositionInLine() +
    " from " + _tokenStartCharPositionInLine);
}
}

channels { QUIET }

// A '#' that starts a line begins a directive; elsewhere it is a HASH.
DIRECTIVE : {getCharPositionInLine() == 0}? '#' [a-z]+ {note("directive");} ;
HASH : '#' ;
// A word is an ID unless the text so far is "stop" there.
ID : [a-z]+ {!getText().equals("stop")}? ;
STOP : 'stop' ;
// A number takes a fraction only when a digit follows the dot.
NUM : [0-9]+ ( {_input.LA(2) >= '0' && _input.LA(2) <= '9'}? '.' [0-9]+ )? ;
DOT : '.' ;
// Actions met before the end see the text up to where they are (see
// //differential/actions:Actions.g4 on where ANTLR's DFA cache differs).
TAG : '<' {note("tag");} [a-z] ( '/' {note("slash");} )? '>' ;
LIST : '[' ( [a-z\n] {note("item");} )* ']' ;
// Actions that change the text, the type and the channel, and skip.
UPPER : [A-Z]+ {setText(getText().toLowerCase());} ;
BANG : '!' {setType(2);} ;
TILDE : '~' [a-z]* {_channel = 2;} ;
DROP : '%' {skip();} ;
LOUD : '^' {loud = !loud;} ;
// While loud, a star is a BANG; a type command after the action wins.
STAR : '*' {
  if (loud) {
    setType(2);
  }
} ;
PLUS : '+' {setType(2);} -> type(HASH) ;
// Blocks push a mode from an action and count their depth.
OPEN : '{' {depth++; pushMode(JavaActions.BLOCK);} ;
// Parentheses nest through a recursive fragment with a predicate.
PAREN : '(' NEST ')' ;
fragment NEST : ( '(' NEST ')' | {!loud}? [a-z] | [0-9] )* ;
// A fragment's action never runs; its predicate is evaluated.
WORD : '@' LETTERS {note("word");} ;
fragment LETTERS : {!loud}? [a-z]+ {note("never");} ;
QUOTE : '"' -> more, pushMode(STR) ;
// A prefix's action, met before its end, runs on a more.
PREFIX : '$' {note("prefix");} '$' -> more ;
// A predicate sees no type before its token's actions run, whatever the
// token before or a more set.
TYPED : '=' {getType() == 0}? '=' ;
EQ : '=' ;
NL : '\n' ;
WS : ' '+ -> skip ;

mode BLOCK;
CLOSE : '}' {depth--; popMode();} ;
NESTED : '{' {depth++;} -> pushMode(BLOCK) ;
DEEP_ID : [a-z]+ {depth > 1}? ;
SHALLOW_ID : [a-z]+ ;
BLOCK_WS : [ \n]+ -> skip ;

mode STR;
STR_END : '"' {note("str");} -> popMode ;
STR_TEXT : ~["]+ -> more ;
