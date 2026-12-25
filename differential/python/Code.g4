// Parser-side code, for galop's native Python parser against ANTLR's Python3
// target on its Python runtime (see code_test.py): rule arguments, return
// values, locals, @init and @after, embedded actions, every kind of
// attribute reference, local variables the actions of one rule invocation
// share, and semantic predicates that decide alternatives (in the
// decision's own rule and in rules it calls, before and after the decision's
// first token, past an action, reading the rule's attributes, the tokens
// around them or the parser's state, inside a loop and a left-recursive
// rule, with and without a fail option, in SLL and in full-context
// prediction). Actions change what the predicates read as the parse goes,
// and record what they saw in trace. ANTLR's Python3 target writes an
// action where its code goes, so a one-line action starts with no space and
// a longer one on a line of its own (except in a binary alternative of a
// left-recursive rule, whose rewrite indents its lines), and `$x = e` takes
// the rest of the action up to a semicolon, which it drops. The code reads a
// token's int only when its text is a number: error recovery conjures
// tokens (`<missing INT>`), and an exception the code raises ends both
// parsers' parse (the errors ANTLR reported before reach its listeners,
// galop's are lost with the parse). ANTLR tests a predicate with
// `if not <predicate>:`, so one with `and` or `or` needs parentheses.
grammar Code;

@header {
# trace records what the actions of the grammar saw, in order.
trace = []


def tr(*parts):
    trace.append(" ".join(repr(p) if isinstance(p, str) else str(p) for p in parts))


def hidden(ts):
    return "None" if ts is None else "|".join(t.text for t in ts)


def calc(op, a, b):
    if op == "*":
        return a * b
    return 0 if b == 0 else int(a / b)
}

@parser::members {
# plus says whether `+` may join expressions; a `plus` statement flips it.
plus = True

def kws(self):
    """The identifiers the kw statements declared so far."""
    if not hasattr(self, "_kws"):
        self._kws = set()
    return self._kws

def la(self, i):
    """The text of the token i ahead, or behind for i < 0."""
    t = self._input.LT(i)
    return "" if t is None or t.text is None else t.text

def adjacent(self):
    """Whether the token before the current one ends where it starts."""
    a = self._input.LT(-1)
    b = self.getTokenStream().LT(1)
    return a is not None and b is not None and a.stop + 1 == b.start

def tp(self, i, r):
    """Records that predicate i was evaluated, and returns r."""
    tr("tp", i, r)
    return r

def where(self):
    """The position of the parser: its state, rule and next token."""
    t = self.getCurrentToken()
    return "%d %s %s@%d:%d#%d la=%d idx=%d" % (self.state, self.ruleNames[self._ctx.getRuleIndex()], t.text, t.line,
        t.column, t.tokenIndex, self._input.LA(1), self._input.index)
}

prog[level] returns [count] locals [seen=0]
@init {tr("prog init", $level, self.where()); total = 0}
@after {tr("prog after", $count, $seen, total, None if $stop is None else $stop.text, $start.text, $text)}
    : (s=stmt[$level + 1] {
$seen += 1
total += $s.n or 0
$count = ($count or 0) + ($s.n or 0)
tr("stmt", $s.n, $s.text, None if $s.start is None else $s.start.text, None if $s.stop is None else $s.stop.text, $s.ctx.getChildCount(), self.where())
})* EOF
    ;

stmt[d] returns [n=0]
    : ID '=' e=expr ';' {
$n = $e.v
tr("assign", $ID.text, $e.v, $d, $ID.line, $ID.pos, $ID.index, $ID.type, $ID.channel, None if $e.start is None else $e.start.text)
} # Assign
    | 'print' ids+=ID (',' ids+=ID)* ';' {
$n = len($ids)
tr("print", len($ids), $ctx.getText(), $ID.text, "|".join(t.text for t in $ids))
} # Print
    | '{' {tr("block", $d, $prog::level); count = 0} (inner+=stmt[$d + 1] {count += 1})* '}' {
$n = len($inner)
tr("inner", ",".join(str(c.n) for c in $inner), count)
$prog::level = $prog::level + 1
} # Block
    | INT ';' {
$n = $INT.int
tr("int", $INT.int, $INT.type, $INT.index, $INT.text, hidden(self._input.getHiddenTokensToLeft($INT.index)),
    hidden(self.getTokenStream().getHiddenTokensToRight($INT.index, 1)), self._input.getText($ctx.start, $INT),
    self._input.getText($INT.index - 2, $INT.index + 2), len(self._input.tokens))
} # Num
    | 'call' name[$d] ';' {
$n = $name.size
tr("call", $name.text, $name.size, None if $name.stop is None else $name.stop.text, None if $name.start is None else $name.start.text)
} # Call
    | 'pass' INT name[$INT.int if $INT.text.isdigit() else -1] ';' {$n = $name.size} # Pass
    | 'twice' list name[$list.ctx.getChildCount() + $d] ';' {$n = $name.size} # Twice
    | 'kw' ID ';' {self.kws().add($ID.text or "")} # Kw
    | 'plus' ';' {self.plus = not self.plus} # Flip
    | {self.la(1) in self.kws()}? ID expr? ';' {tr("cmd", $ID.text)} # Cmd
    | 'if' expr stmt[$d] ('else' stmt[$d])? # If
    | 'small' v=INT {($v.text.isdigit() and int($v.text) > 2)}?<fail='too\tsmall \'n\' \u00e9 \\'> ';' # Small
    | 'even' w=INT {($w.text.isdigit() and $w.int % 2 == 0)}?<fail={"odd " + $w.text}> ';' # Even
    | 'words' ({self.la(1) != "stop"}? ID | INT)+ ID? ';' # Words
    | 'tags' tag[1] tag[0] ';' # Tags
    | 'after' {tr("before")} {self.plus}? ID ';' # After
    | ID '.' {self.adjacent()}? ID ';' # Dot
    | ID '.' ID ID ';' # Spaced
    | 'plist' list {tr("list")} ';' # PList
    | 'plist' list {self.plus}? ID ';' # PItem
    | 'cone' cc ';' # COne
    | 'dtwo' cc 'end' ';' # DTwo
    | 'cthree' cd ';' # CThree
    | 'dfour' cd 'end' ';' # DFour
    | 'cfive' ce ';' # CFive
    | 'dsix' ce 'end' ';' # DSix
    | 'deep' {$d > 1}? ID ';' {self.notifyErrorListeners("deep z " + str($d))} # Deep
    | 'yell' ID ';' {
if $ID.text == "bad":
    self.notifyErrorListeners("bad y", $ID, None)
} # Yell
    | 'ord' (oa | ID) ';' # Ord
    | 'ors' (og | ID) ';' # Ors
    | 'orh' (oh | ID) ';' # Orh
    ;

// Ord's decision conjoins oa's, ob's and oc's predicates, Ors's disjoins
// og's, and Orh's disjoins a conjunction of two of oh's and its third:
// ANTLR's AND and OR evaluate their operands in the order of a Python set,
// which tp's trace shows (ob's, oc's, oa's; og's second, third, first). A
// predicate's hash code is that of its rule and ANTLR's number of it, which
// the rules' order sets; a conjunction's hashes the string "AND" too, whose
// hash code changes from one process to the next (PYTHONHASHSEED), so Orh's
// order does.
og : {self.tp(4, False)}? ID | {self.tp(5, self.plus)}? ID | {self.tp(6, False)}? ID ;
oh : ({self.tp(7, False)}? {self.tp(8, True)}? | {self.tp(9, self.plus)}?) ID ;
oa : {self.tp(1, self.plus)}? ob ;
ob : {self.tp(2, True)}? oc ;
oc : {self.tp(3, not self.plus)}? ID ;

name[d] returns [size]
@init {tr("name init", $d)}
@after {tr("name after", $d, $size, None if $stop is None else $stop.text, $text, ">".join(self.getRuleInvocationStack()), self._ctx.depth())}
    : first=ID (seps+=('.' | ':') rest+=ID)* {
$size = len($rest) + $d
tr("name", $first.text, $size, "".join(t.text for t in $seps))
}
    ;

// cc's decision is an SLL conflict that full-context prediction settles,
// with the predicate evaluated there.
cc : {self.plus}? ID | ID 'end' ;

// cd's predicate reads the next token: full-context prediction evaluates it
// with the input where the decision starts.
cd : {self.la(1) != "end"}? ID | ID 'end' ;

// ce's conflict shows tokens past where it starts.
ce : {self.la(1) != ";"}? ID ID | ID ID 'end' ;

tag[k]
    : {$k > 0}? ID {tr("tag id", $k)}
    | ID INT
    | INT
    ;

list : ID (',' ID)* ;

expr returns [v=0]
    : a=expr op=('*' | '/') b=expr {$v = calc($op.text, $a.v, $b.v)} {tr("muldiv", $op.text, $a.v, $b.v, self.precpred(self._ctx, 2))} # MulDiv
    | a=expr '+' {self.plus}? b=expr {$v = $a.v + $b.v} {tr("add", $a.v, $b.v)} # Add
    | a=expr '=' b=expr {self.notifyErrorListeners("did you mean '=='?")} {$v = $b.v} # Eq
    | 'let' ID expr {$v = $expr.v} # Let
    | INT {$v = $INT.int} # Lit
    | {self.la(1) not in self.kws()}? ID {$v = len($ID.text or "")} # Var
    | '(' expr ')' {
$v = $expr.v
tr("paren", $expr.v, $expr.text)
} # Paren
    ;

INT : [0-9]+ ;
ID : [a-z]+ ;
WS : [ \t\r\n]+ -> skip ;
COMMENT : '#' ~[\r\n]* -> channel(HIDDEN) ;
