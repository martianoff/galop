// A parser superclass shaped like the one the PostgreSQL grammar of
// grammars-v4 uses in its Go port (PostgreSQLParserBase), for galop's native
// flavor against ANTLR's Go target (see parserbase_test.go): an action calls
// a method of the superclass, which reads the rule's context through the
// parser and its children through the contexts' getters, and a predicate
// calls one that reads the next token. The superclass is antlr/base.go for
// ANTLR and native/base.go for galop; the two differ only where the port
// to galop's native flavor changes it (docs/DESIGN.md, "A parser's
// superclass").
grammar Pg;

options { superClass = PgParserBase; }

@parser::members {
// Trace records what the superclass's methods saw, in order.
var Trace []string
}

prog : stmt* EOF ;

stmt
    : CREATE FUNCTION ID AS createfunc_opt_item+ { p.ParseRoutineBody(); } ';'
    | SELECT a_expr ';'
    ;

createfunc_opt_item
    : sconst
    | LANGUAGE ID
    ;

sconst : anysconst ;

anysconst
    : StringConstant
    | EscapeStringConstant
    | DollarText+
    ;

// A postfix operator only when the superclass accepts it, as in
// PostgreSQLParser.g4's a_expr_qual; otherwise a binary one.
a_expr
    : a_expr_lessless ({ p.OnlyAcceptableOps() }? qual_op | qual_op a_expr_lessless | )
    ;

a_expr_lessless
    : pgBaseParser
    | NUM
    | '(' a_expr ')'
    ;

// A rule whose method, PgBaseParser, has the name of the field the
// superclass embeds galop's base parser in, as ANTLR's parser allows.
pgBaseParser : ID ;

qual_op : Operator ;

CREATE : 'create' ;
FUNCTION : 'function' ;
AS : 'as' ;
LANGUAGE : 'language' ;
SELECT : 'select' ;
EscapeStringConstant : [eE] '\'' ~'\''* '\'' ;
StringConstant : '\'' ('\'\'' | ~'\'')* '\'' ;
DollarText : '$' [a-z]* '$' ;
ID : [a-z]+ ;
NUM : [0-9]+ ;
Operator : [!=<>+*-]+ ;
WS : [ \t\r\n]+ -> skip ;
