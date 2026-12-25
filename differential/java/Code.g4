// Code in parser and lexer rules, for galop's Java parsers against ANTLR's
// Java target: //differential/typescript's Code.g4 with its code in Java.
// Rule arguments, return values, locals, @init and @after, embedded actions,
// every kind of attribute reference, and semantic predicates that decide
// alternatives (in the decision's own rule and in rules it calls, before and
// after the decision's first token, past an action, reading the rule's
// attributes, the tokens around them or the parser's state, inside a loop
// and a left-recursive rule, with and without a fail option, in SLL and in
// full-context prediction). Actions change what the predicates read as the
// parse goes, and record what they saw in trace. The lexer has code too
// (lexer actions and a predicate), which the parser's code reads through the
// tokens. The entry rule, file, takes no arguments, so that a test can call
// it as it calls any grammar's. prog's @init declares locals named like the
// parameters of galop's methods the code runs in, and tag's argument is
// named like a parameter of galop's static entry methods. Loc, Shadow, Arg,
// Lim and Blk declare locals in one action that later code in their scope
// names (actions, a predicate checked in the rule, a fail option, call
// arguments), some named like a member, which code outside their scope and
// prediction's evaluation of the predicate read; Arg and tag name their
// rule's argument by its bare name; expr's @init declares a local its
// left-recursive alternatives count with.
grammar Code;

@lexer::members {
/** hexes counts the hexadecimal numbers read so far. */
int hexes = 0;
}

@parser::members {
/** trace records what the grammar's actions saw, in order. */
public final List<String> trace = new ArrayList<>();

/** keywords are the identifiers the `kw` statements declared so far. */
java.util.Set<String> keywords = new java.util.HashSet<>();

/** plus says whether `+` may join expressions; a `plus` statement flips it. */
boolean plus = true;

/** tr records parts, strings quoted. */
void tr(Object... parts) {
  StringBuilder b = new StringBuilder();
  for (Object p : parts) {
    if (b.length() > 0) {
      b.append(' ');
    }
    b.append(p instanceof String ? "\"" + ((String) p).replace("\\", "\\\\").replace("\"", "\\\"") + "\"" : String.valueOf(p));
  }
  trace.add(b.toString());
}

/** tp records that predicate i was evaluated, and returns r. */
boolean tp(int i, boolean r) {
  tr("tp", i, r);
  return r;
}

/** txt is a token's text, or null. */
static String txt(Token t) {
  return t == null ? null : t.getText();
}

/** hidden joins the tokens' texts. */
static String hidden(List<Token> ts) {
  if (ts == null) {
    return "null";
  }
  StringBuilder b = new StringBuilder();
  for (Token t : ts) {
    b.append(b.length() > 0 ? "|" : "").append(t.getText());
  }
  return b.toString();
}

/** sizes joins the statements' n. */
static String sizes(List<StmtContext> cs) {
  StringBuilder b = new StringBuilder();
  for (StmtContext c : cs) {
    b.append(b.length() > 0 ? "," : "").append(c.n);
  }
  return b.toString();
}

/** num is a number's value; recovery's made-up `<missing INT>` is none. */
static int num(String text) {
  try {
    return Integer.parseInt(text);
  } catch (NumberFormatException e) {
    return Integer.MIN_VALUE;
  }
}

static int calc(String op, int a, int b) {
  if ("*".equals(op)) {
    return a * b;
  }
  return b == 0 ? 0 : a / b;
}

/** la is the text of the token i ahead, or behind for i < 0. */
String la(int i) {
  Token t = _input.LT(i);
  return t == null || t.getText() == null ? "" : t.getText();
}

/** adjacent says the token before the current one ends where it starts. */
boolean adjacent() {
  Token a = _input.LT(-1);
  Token b = getTokenStream().LT(1);
  return a != null && b != null && a.getStopIndex() + 1 == b.getStartIndex();
}

/** where describes the parser's position: its state, rule and next token. */
String where() {
  Token t = getCurrentToken();
  return getState() + " " + getRuleNames()[_ctx.getRuleIndex()] + " " + t.getText() + "@" + t.getLine() + ":" +
      t.getCharPositionInLine() + "#" + t.getTokenIndex() + " la=" + _input.LA(1);
}
}

file : prog[1] ;

prog[int level] returns [int count] locals [int seen = 0]
@init { int n = $level; int rule = n + 1; ParserRuleContext ctx = $ctx; tr("prog init", $level, where(), rule, ctx.toString(), ((BufferedTokenStream) _input).getTokens(0, 0).size()); }
@after { tr("prog after", $count, $seen, txt($stop), $start.getText(), $text); }
    : (s=stmt[$level + 1] {
        $seen++; $count = $count + $s.n; tr("stmt", $s.n, $s.text, txt($s.start), txt($s.stop), $s.ctx.getChildCount(), where());
    })* EOF
    ;

stmt[int d] returns [int n = 0]
    : ID '=' e=expr ';' { $n = $e.v;
        tr("assign", $ID.text, $e.v, $d, $ID.line, $ID.pos, $ID.index, $ID.type, $ID.channel, txt($e.start)); } # Assign
    | 'print' ids+=ID (',' ids+=ID)* ';' { List<Token> ids = $ids; $n = ids.size();
        tr("print", ids.size(), $ctx.getText(), $ID.text, hidden(ids)); } # Print
    | '{' { tr("block", $d, $prog::level); } (inner+=stmt[$d + 1])* '}' { List<StmtContext> inner = $inner; $n = inner.size(); tr("inner", sizes(inner));
        $prog::level = $prog::level + 1; } # Block
    | INT ';' { $n = $INT.int;
        tr("int", $INT.int, $INT.type, $INT.index, $INT.text, hidden(((BufferedTokenStream) _input).getHiddenTokensToLeft($INT.index)),
            hidden(((BufferedTokenStream) getTokenStream()).getHiddenTokensToRight($INT.index, 1)), _input.getText($ctx.start, $INT),
            _input.getText(Interval.of($INT.index - 2, $INT.index + 2))); } # Num
    | 'call' name[$d] ';' { $n = $name.size;
        tr("call", $name.text, $name.size, txt($name.stop), txt($name.start)); } # Call
    | 'pass' INT name[num($INT.text)] ';' { $n = $name.size; } # Pass
    | 'twice' list name[$list.ctx.getChildCount() + $d] ';' { $n = $name.size; } # Twice
    | 'kw' ID ';' { keywords.add($ID.text); } # Kw
    | 'plus' ';' { plus = !plus; } # Flip
    | {keywords.contains(la(1))}? ID expr? ';' { tr("cmd", $ID.text); } # Cmd
    | 'if' expr stmt[$d] ('else' stmt[$d])? # If
    | 'small' v=INT {num($v.text) > 2}?<fail='too\tsmall \'n\' \u00e9 \\'> ';' # Small
    | 'even' w=INT {num($w.text) % 2 == 0}?<fail={"odd " + $w.text}> ';' # Even
    | 'words' ({!la(1).equals("stop")}? ID | INT)+ ID? ';' # Words
    | 'tags' tag[1] tag[0] ';' # Tags
    | 'after' { tr("before"); } {plus}? ID ';' # After
    | ID '.' {adjacent()}? ID ';' # Dot
    | ID '.' ID ID ';' # Spaced
    | 'plist' list { tr("list"); } ';' # PList
    | 'plist' list {plus}? ID ';' # PItem
    | 'cone' cc ';' # COne
    | 'dtwo' cc 'end' ';' # DTwo
    | 'cthree' cd ';' # CThree
    | 'dfour' cd 'end' ';' # DFour
    | 'cfive' ce ';' # CFive
    | 'dsix' ce 'end' ';' # DSix
    | 'deep' {$d > 1}? ID ';' { notifyErrorListeners("deep z " + $d); } # Deep
    | 'yell' ID ';' { if ("bad".equals($ID.text)) { notifyErrorListeners($ID, "bad y", null); } } # Yell
    | 'ord' (oa | ID) ';' # Ord
    | 'ors' (og | ID) ';' # Ors
    | 'loc' { int k = $d, k0 = 2; String word = "w" + k0; int[] arr = {1, 2}; int m[] = {3}, unused = 0;
        java.util.Map<String, java.util.List<Integer>> seen = new java.util.HashMap<>();
        java.util.function.IntUnaryOperator inc = (k1) -> k1 + 1; } ID { k = k + arr[0] + m[0]; seen.put($ID.text, new ArrayList<>()); tr("loc", k, word, arr.length); }
        (',' { final int j = inc.applyAsInt(k); } ID { seen.computeIfAbsent($ID.text, (x) -> new ArrayList<>()).add(j); tr("loc item", j, k); k++; })* ';'
        { tr("loc end", k, seen.keySet().size(), word.length()); } # Loc
    | 'shadow' { boolean plus = false; } ID {!plus}? ';' { tr("shadow", plus); } # Shadow
    | 'arg' { int base = d * 10; } name[base + 1] ';' { tr("arg", base, $name.size); } # Arg
    | 'lim' { int lim = 3; } v=INT {num($v.text) < 3}?<fail={"over " + lim}> ';' { tr("lim", lim); } # Lim
    | 'blk' ( { boolean plus = false; String in = "in"; } ID { tr("blk", in, plus); } )? ';' { tr("blk out", plus); } # Blk
    ;

// Ord's decision conjoins oa's, ob's and oc's predicates, and Ors's
// disjoins og's: ANTLR's AND and OR evaluate their operands in the order of
// a hash set, which tp's trace shows.
oa : {tp(1, plus)}? ob ;
ob : {tp(2, true)}? oc ;
oc : {tp(3, !plus)}? ID ;
og : {tp(4, false)}? ID | {tp(5, plus)}? ID ;

name[int d] returns [int size]
@init { tr("name init", $d); }
@after { tr("name after", $d, $size, txt($stop), $text, String.join(">", getRuleInvocationStack()), _ctx.depth()); }
    : first=ID (seps+=('.' | ':') rest+=ID)* { List<Token> rest = $rest; $size = rest.size() + $d;
        tr("name", $first.text, $size, hidden($seps)); }
    ;

// cc's decision is an SLL conflict that full-context prediction settles,
// with the predicate evaluated there.
cc : {plus}? ID | ID 'end' ;

// cd's predicate reads the next token: full-context prediction evaluates it
// with the input where the decision starts.
cd : {!la(1).equals("end")}? ID | ID 'end' ;

// ce's conflict shows tokens past where it starts.
ce : {!la(1).equals(";")}? ID ID | ID ID 'end' ;

tag[int src]
    : {$src > 0}? ID { tr("tag id", $src, src); }
    | ID INT
    | INT
    ;

list : ID (',' ID)* ;

expr returns [int v = 0]
@init { int ops = 0; }
    : a=expr op=('*' | '/') b=expr { $v = calc($op.text, $a.v, $b.v); ops++;
        tr("muldiv", $op.text, $a.v, $b.v, precpred(_ctx, 2), ops); } # MulDiv
    | a=expr '+' {plus}? b=expr { $v = $a.v + $b.v; ops++;
        tr("add", $a.v, $b.v, ops); } # Add
    | a=expr '=' b=expr { notifyErrorListeners("did you mean '=='?"); $v = $b.v; } # Eq
    | 'let' ID expr { $v = $expr.v; } # Let
    | INT { $v = $INT.int; } # Lit
    | {!keywords.contains(la(1))}? ID { $v = $ID.text.length(); } # Var
    | '(' expr ')' { $v = $expr.v;
        tr("paren", $expr.v, $expr.text); } # Paren
    ;

INT : [0-9]+ ;
// A hexadecimal number is an INT whose text a lexer action rewrites to its
// decimal value; the lexer counts them in a member.
HEX : '0x' [0-9a-f]+ { hexes++; setText(String.valueOf(Integer.parseInt(getText().substring(2), 16))); } -> type(INT) ;
// A '$' at the start of a line is skipped; elsewhere it is an error.
DOLLAR : {getCharPositionInLine() == 0}? '$' -> skip ;
ID : [a-z]+ ;
WS : [ \t\r\n]+ -> skip ;
COMMENT : '#' ~[\r\n]* -> channel(HIDDEN) ;
