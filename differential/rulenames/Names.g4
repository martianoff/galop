// Rules named like methods of the parsers' runtimes, for galop's antlr and
// native flavors against ANTLR's Go target (see rulenames_test.go): each
// name is one ANTLR's generated parser compiles with. A rule's method takes
// the name, as in ANTLR's parser, where it shadows BaseParser's method: root
// and errors are the native parser's Root and Errors, and
// getNumberOfSyntaxErrors and getExpectedTokensWithinCurrentRule methods of
// the antlr flavor's parser; namesParser and namesBaseParser have the names of
// the fields the antlr and the native flavor's parser embed ANTLR's parser and
// galop's base parser in. The actions record what ran in Trace.
grammar Names;

@parser::members {
// Trace records the grammar's actions, in order.
var Trace []string

func tr(s string) { Trace = append(Trace, s) }
}

root : errors* EOF { tr("root") } ;

errors
    : getNumberOfSyntaxErrors
    | getExpectedTokensWithinCurrentRule
    | inContext
    | getInvokingContext
    | namesParser
    | namesBaseParser
    ;

getNumberOfSyntaxErrors : 'N' ID { tr("n " + $ID.text) } ;

getExpectedTokensWithinCurrentRule : 'W' ID ';' { tr("w " + $ID.text) } ;

inContext : '(' errors* ')' { tr("paren") } ;

getInvokingContext : ID { tr("id " + $ID.text) } ;

namesParser : 'P' ID { tr("p " + $ID.text) } ;

namesBaseParser : 'B' ID { tr("b " + $ID.text) } ;

ID : [a-z]+ ;
WS : [ \t\r\n]+ -> skip ;
