// Code in both the lexer and the parser rules, for galop's native flavor
// against ANTLR's Go target (see lexcode_test.go): lexer actions change a
// token's text and type, and the parser's actions and predicates read the
// tokens as the lexer's actions left them. The parser's actions record what
// they see in Trace; the lexer's record nothing, as galop's native parser
// reads tokens its lexer made before the parse, and ANTLR's lexes them as
// its parser reads ahead (see docs/DESIGN.md).
grammar LexCode;

@lexer::header {
import "strings"
}

@parser::members {
// Trace records what the parser's actions saw, in order.
var Trace []string

func tr(format string, args ...interface{}) {
	Trace = append(Trace, fmt.Sprintf(format, args...))
}
}

prog : (s=stmt { tr("stmt %q", $s.text) })* EOF ;

stmt
    : ID '=' value ';' { tr("set %s to %s (%s)", $ID.text, $value.text, $value.kind) }
    | {p.GetTokenStream().LT(1).GetText() == "LOUD"}? ID value ';' { tr("loud %s", $value.text) }
    | ID ';' { tr("name %s type=%d", $ID.text, $ID.type) }
    ;

value returns [string kind]
    : STR { $kind = "string" }
    | NUM { $kind = "number" }
    | ID { $kind = "name" }
    ;

// A string's quotes are dropped from its text.
STR : '"' ~'"'* '"' { l.SetText(strings.Trim(l.GetText(), "\"")) } ;
// A number written with a sign becomes a string.
NUM : '-'? [0-9]+ { if strings.HasPrefix(l.GetText(), "-") { l.SetType(LexCodeLexerSTR) } } ;
// Names are upper case.
ID : [a-zA-Z]+ { l.SetText(strings.ToUpper(l.GetText())) } ;
WS : [ \t\r\n]+ -> skip ;
