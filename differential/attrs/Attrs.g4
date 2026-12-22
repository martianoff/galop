// Rule arguments, return values, locals, @init, @after, embedded actions
// and attribute references, for galop's antlr flavor against ANTLR's Go
// target (see attrs_test.go). The actions record what they see in Trace.
// ANTLR's Go target drops the `;` of an assignment `$x = e;`, so each one
// ends its line; and it reads a return value as the rule's context, which a
// labeled alternative's is not, so those read their operands instead (and
// the rules with labeled alternatives have no @init or @after). Some code
// passes localctx itself, which has the type of the rule's context
// interface there.
grammar Attrs;

@parser::members {
// Trace records what the grammar's actions saw, in order.
var Trace []string

func tr(format string, args ...interface{}) {
	Trace = append(Trace, fmt.Sprintf(format, args...))
}

func calc(op string, a, b int) int {
	if op == "*" {
		return a * b
	}
	if b == 0 {
		return 0
	}
	return a / b
}

func listText(c IListContext) string { return c.GetText() }

func nameKids(c INameContext) int { return c.GetChildCount() }

func stmtKids(c IStmtContext) int { return c.GetChildCount() }
}

prog[int depth] returns [int count] locals [int seen = 0]
@init { tr("prog init depth=%d", $depth) }
@after { tr("prog after count=%d seen=%d stop=%v", $count, $seen, $stop) }
    : (s=stmt[$depth + 1] {
        $seen++; $count += $s.n; tr("stmt n=%d text=%q start=%s", $s.n, $s.text, $s.start.GetText())
    })* EOF
    ;

stmt[int d] returns [int n]
    : ID '=' e=expr ';' { $n = $e.v;
        tr("assign %s=%d d=%d line=%d pos=%d", $ID.text, $e.v, $d, $ID.line, $ID.pos) } # Assign
    | 'print' ids+=ID (',' ids+=ID)* ';' { $n = len($ids);
        tr("print %d %s last=%s", len($ids), $ctx.GetText(), $ID.text) } # Print
    | '{' { tr("block d=%d outer=%d", $d, $prog::depth) } (inner+=stmt[$d + 1])* '}' { $n = len($inner); } # Block
    | INT ';' { $n = $INT.int;
        tr("int %d type=%d idx=%d", $INT.int, $INT.type, $INT.index) } # Num
    | 'call' name[$d] ';' { $n = $name.size;
        tr("call %s %d %s", $name.text, $name.size, $name.stop.GetText()) } # Call
    | 'pass' INT name[$INT.int] ';' { $n = $name.size; } # Pass
    | 'twice' list name[$list.ctx.GetChildCount() + $d + stmtKids(localctx)] ';' { $n = $name.size; } # Twice
    ;

list : ID (',' ID)* { tr("list %s", listText(localctx)) } ;

name[int d] returns [int size]
@init { tr("name init d=%d", $d) }
@after { tr("name after d=%d size=%d stop=%s text=%q kids=%d", $d, $size, $stop, $text, nameKids(localctx)) }
    : first=ID ('.' rest+=ID)* { $size = len($rest) + $d;
        tr("name %s %d", $first.text, $size) }
    ;

expr returns [int v]
    : a=expr op=('*' | '/') b=expr { $v = calc($op.text, $a.v, $b.v);
        tr("muldiv %s %d %d", $op.text, $a.v, $b.v) } # MulDiv
    | a=expr '+' b=expr { $v = $a.v + $b.v;
        tr("add %d %d", $a.v, $b.v) } # Add
    | INT { $v = $INT.int; } # Lit
    | ID { $v = len($ID.text); } # Var
    | '(' expr ')' { $v = $expr.v;
        tr("paren %d %s", $expr.v, $expr.text) } # Paren
    ;

INT : [0-9]+ ;
ID : [a-z]+ ;
WS : [ \t\r\n]+ -> skip ;
