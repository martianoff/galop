// A lexer grammar for galop's tests of actions that move the input, with
// Java code: the grammar of //differential/actions:Seek.g4 with its code in
// Java.
lexer grammar JavaSeek;

// A number followed by '..' is the number: the action moves the input back
// over the dots, and the dots are lexed again.
FAIL : [0-9]+ '..' {_input.seek(_input.index() - 2); setType(2);} ;
INT : [0-9]+ ;
DOTS : '..' ;
// An action met before the end moves the input back; the token still ends
// at its end.
MID : '<' {_input.seek(_input.index() - 1);} [a-z] '>' ;
ID : [a-z]+ ;
NL : '\n' ;
WS : ' '+ -> skip ;
