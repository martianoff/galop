// The TypeScript target's native API as docs/api/typescript.md documents it,
// called on Calc.g4's parser: every documented name and signature. It is
// compiled with tsc --strict against galop's calc_parser.ts, so a renamed or
// removed name, or a changed type, fails the build; run under Node.js, it
// fails when a name stops doing what the reference says.

import {
  ALT_Assign, ALT_NAMES, AssignNode, CalcListener, CalcVisitor, DEFAULT_CHANNEL, DEFAULT_MODE, EOF, ExprNode, FAILED_PREDICATE,
  HIDDEN_CHANNEL, HiddenToken, ID, INPUT_MISMATCH, LABEL_stat_target, LITERAL_NAMES, LexError, LexerModeError,
  NO_VIABLE_ALT, Node, ParseError, PrintNode, ProgNode, RULE_NAMES, RULE_prog, RULE_stat, SYMBOLIC_NAMES, StatNode,
  T__0, T__1, Terminal, Token, Tokens, lex, mergeErrors, parseProg, parseProgWithRecovery, parseStat, tokenName, walk,
} from "./calc_parser.js";

const SRC = "x = 1; print x, 2;";

function check(ok: boolean, what: string): void {
  if (!ok) {
    throw new Error("calc_api: " + what);
  }
}

function same<T>(got: T, want: T, what: string): void {
  check(JSON.stringify(got) === JSON.stringify(want), `${what}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
}

function lexer(): void {
  const ts: Tokens = lex(SRC);
  same(ts.length, 10, "length");
  same(ts.types[9], EOF, "EOF");
  same([ts.starts[0], ts.ends[0], ts.lines[0], ts.columns[0]], [0, 1, 1, 0], "positions");
  same([ts.src === SRC, ts.stopped], [true, false], "src and stopped");
  const tok: Token = ts.token(0);
  same([tok.type, tok.start, tok.end, tok.line, tok.column], [ID, 0, 1, 1, 0], "token");
  same(ts.text(0), "x", "text");
  // No channel of Calc.g4 holds tokens.
  const hidden: HiddenToken[] = ts.hiddenBefore(1);
  same([ts.hidden.length, hidden.length], [0, 0], "hidden");
  const hiddenText: (i: number) => string = ts.hiddenText;
  check(typeof hiddenText === "function", "hiddenText");
  same([DEFAULT_CHANNEL, HIDDEN_CHANNEL], [0, 1], "channels");
  same([tokenName(ID), tokenName(T__0)], ["ID", "'='"], "tokenName");
  same([LITERAL_NAMES[T__0], SYMBOLIC_NAMES[ID]], ["'='", "ID"], "names");

  same(DEFAULT_MODE, 0, "DEFAULT_MODE");
  const at = lex("y", 3, 7, DEFAULT_MODE);
  same([at.lines[0], at.columns[0]], [3, 7], "line and column");
  const bad = lex("x = 1 # 2;");
  const err: LexError = bad.errors[0];
  same([bad.errors.length, err.line, err.column, err.msg], [1, 1, 6, "token recognition error at: '#'"], "LexError");
  same(err.toString(), "line 1:6 token recognition error at: '#'", "LexError.toString");
  same(bad.errorAt, [3], "errorAt");
  const stop = lex("x = 1 # 2;", 1, 0, 0, true);
  same([stop.stopped, stop.types[stop.length - 1]], [true, EOF], "stopAtError");
  const modeError: LexerModeError | null = null;
  check(modeError === null && LexerModeError.prototype instanceof Error, "LexerModeError");
}

// positions: a token's start, end and column, a tree terminal's column and
// an error's column count code points, as ANTLR's do, also past the Basic
// Multilingual Plane, where a code point is two UTF-16 units.
function positions(): void {
  const src = "\u{1F3AE}x = 1; print \u{1F600}x;";
  const ts = lex(src);
  same([ts.starts[0], ts.ends[0], ts.columns[0], ts.text(0)], [1, 2, 1, "x"], "x after an astral code point");
  same([ts.starts[4], ts.ends[4], ts.columns[4], ts.text(4)], [8, 13, 8, "print"], "print");
  same([ts.starts[5], ts.ends[5], ts.columns[5], ts.text(5)], [15, 16, 15, "x"], "x after another");
  same([ts.starts[7], ts.ends[7], ts.columns[7]], [17, 17, 17], "EOF");
  const tok: Token = ts.token(5);
  same([tok.start, tok.end, tok.column], [15, 16, 15], "token");
  same(ts.errors.map((e) => [e.line, e.column]), [[1, 0], [1, 14]], "LexError columns");
  const [prog] = parseProgWithRecovery(ts);
  const print = (prog.children[1] as Node).children[0] as Terminal;
  same([print.column, print.text], [8, "print"], "terminal");
  const [, errs] = parseProgWithRecovery(lex("\u{1F3AE}x = ;"));
  same(errs.map((e) => [e.line, e.column]), [[1, 5]], "ParseError column");
}

function parser(): void {
  const prog: ProgNode = parseProg(lex(SRC));
  check(prog instanceof Node, "ProgNode extends Node");
  same([prog.rule, prog.ruleName, prog.alt], [RULE_prog, "prog", 0], "rule");
  same(RULE_NAMES[RULE_stat], "stat", "RULE_NAMES");
  // As in ANTLR, the root stops at the last token before EOF.
  same([prog.start, prog.stop, prog.childCount, prog.children.length], [0, 8, 3, 3], "span and children");
  same([prog.parent, prog.getChild(5)], [null, null], "parent and getChild");
  same(prog.getText(), "x=1;printx,2;<EOF>", "getText");
  same(
    prog.toStringTree(),
    "(prog (stat x = (expr (term (factor (primary 1)))) ;) " +
      "(stat print (expr (term (factor (primary x)))) , (expr (term (factor (primary 2)))) ;) <EOF>)",
    "toStringTree",
  );
  check(prog.tree !== null && typeof prog.index === "number", "tree and index");

  const stats: StatNode[] = prog.stat();
  same(stats.length, 2, "stat()");
  const assign = prog.stat(0);
  check(assign instanceof AssignNode && assign instanceof StatNode, "AssignNode");
  if (!(assign instanceof AssignNode)) {
    return;
  }
  same([assign.alt, ALT_Assign, ALT_NAMES[RULE_stat][assign.alt]], [1, 1, "Assign"], "labeled alternative");
  same(typeof LABEL_stat_target, "number", "LABEL_stat_target");
  same(assign.parent?.index, prog.index, "parent");
  const target: Terminal | null = assign._target;
  check(target !== null, "_target");
  same([target!.type, target!.text, target!.getText(), target!.line, target!.column], [ID, "x", "x", 1, 0], "Terminal");
  same([target!.index, target!.isError, target!.toStringTree()], [0, false, "x"], "Terminal index");
  same(assign.ID()?.getText(), "x", "ID()");
  const value: ExprNode | null = assign._value;
  same(value?.getText(), assign.expr()?.getText(), "_value");

  const print = prog.stat(1);
  check(print instanceof PrintNode, "PrintNode");
  if (print instanceof PrintNode) {
    const args: ExprNode[] = print._args;
    same(args.map((a) => a.getText()), ["x", "2"], "_args");
    same(print.expr(1)?.getText(), "2", "expr(i)");
    same(print.expr().length, 2, "expr()");
  }
  same(prog.EOF()?.getText(), "<EOF>", "EOF()");
  same(parseStat("y = 2;").getText(), "y=2;", "parseStat");
}

function errors(): void {
  const tokens = lex("x = ; print 1 # ;");
  let err: ParseError | null = null;
  try {
    parseProg(tokens);
  } catch (e) {
    err = e as ParseError;
  }
  check(err instanceof ParseError, "ParseError");
  same([err!.line, err!.column, err!.token, err!.kind], [1, 4, 2, INPUT_MISMATCH], "ParseError fields");
  same(err!.msg, "mismatched input ';' expecting {'-', '(', ID, INT}", "msg");
  same([NO_VIABLE_ALT, INPUT_MISMATCH, FAILED_PREDICATE], [1, 2, 3], "kinds");

  const [root, errs]: [ProgNode, ParseError[]] = parseProgWithRecovery(tokens);
  same([root.stat().length, errs.length, errs[0].msg], [2, 1, err!.msg], "parseProgWithRecovery");
  const e = errs[0];
  check(e.node >= 0 && e.expected.length === 4, "node and expected");
  const rest: number[] = [e.kids, e.read, e.start, e.lexed];
  same(rest.length, 4, "kids, read, start, lexed");
  const merged: { line: number; column: number; msg: string }[] = mergeErrors(tokens, root, errs);
  same(
    merged.map((m) => `${m.line}:${m.column} ${m.msg}`),
    ["1:4 mismatched input ';' expecting {'-', '(', ID, INT}", "1:14 token recognition error at: '#'"],
    "mergeErrors",
  );
}

// Targets records the assignments' targets and counts what it walks.
class Targets extends CalcListener {
  targets: string[] = [];
  rules = 0;
  terminals = 0;

  enterEveryRule(node: Node): void {
    this.rules++;
  }

  visitTerminal(node: Terminal): void {
    this.terminals++;
  }

  enterAssign(node: AssignNode): void {
    this.targets.push(node._target!.text);
  }
}

// Printer gives the assignments' targets.
class Printer extends CalcVisitor<string> {
  protected defaultResult(): string {
    return "";
  }

  protected aggregateResult(aggregate: string, nextResult: string): string {
    return aggregate + nextResult;
  }

  visitTerminal(node: Terminal): string {
    return "";
  }

  visitAssign(node: AssignNode): string {
    return node._target!.text + ";";
  }
}

function listenerAndVisitor(): void {
  const prog = parseProg("x = 1; y = 2; print x;");
  const listener = new Targets();
  walk(listener, prog);
  same([listener.targets, listener.rules, listener.terminals], [["x", "y"], 16, 12], "listener");
  const base = new CalcListener();
  base.exitEveryRule(prog);
  base.enterProg(prog);
  base.exitProg(prog);
  const printer = new Printer();
  same(printer.visit(prog), "x;y;", "visitor");
  same(printer.visitChildren(prog), "x;y;", "visitChildren");
  same(printer.visitProg(prog), "x;y;", "visitProg");
  const eof = prog.EOF();
  same(eof === null ? "" : printer.visitErrorNode(eof), "", "visitErrorNode");
}

lexer();
positions();
parser();
errors();
listenerAndVisitor();
same(T__1, 2, "T__1");
console.log("calc_api: ok");
