// Parser-side code, for galop's native TypeScript parser against ANTLR's
// TypeScript target on the antlr4 runtime (see code_test.mjs): rule
// arguments, return values, locals, @init and @after, embedded actions,
// every kind of attribute reference, and semantic predicates that decide
// alternatives (in the decision's own rule and in rules it calls, before and
// after the decision's first token, past an action, reading the rule's
// attributes, the tokens around them or the parser's state, inside a loop
// and a left-recursive rule, with and without a fail option, in SLL and in
// full-context prediction). Actions change what the predicates read as the
// parse goes, and record what they saw in trace. The lexer has code too
// (lexer actions and a predicate), which the parser's code reads through the
// tokens. Locals the code declares in one action are in scope in the code
// after it in the same block, as in ANTLR's rule method: read by later
// actions, a predicate checked in the rule, a fail option and a call's
// arguments, shadowing a name of the @header, declared again in a subrule's
// block, and declared in @init and read in a left-recursive rule's
// alternatives; the code names the rule's arguments bare too.
grammar Code;

@header {
/** trace records what the grammar's actions saw, in order. */
export const trace: string[] = [];

function tr(...parts: unknown[]): void {
  trace.push(parts.map((p) => typeof p === "string" ? JSON.stringify(p) : String(p)).join(" "));
}

function hidden(ts: { text: string | undefined }[] | null): string {
  return ts == null ? "null" : ts.map((t) => t.text).join("|");
}

/**
 * shade, count and k are names the code's locals and arguments shadow. A
 * predicate that names them reads these where prediction evaluates it, in
 * ANTLR's sempred method, which has no locals.
 */
const shade = "header";
const count = -1;
const k = -1;

function calc(op: string | undefined, a: number, b: number): number {
  if (op === "*") {
    return a * b;
  }
  return b === 0 ? 0 : Math.trunc(a / b);
}
}

@lexer::members {
/** hexes counts the hexadecimal numbers read so far. */
hexes = 0;
}

@parser::members {
/** keywords are the identifiers the `kw` statements declared so far. */
keywords = new Set<string>();

/** plus says whether `+` may join expressions; a `plus` statement flips it. */
plus = true;

/** la is the text of the token i ahead, or behind for i < 0. */
la(i: number): string {
  const t = this._input.LT(i);
  return t == null || t.text == null ? "" : t.text;
}

/** adjacent says the token before the current one ends where it starts. */
adjacent(): boolean {
  const a = this._input.LT(-1);
  const b = this.getTokenStream().LT(1);
  return a != null && b != null && a.stop + 1 === b.start;
}

/** tp records that predicate i was evaluated, and returns r. */
tp(i: number, r: boolean): boolean {
  tr("tp", i, r);
  return r;
}

/** where describes the parser's position: its state, rule and next token. */
where(): string {
  const t = this.getCurrentToken();
  return this.state + " " + this.ruleNames[this._ctx.ruleIndex] + " " + t.text + "@" + t.line + ":" + t.column + "#" + t.tokenIndex + " la=" + this._input.LA(1);
}
}

prog[level: number] returns [count: number] locals [seen: number = 0]
@init { tr("prog init", $level, this.where()); }
@after { tr("prog after", $count, $seen, $stop?.text, $start.text, $text); }
    : (s=stmt[$level + 1] {
        $seen++; $count = ($count ?? 0) + $s.n; tr("stmt", $s.n, $s.text, $s.start?.text, $s.stop?.text, $s.ctx.getChildCount(), this.where());
    })* EOF
    ;

stmt[d: number] returns [n: number = 0]
    : ID '=' e=expr ';' { $n = $e.v;
        tr("assign", $ID.text, $e.v, $d, $ID.line, $ID.pos, $ID.index, $ID.type, $ID.channel, $e.start?.text); } # Assign
    | 'print' ids+=ID (',' ids+=ID)* ';' { const ids = $ids; $n = ids.length;
        tr("print", ids.length, $ctx.getText(), $ID.text, ids.map((t) => t.text).join("|")); } # Print
    | '{' { tr("block", $d, $prog::level); } (inner+=stmt[$d + 1])* '}' { const inner = $inner; $n = inner.length; tr("inner", inner.map((c) => c.n).join(","));
        $prog::level = $prog::level + 1; } # Block
    | INT ';' { $n = $INT.int;
        tr("int", $INT.int, $INT.type, $INT.index, $INT.text, hidden(this._input.getHiddenTokensToLeft($INT.index)),
            hidden(this.getTokenStream().getHiddenTokensToRight($INT.index, 1)), this._input.getText(new Interval($ctx.start, $INT)),
            this._input.getText(new Interval($INT.index - 2, $INT.index + 2))); } # Num
    | 'call' name[$d] ';' { $n = $name.size;
        tr("call", $name.text, $name.size, $name.stop?.text, $name.start?.text); } # Call
    | 'pass' INT name[$INT.int] ';' { $n = $name.size; } # Pass
    | 'twice' list name[$list.ctx.getChildCount() + $d] ';' { $n = $name.size; } # Twice
    | 'kw' ID ';' { this.keywords.add($ID.text ?? ""); } # Kw
    | 'plus' ';' { this.plus = !this.plus; } # Flip
    | {this.keywords.has(this.la(1))}? ID expr? ';' { tr("cmd", $ID.text); } # Cmd
    | 'if' expr stmt[$d] ('else' stmt[$d])? # If
    | 'small' v=INT {Number($v.text) > 2}?<fail='too\tsmall \'n\' \u00e9 \\'> ';' # Small
    | 'even' w=INT {$w.int % 2 === 0}?<fail={"odd " + $w.text}> ';' # Even
    | 'words' ({this.la(1) !== "stop"}? ID | INT)+ ID? ';' # Words
    | 'tags' tag[1] tag[0] ';' # Tags
    | 'after' { tr("before"); } {this.plus}? ID ';' # After
    | ID '.' {this.adjacent()}? ID ';' # Dot
    | ID '.' ID ID ';' # Spaced
    | 'plist' list { tr("list"); } ';' # PList
    | 'plist' list {this.plus}? ID ';' # PItem
    | 'cone' cc ';' # COne
    | 'dtwo' cc 'end' ';' # DTwo
    | 'cthree' cd ';' # CThree
    | 'dfour' cd 'end' ';' # DFour
    | 'cfive' ce ';' # CFive
    | 'dsix' ce 'end' ';' # DSix
    | 'deep' {$d > 1}? ID ';' { this.notifyErrorListeners("deep z " + $d); } # Deep
    | 'yell' ID ';' { if ($ID.text === "bad") { this.notifyErrorListeners("bad y", $ID, null); } } # Yell
    | 'ord' (oa | ID) ';' # Ord
    | 'ors' (og | ID) ';' # Ors
    | 'loc' { let shade = "local"; let count = d; const seen: string[] = []; } ID { count++; seen.push($ID.text ?? ""); tr("loc", shade, count, d, $d); }
      ( ',' { let shade = "loop " + count; } ID { seen.push(shade); tr("loop", shade); } )*
      { tr("after loop", shade, seen.join("|")); d = d * 10; } {count > 2}?<fail={"count " + count + " " + shade}> ';' name[count + d] { tr("loc name", $name.size, count, d, $d); } # Local
    | 'sum' sum ';' { tr("summed", $sum.v); } # Summed
    | 'bare' bare[$d] ';' # Bared
    ;

// sum's @init local is in scope in all of its alternatives, the left
// operand's and the binary ones'.
sum returns [v: number = 0]
@init { let depth = 0; let first = shade; }
@after { tr("sum after", depth, first); }
    : a=sum '+' b=sum { depth++; $v = $a.v + $b.v; tr("sum", depth, $v, first); }
    | INT { depth += 10; first = "int"; $v = $INT.int; tr("sum int", depth); }
    ;

// bare's code names its argument bare (the rule method's parameter in
// ANTLR's code), which it can change apart from $k.
bare[k: number]
@init { tr("bare init", k); k = k * 2; }
@after { tr("bare after", k, $k); }
    : ID { k++; tr("bare", k, $k); } (',' {k > 3}? { let shade = "more " + k; } ID { k += 10; tr("bare more", k, shade); })*
      { tr("bare end", shade); }
    ;

// Ord's decision conjoins oa's, ob's and oc's predicates, and Ors's
// disjoins og's: ANTLR's AND and OR evaluate their operands in the order of
// a hash set of its JavaScript runtime, which tp's trace shows (ob's, oa's,
// oc's; og's second, third, first: the order of the predicates' hash codes,
// from their rule and ANTLR's number of them, which the rules' order sets).
og : {this.tp(4, false)}? ID | {this.tp(5, this.plus)}? ID | {this.tp(6, false)}? ID ;
oa : {this.tp(1, this.plus)}? ob ;
ob : {this.tp(2, true)}? oc ;
oc : {this.tp(3, !this.plus)}? ID ;

name[d: number] returns [size: number]
@init { tr("name init", $d); }
@after { tr("name after", $d, $size, $stop?.text, $text, this.getRuleInvocationStack().join(">"), this._ctx.depth()); }
    : first=ID (seps+=('.' | ':') rest+=ID)* { const rest = $rest; $size = rest.length + $d;
        tr("name", $first.text, $size, $seps.map((t) => t.text).join("")); }
    ;

// cc's decision is an SLL conflict that full-context prediction settles,
// with the predicate evaluated there.
cc : {this.plus}? ID | ID 'end' ;

// cd's predicate reads the next token: full-context prediction evaluates it
// with the input where the decision starts.
cd : {this.la(1) !== "end"}? ID | ID 'end' ;

// ce's conflict shows tokens past where it starts.
ce : {this.la(1) !== ";"}? ID ID | ID ID 'end' ;

tag[k: number]
    : {$k > 0}? ID { tr("tag id", $k); }
    | ID INT
    | INT
    ;

list : ID (',' ID)* ;

expr returns [v: number = 0]
    : a=expr op=('*' | '/') b=expr { $v = calc($op.text, $a.v, $b.v);
        tr("muldiv", $op.text, $a.v, $b.v, this.precpred(this._ctx, 2)); } # MulDiv
    | a=expr '+' {this.plus}? b=expr { $v = $a.v + $b.v;
        tr("add", $a.v, $b.v); } # Add
    | a=expr '=' b=expr { this.notifyErrorListeners("did you mean '=='?"); $v = $b.v; } # Eq
    | 'let' ID expr { $v = $expr.v; } # Let
    | INT { $v = $INT.int; } # Lit
    | {!this.keywords.has(this.la(1))}? ID { $v = ($ID.text ?? "").length; } # Var
    | '(' expr ')' { $v = $expr.v;
        tr("paren", $expr.v, $expr.text); } # Paren
    ;

INT : [0-9]+ ;
// A hexadecimal number is an INT whose text a lexer action rewrites to its
// decimal value; the lexer counts them in a member.
HEX : '0x' [0-9a-f]+ { this.hexes++; this.text = String(parseInt(this.text.slice(2), 16)); } -> type(INT) ;
// A '$' at the start of a line is skipped; elsewhere it is an error.
DOLLAR : {this.column === 0}? '$' -> skip ;
ID : [a-z]+ ;
WS : [ \t\r\n]+ -> skip ;
COMMENT : '#' ~[\r\n]* -> channel(HIDDEN) ;
