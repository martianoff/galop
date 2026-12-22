// A test grammar for literal names: ANTLR's code generators write a
// literal's name with its escapes rewritten (`'\\'` is named `'\'`, `'é'`
// and `'\u00e9'` are named `'\u00E9'`), which the vocabulary and the
// "expecting" of a syntax error show. literals_test.go checks galop's Go
// lexers and parsers against ANTLR's; //differential/python and
// //differential/typescript check those targets on it.
grammar Lit;

s : pair* EOF ;
pair : '\\' 'a\\b' | '\'' '"' | 'é' '\u00e9x' | '\\n' '\u{2192}' ;

WS : ' '+ -> skip ;
