// Attrs.g4 (differential/attrs) with its code in Rust: rule arguments,
// return values, locals, @init, @after, embedded actions and attribute
// references, for galop's Rust parser against ANTLR's Go parser of
// Attrs.g4 (see rscode_test.go). The rules are Attrs.g4's, and the actions
// record what they see in the Parser's trace, in the format of Attrs.g4's
// Trace (Go's %q, %v and %s, by quote and show).
grammar RsAttrs;

@parser::structmembers {
    pub trace: Vec<String>,
}

@parser::members {
impl<'a> Parser<'a> {
    // tr records what an action saw.
    fn tr(&mut self, s: String) {
        self.trace.push(s);
    }
}

// calc is Attrs.g4's.
fn calc(op: &str, a: i32, b: i32) -> i32 {
    if op == "*" {
        return a * b;
    }
    if b == 0 {
        return 0;
    }
    a / b
}

// quote is Go's %q of s.
fn quote(s: &str) -> String {
    let mut q = String::from("\"");
    for c in s.chars() {
        match c {
            '"' => q.push_str("\\\""),
            '\\' => q.push_str("\\\\"),
            '\n' => q.push_str("\\n"),
            '\t' => q.push_str("\\t"),
            '\r' => q.push_str("\\r"),
            c if (c as u32) < 0x20 || c as u32 == 0x7f => q.push_str(&format!("\\x{:02x}", c as u32)),
            c => q.push(c),
        }
    }
    q.push('"');
    q
}

// show is Go's %v (and %s, with nil "%!s(<nil>)") of a token.
fn show(t: Option<CommonToken>, nil: &str) -> String {
    t.map_or(nil.to_string(), |t| t.to_string())
}
}

prog[depth: i32] returns [count: i32] locals [seen: i32 = 0]
@init { self.tr(format!("prog init depth={}", $depth)); }
@after { self.tr(format!("prog after count={} seen={} stop={}", $count, $seen, show($stop, "<nil>"))); }
    : (s=stmt[$depth + 1] {
        $seen += 1; $count += $s.n;
        let start = $s.start.map_or(String::new(), |t| t.text);
        self.tr(format!("stmt n={} text={} start={}", $s.n, quote(&$s.text), start));
    })* EOF
    ;

stmt[d: i32] returns [n: i32]
    : ID '=' e=expr ';' { $n = $e.v;
        self.tr(format!("assign {}={} d={} line={} pos={}", $ID.text, $e.v, $d, $ID.line, $ID.pos)); } # Assign
    | 'print' ids+=ID (',' ids+=ID)* ';' { $n = $ids.len() as i32;
        let text = $ctx.text(self);
        self.tr(format!("print {} {} last={}", $ids.len(), text, $ID.text)); } # Print
    | '{' { self.tr(format!("block d={} outer={}", $d, $prog::depth)); } (inner+=stmt[$d + 1])* '}' { $n = $inner.len() as i32; } # Block
    | INT ';' { $n = $INT.int;
        self.tr(format!("int {} type={} idx={}", $INT.int, $INT.type, $INT.index)); } # Num
    | 'call' name[$d] ';' { $n = $name.size;
        let stop = $name.stop.map_or(String::new(), |t| t.text);
        self.tr(format!("call {} {} {}", $name.text, $name.size, stop)); } # Call
    | 'pass' INT name[$INT.int] ';' { $n = $name.size; } # Pass
    | 'twice' list name[$list.ctx.map_or(0, |c| c.child_count(self) as i32) + $d] ';' { $n = $name.size; } # Twice
    ;

list : ID (',' ID)* ;

name[d: i32] returns [size: i32]
@init { self.tr(format!("name init d={}", $d)); }
@after { self.tr(format!("name after d={} size={} stop={} text={}", $d, $size, show($stop, "%!s(<nil>)"), quote(&$text))); }
    : first=ID ('.' rest+=ID)* { $size = $rest.len() as i32 + $d;
        self.tr(format!("name {} {}", $first.text, $size)); }
    ;

expr returns [v: i32]
    : a=expr op=('*' | '/') b=expr { $v = calc(&$op.text, $a.v, $b.v);
        self.tr(format!("muldiv {} {} {}", $op.text, $a.v, $b.v)); } # MulDiv
    | a=expr '+' b=expr { $v = $a.v + $b.v;
        self.tr(format!("add {} {}", $a.v, $b.v)); } # Add
    | INT { $v = $INT.int; } # Lit
    | ID { $v = $ID.text.len() as i32; } # Var
    | '(' expr ')' { $v = $expr.v;
        self.tr(format!("paren {} {}", $expr.v, $expr.text)); } # Paren
    ;

INT : [0-9]+ ;
ID : [a-z]+ ;
WS : [ \t\r\n]+ -> skip ;
