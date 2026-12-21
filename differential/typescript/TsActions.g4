// A lexer grammar for galop's tests of embedded actions and predicates in
// lexer rules, with TypeScript code, for the TypeScript target: the grammar
// of //differential/actions:Actions.g4 with its code in TypeScript.
// Predicates on the column, on the text so far, on lookahead and on a member
// the actions set; actions that change the type, text and channel, skip, and
// push and pop modes; actions met before the token's end (ANTLR's
// LexerIndexedCustomAction), in a loop among them; predicates and actions in
// fragments; and a recursive fragment with a predicate, which the tests
// generate with -DlexerDepth=2 so that nested parentheses are matched on the
// ATN. The actions log what they see in log, which the tests compare with
// ANTLR's.
lexer grammar TsActions;

@lexer::header {
// The header comes first in the module.
}

@lexer::members {
log: string[] = [];
depth = 0;
loud = false;

// note logs what an action sees of the lexer.
note(what: string): void {
  this.log.push(what + " " + JSON.stringify(this.text) + " @" + this.getCharIndex() + " " +
    this.line + ":" + this.column + " from " + this._tokenStartColumn);
}
}

channels { QUIET }

// A '#' that starts a line begins a directive; elsewhere it is a HASH.
DIRECTIVE : {this.column === 0}? '#' [a-z]+ {this.note("directive");} ;
HASH : '#' ;
// A word is an ID unless the text so far is "stop" there.
ID : [a-z]+ {this.text !== "stop"}? ;
STOP : 'stop' ;
// A number takes a fraction only when a digit follows the dot.
NUM : [0-9]+ ( {this._input.LA(2) >= 48 && this._input.LA(2) <= 57}? '.' [0-9]+ )? ;
DOT : '.' ;
// Actions met before the end see the text up to where they are (see
// //differential/actions:Actions.g4 on where ANTLR's DFA cache differs).
TAG : '<' {this.note("tag");} [a-z] ( '/' {this.note("slash");} )? '>' ;
LIST : '[' ( [a-z\n] {this.note("item");} )* ']' ;
// Actions that change the text, the type and the channel, and skip.
UPPER : [A-Z]+ {this.text = this.text.toLowerCase();} ;
BANG : '!' {this.type = 2;} ;
TILDE : '~' [a-z]* {this._channel = 2;} ;
DROP : '%' {this.skip();} ;
LOUD : '^' {this.loud = !this.loud;} ;
// While loud, a star is a BANG; a type command after the action wins.
STAR : '*' {
  if (this.loud) {
    this.type = 2;
  }
} ;
PLUS : '+' {this.type = 2;} -> type(HASH) ;
// Blocks push a mode from an action and count their depth.
OPEN : '{' {this.depth++; this.pushMode(TsActions.BLOCK);} ;
// Parentheses nest through a recursive fragment with a predicate.
PAREN : '(' NEST ')' ;
fragment NEST : ( '(' NEST ')' | {!this.loud}? [a-z] | [0-9] )* ;
// A fragment's action never runs; its predicate is evaluated.
WORD : '@' LETTERS {this.note("word");} ;
fragment LETTERS : {!this.loud}? [a-z]+ {this.note("never");} ;
QUOTE : '"' -> more, pushMode(STR) ;
// A prefix's action, met before its end, runs on a more.
PREFIX : '$' {this.note("prefix");} '$' -> more ;
// A predicate sees no type before its token's actions run, whatever the
// token before or a more set.
TYPED : '=' {this.type === 0}? '=' ;
EQ : '=' ;
NL : '\n' ;
WS : ' '+ -> skip ;

mode BLOCK;
CLOSE : '}' {this.depth--; this.popMode();} ;
NESTED : '{' {this.depth++;} -> pushMode(BLOCK) ;
DEEP_ID : [a-z]+ {this.depth > 1}? ;
SHALLOW_ID : [a-z]+ ;
BLOCK_WS : [ \n]+ -> skip ;

mode STR;
STR_END : '"' {this.note("str");} -> popMode ;
STR_TEXT : ~["]+ -> more ;
