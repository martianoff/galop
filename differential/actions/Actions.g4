// A lexer grammar for galop's tests of embedded actions and predicates in
// lexer rules, with Go code, for the Go target: predicates on the column, on
// the text so far, on lookahead and on a member the actions set; actions
// that change the type, text and channel, skip, and push and pop modes;
// actions met before the token's end, which see the input as it was there
// (ANTLR's LexerIndexedCustomAction), in a loop among them; predicates and
// actions in fragments (the actions never run); and a recursive fragment
// with a predicate, which the tests generate with -DlexerDepth=2 so that
// nested parentheses are matched on the ATN. The actions log what they see
// in Log, which the tests compare with ANTLR's.
lexer grammar Actions;

@lexer::header {
import "strings"
}

@lexer::structmembers {
	// Log is what the actions saw, in order.
	Log   []string
	depth int
	loud  bool
}

@lexer::members {
// note is how an action's view of the lexer is logged.
func note(what, text string, index, line, column, startColumn int) string {
	return fmt.Sprintf("%s %q @%d %d:%d from %d", what, text, index, line, column, startColumn)
}
}

channels { QUIET }

// A '#' that starts a line begins a directive; elsewhere it is a HASH.
DIRECTIVE : {p.GetCharPositionInLine() == 0}? '#' [a-z]+
    {l.Log = append(l.Log, note("directive", l.GetText(), l.GetCharIndex(), l.GetLine(), l.GetCharPositionInLine(), l.TokenStartColumn))} ;
HASH : '#' ;
// A word is an ID unless the text so far is "stop" there.
ID : [a-z]+ {p.GetText() != "stop"}? ;
STOP : 'stop' ;
// A number takes a fraction only when a digit follows the dot.
NUM : [0-9]+ ( {p.GetInputStream().LA(2) >= '0' && p.GetInputStream().LA(2) <= '9'}? '.' [0-9]+ )? ;
DOT : '.' ;
// Actions met before the end see the text up to where they are. (ANTLR's
// DFA cache keeps the place where an action was first met in a DFA state, so
// a state that inputs of different lengths reach gives every later token the
// first one's place; galop gives each its own, see DESIGN. These rules reach
// such an action only at one place per state.)
TAG : '<' {l.Log = append(l.Log, note("tag", l.GetText(), l.GetCharIndex(), l.GetLine(), l.GetCharPositionInLine(), l.TokenStartColumn))}
    [a-z] ( '/' {l.Log = append(l.Log, note("slash", l.GetText(), l.GetCharIndex(), l.GetLine(), l.GetCharPositionInLine(), l.TokenStartColumn))} )? '>' ;
LIST : '[' ( [a-z\n] {l.Log = append(l.Log, note("item", l.GetText(), l.GetCharIndex(), l.GetLine(), l.GetCharPositionInLine(), l.TokenStartColumn))} )* ']' ;
// Actions that change the text, the type and the channel, and skip.
UPPER : [A-Z]+ {l.SetText(strings.ToLower(l.GetText()))} ;
BANG : '!' {l.SetType(2)} ;
TILDE : '~' [a-z]* {l.SetChannel(2)} ;
DROP : '%' {l.Skip()} ;
LOUD : '^' {l.loud = !l.loud} ;
// While loud, a star is a BANG; a type command after the action wins.
STAR : '*' {if l.loud { l.SetType(2) }} ;
PLUS : '+' {l.SetType(2)} -> type(HASH) ;
// Blocks push a mode from an action and count their depth.
OPEN : '{' {l.depth++; l.PushMode(1)} ;
// Parentheses nest through a recursive fragment with a predicate.
PAREN : '(' NEST ')' ;
fragment NEST : ( '(' NEST ')' | {!p.loud}? [a-z] | [0-9] )* ;
// A fragment's action never runs; its predicate is evaluated.
WORD : '@' LETTERS {l.Log = append(l.Log, note("word", l.GetText(), l.GetCharIndex(), l.GetLine(), l.GetCharPositionInLine(), l.TokenStartColumn))} ;
fragment LETTERS : {!p.loud}? [a-z]+ {l.Log = append(l.Log, "never")} ;
QUOTE : '"' -> more, pushMode(STR) ;
// A prefix's action, met before its end, runs on a more; it also reads the
// input past the token's end, which is empty there at the input's end.
PREFIX : '$' {l.Log = append(l.Log, note("prefix", l.GetText(), l.GetCharIndex(), l.GetLine(), l.GetCharPositionInLine(), l.TokenStartColumn), "past " + l.GetInputStream().GetText(l.GetCharIndex()+1, l.GetCharIndex()+3))} '$' -> more ;
// A predicate sees no type before its token's actions run, whatever the
// token before or a more set.
TYPED : '=' {p.GetType() == 0}? '=' ;
EQ : '=' ;
NL : '\n' ;
WS : ' '+ -> skip ;

mode BLOCK;
CLOSE : '}' {l.depth--; l.PopMode()} ;
NESTED : '{' {l.depth++} -> pushMode(BLOCK) ;
DEEP_ID : [a-z]+ {p.depth > 1}? ;
SHALLOW_ID : [a-z]+ ;
BLOCK_WS : [ \n]+ -> skip ;

mode STR;
STR_END : '"' {l.Log = append(l.Log, note("str", l.GetText(), l.GetCharIndex(), l.GetLine(), l.GetCharPositionInLine(), l.TokenStartColumn))} -> popMode ;
STR_TEXT : ~["]+ -> more ;
