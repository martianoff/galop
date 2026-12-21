// A lexer grammar for galop's tests of actions that move the input, with Go
// code: as in ANTLR, an action at the end of a rule may move the input, and
// lexing goes on from there, as PostgreSQL's grammar does for a number
// followed by '..'; after an action met before the token's end, the input
// goes back to the end.
lexer grammar Seek;

// A number followed by '..' is the number: the action moves the input back
// over the dots, and the dots are lexed again.
FAIL : [0-9]+ '..' {l.GetInputStream().Seek(l.GetInputStream().Index() - 2); l.SetType(2)} ;
INT : [0-9]+ ;
DOTS : '..' ;
// An action met before the end moves the input back; the token still ends
// at its end.
MID : '<' {l.GetInputStream().Seek(l.GetInputStream().Index() - 1)} [a-z] '>' ;
ID : [a-z]+ ;
NL : '\n' ;
WS : ' '+ -> skip ;
