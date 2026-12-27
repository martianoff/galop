// A test grammar whose tokens are named like the names galop's Python
// modules declare or use (lexgen.NativePyName), which get a trailing
// underscore: the native parser's classes and constants, the code runtime's
// classes, Python's built-ins, and the antlr flavor's parser class and
// syntax error. 'Node' and 'ParseError' are literals too, which keep their
// text in token names and error messages.
grammar Names;

prog : item* EOF ;
item : Node | Tree | Terminal | ParseError | NO_VIABLE_ALT | RULE_NAMES | ALT_NAMES | Exception
     | ValueError | RuleContext | ErrorNode | NamesGalopParser | NamesGalopSyntaxError | 'Node' | 'ParseError'
     | '(' item* ')' ;

Node : 'node' ;
Tree : 'tree' ;
Terminal : 'terminal' ;
ParseError : 'parseerror' ;
NO_VIABLE_ALT : 'noviable' ;
RULE_NAMES : 'rulenames' ;
ALT_NAMES : 'altnames' ;
Exception : 'exception' ;
ValueError : 'valueerror' ;
RuleContext : 'rulecontext' ;
ErrorNode : 'errornode' ;
NamesGalopParser : 'parser' ;
NamesGalopSyntaxError : 'syntaxerror' ;
WS : [ \t\n]+ -> skip ;
