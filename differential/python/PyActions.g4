// A lexer grammar for galop's tests of embedded actions and predicates in
// lexer rules, with Python code, for the Python target: the grammar of
// //differential/actions:Actions.g4 with its code in Python. Predicates on
// the column, on the text so far, on lookahead and on a member the actions
// set; actions that change the type, text and channel, skip, and push and
// pop modes; actions met before the token's end (ANTLR's
// LexerIndexedCustomAction), in a loop among them; predicates and actions in
// fragments; and a recursive fragment with a predicate, which the tests
// generate with -DlexerDepth=2 so that nested parentheses are matched on the
// ATN. The actions log what they see in log, which the tests compare with
// ANTLR's.
lexer grammar PyActions;

@lexer::header {
import re
}

@lexer::members {
depth = 0
loud = False

def note(self, what):
    """Logs what an action sees of the lexer."""
    if "log" not in self.__dict__:
        self.log = []
    self.log.append("%s %r @%d %d:%d from %d" % (
        what, self.text, self.getCharIndex(), self.line, self.column, self._tokenStartColumn))
}

channels { QUIET }

// A '#' that starts a line begins a directive; elsewhere it is a HASH.
DIRECTIVE : {self.column == 0}? '#' [a-z]+ {self.note("directive")} ;
HASH : '#' ;
// A word is an ID unless the text so far is "stop" there.
ID : [a-z]+ {self.text != "stop"}? ;
STOP : 'stop' ;
// A number takes a fraction only when a digit follows the dot.
NUM : [0-9]+ ( {chr(max(self._input.LA(2), 0)).isdigit()}? '.' [0-9]+ )? ;
DOT : '.' ;
// Actions met before the end see the text up to where they are (see
// //differential/actions:Actions.g4 on where ANTLR's DFA cache differs).
TAG : '<' {self.note("tag")} [a-z] ( '/' {self.note("slash")} )? '>' ;
LIST : '[' ( [a-z\n] {self.note("item")} )* ']' ;
// Actions that change the text, the type and the channel, and skip.
UPPER : [A-Z]+ {self.text = self.text.lower()} ;
BANG : '!' {self.type = 2} ;
TILDE : '~' [a-z]* {self._channel = 2} ;
DROP : '%' {self.skip()} ;
LOUD : '^' {self.loud = not self.loud} ;
// While loud, a star is a BANG; a type command after the action wins.
STAR : '*' {
if self.loud:
    self.type = 2
} ;
PLUS : '+' {self.type = 2} -> type(HASH) ;
// Blocks push a mode from an action and count their depth.
OPEN : '{' {self.depth += 1; self.pushMode(self.BLOCK)} ;
// Parentheses nest through a recursive fragment with a predicate.
PAREN : '(' NEST ')' ;
fragment NEST : ( '(' NEST ')' | {not self.loud}? [a-z] | [0-9] )* ;
// A fragment's action never runs; its predicate is evaluated.
WORD : '@' LETTERS {self.note("word")} ;
fragment LETTERS : {not self.loud}? [a-z]+ {self.note("never")} ;
QUOTE : '"' -> more, pushMode(STR) ;
// A prefix's action, met before its end, runs on a more.
PREFIX : '$' {self.note("prefix")} '$' -> more ;
// A predicate sees no type before its token's actions run, whatever the
// token before or a more set.
TYPED : '=' {self.type == 0}? '=' ;
EQ : '=' ;
NL : '\n' ;
WS : ' '+ -> skip ;

mode BLOCK;
CLOSE : '}' {self.depth -= 1; self.popMode()} ;
NESTED : '{' {self.depth += 1} -> pushMode(BLOCK) ;
DEEP_ID : [a-z]+ {self.depth > 1}? ;
SHALLOW_ID : [a-z]+ ;
BLOCK_WS : [ \n]+ -> skip ;

mode STR;
STR_END : '"' {self.note("str")} -> popMode ;
STR_TEXT : ~["]+ -> more ;
