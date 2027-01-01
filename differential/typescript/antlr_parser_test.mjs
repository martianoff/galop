// Checks galop's antlr-flavor TypeScript lexer and parser against the ones
// ANTLR's TypeScript target generates, on ANTLR's JavaScript runtime (the
// `antlr4` npm package).
//
// Usage: node antlr_parser_test.mjs <dir> <grammar name> <galop base>
// <start rule> <samples> [<input file> | @<list> ...]
//
// <dir> holds ANTLR's lexer, parser, listener and visitor compiled to
// JavaScript (<grammar name>Lexer.js, <grammar name>Parser.js, and the
// listener and visitor named as ANTLR names them), and galop's antlr flavor
// (<galop base>GalopLexer.js, <galop base>GalopParser.js), whose parser
// imports ANTLR's. The inputs are the galop-sample sentences in <samples>,
// mutants of them (a token's text removed, duplicated or swapped with the
// next one's), the sentences joined in pairs, and the input files.
//
// ANTLR's parser reads ANTLR's lexer's tokens and galop's galop's lexer's,
// each with a parse listener and error listeners on the lexer and the parser.
// The two must give the same:
//
//   - parse listener events (enterEveryRule, exitEveryRule, visitTerminal,
//     visitErrorNode), with the lexer's and the parser's errors among them, in
//     order: each error's position, message, exception, offending token, and
//     the parser's state and expected tokens (getExpectedTokens);
//   - tree: every context's class, start and stop tokens, invoking state,
//     exception, fields (labels among them), and children, tokens and error
//     tokens alike (made-up ones included); and its toStringTree;
//   - an exception: its class, offending token and state, expected tokens
//     (getExpectedTokens, which reads ANTLR's ATN at that state through the
//     contexts' invoking states), and, for "no viable alternative", start
//     token;
//   - events of ANTLR's ParseTreeWalker walking the tree with the grammar's
//     listener, and the visits of the grammar's visitor;
//   - token stream position after the parse, the parser's state, and its
//     number of syntax errors.
//
// The same holds without a parse listener, where galop builds the contexts
// directly when the parse has no errors. galop's parse<Start> method must
// report all of the lexer's errors, as ANTLR's lexer reports them lexing the
// whole input, and then throw the first syntax error ANTLR reports (its
// offending token and message), or, without one, return the same tree. With BailErrorStrategy, both must
// throw the same, after the same errors, with the same exception set on the
// contexts (as the strategy's recover or recoverInline leaves it).
//
// Where ANTLR reports an error, ANTLR parses again as in a fresh process
// (see parser_test.mjs), which is what galop parses as.
//
// With --args=<JSON array>, the start rule is called with those arguments,
// for a grammar with code in its parser rules, whose antlr flavor parser is
// ANTLR's with galop's parse<Rule> methods.
//
// With --negated-sets, the runtime's IntervalSet.removeRange is corrected, as
// in parser_test.mjs: galop's parse has the correct `~` sets (the known
// difference in docs/DESIGN.md), and ANTLR's contexts both parsers build
// read the runtime's. --none-valid is as in parser_test.mjs.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import {
  BailErrorStrategy,
  CharStreams,
  CommonTokenStream,
  DFA,
  ErrorListener,
  FailedPredicateException,
  InputMismatchException,
  Interval,
  IntervalSet,
  NoViableAltException,
  ParserRuleContext,
  ParseTreeWalker,
  TerminalNode,
} from "antlr4";
import * as runtime from "antlr4";

const argv = process.argv.slice(2);
// --mutant-rounds=A-B makes rounds A to B of mutants of the sentences, round r
// from seed r, where round 1 alone is the default (as in parser_test.mjs).
const [firstRound, lastRound] = (argv.find((a) => a.startsWith("--mutant-rounds="))?.split("=")[1] ?? "1-1").split("-").map(Number);
const [dir, grammar, base, start, samplePath, ...files] = argv.filter((a) => !a.startsWith("--"));
// args are the start rule's arguments.
const args = JSON.parse(argv.find((a) => a.startsWith("--args="))?.slice("--args=".length) ?? "[]");
if (argv.includes("--negated-sets")) {
  // IntervalSet.removeRange corrected: it removes the interval v (its stop
  // exclusive) from each interval it overlaps.
  IntervalSet.prototype.removeRange = function (v) {
    if (this.intervals === null) {
      return;
    }
    const out = [];
    for (const i of this.intervals) {
      if (v.stop <= i.start || v.start >= i.stop) {
        out.push(i);
        continue;
      }
      if (i.start < v.start) {
        out.push(new Interval(i.start, v.start));
      }
      if (v.stop < i.stop) {
        out.push(new Interval(v.stop, i.stop));
      }
    }
    this.intervals = out;
  };
}
const load = async (name) => import(pathToFileURL(join(dir, name + ".js")).href);
const Lexer = (await load(grammar + "Lexer")).default;
const Parser = (await load(grammar + "Parser")).default;
const GalopLexer = (await load(base + "GalopLexer")).default;
const galopModule = await load(base + "GalopParser");
const GalopParser = galopModule.default;
// apiName is the grammar's name as ANTLR names its listener and visitor.
const apiName = Parser.prototype.grammarFileName.replace(/\.g4$/, "");
const Listener = (await load(apiName + "Listener")).default;
const Visitor = (await load(apiName + "Visitor")).default;
const LexerNoViableAltException = runtime.default.error.LexerNoViableAltException;

const show = (x) => JSON.stringify(x);

// The module re-exports ANTLR's parser module.
const problems = [];
for (const name of Object.keys(await load(grammar + "Parser"))) {
  if (name !== "default" && galopModule[name] === undefined) {
    problems.push("galop's module does not export " + name);
  }
}

// tok is a token as the comparison sees it.
const tok = (t) => t === null || t === undefined ? null : [t.type, t.text, t.tokenIndex, t.start, t.stop, t.line, t.column, t.channel];

// kindOf names an exception's class: the runtime's class names are
// minified.
function kindOf(e) {
  for (const [name, cls] of [
    ["NoViableAltException", NoViableAltException],
    ["InputMismatchException", InputMismatchException],
    ["FailedPredicateException", FailedPredicateException],
    ["LexerNoViableAltException", LexerNoViableAltException],
  ]) {
    if (e instanceof cls) {
      return name;
    }
  }
  return e === null || e === undefined ? null : "other " + e.constructor.name;
}

// expected is the token types f() gives, a getExpectedTokens.
function expected(f) {
  try {
    const set = f();
    return set === null ? null : set.toString();
  } catch (x) {
    // A state that is not ANTLR's can make it fail.
    return "throws " + x;
  }
}

function exc(e) {
  if (e === null || e === undefined) {
    return null;
  }
  return [kindOf(e), tok(e.offendingToken), e.offendingState, expected(() => e.getExpectedTokens()),
    tok(e instanceof NoViableAltException ? e.startToken : null)];
}

// Trace records a parse's listener events.
class Trace {
  constructor(out) {
    this.out = out;
  }
  enterEveryRule(ctx) {
    this.out.push(["enter", ctx.constructor.name, tok(ctx.start)]);
  }
  exitEveryRule(ctx) {
    this.out.push(["exit", ctx.constructor.name, tok(ctx.stop)]);
  }
  visitTerminal(node) {
    this.out.push(["terminal", tok(node.symbol)]);
  }
  visitErrorNode(node) {
    this.out.push(["error node", tok(node.symbol)]);
  }
}

// Errors records errors among the listener events.
class Errors extends ErrorListener {
  constructor(out, who) {
    super();
    this.out = out;
    this.who = who;
  }
  syntaxError(recognizer, symbol, line, column, msg, e) {
    if (this.who === "parser") {
      this.out.push([this.who, line, column, msg, exc(e), tok(symbol), recognizer.state,
        expected(() => recognizer.getExpectedTokens())]);
    } else {
      this.out.push([this.who, line, column, msg, kindOf(e), tok(symbol)]);
    }
  }
}

const isError = (e) => e[0] === "lexer" || e[0] === "parser";

// The context fields the tree comparison leaves out, or compares otherwise;
// and the temporary field of a list label's set match (__tset<n>), which
// galop leaves unset (the known difference in docs/DESIGN.md).
const SKIP = new Set(["parser", "parentCtx", "children", "start", "stop", "exception", "invokingState"]);
const TSET = /^__tset[0-9]+$/;

// ref is a field's value: a token, a context by class and span, or a value.
function ref(v) {
  if (v === null || v === undefined || typeof v !== "object") {
    return v === undefined ? null : v;
  }
  if (Array.isArray(v)) {
    return v.map(ref);
  }
  if (v instanceof ParserRuleContext) {
    return [v.constructor.name, tok(v.start), tok(v.stop)];
  }
  return tok(v);
}

// dump is a tree as the comparison sees it.
function dump(node) {
  if (node instanceof TerminalNode) {
    return [typeof node.isErrorNode === "function" && node.isErrorNode() ? "error" : "token", tok(node.symbol)];
  }
  const fields = {};
  for (const k of Object.keys(node).sort()) {
    if (!SKIP.has(k) && !TSET.test(k)) {
      fields[k] = ref(node[k]);
    }
  }
  return [node.constructor.name, tok(node.start), tok(node.stop), node.invokingState, exc(node.exception),
    fields, (node.children || []).map(dump)];
}

// firstDiff is the first place two dumps differ: the innermost tree.
function firstDiff(a, b) {
  if (show(a.slice(0, 6)) === show(b.slice(0, 6)) && a[6].length === b[6].length) {
    for (let i = 0; i < a[6].length; i++) {
      if (show(a[6][i]) !== show(b[6][i])) {
        return a[6][i].length === 7 && b[6][i].length === 7 ? firstDiff(a[6][i], b[6][i]) : [a[6][i], b[6][i]];
      }
    }
  }
  return [a.slice(0, 6).concat([a[6].length + " children"]), b.slice(0, 6).concat([b[6].length + " children"])];
}

// walked is what ANTLR's ParseTreeWalker tells the grammar's listener for
// tree, every method of it recording its name.
function walked(tree) {
  const out = [];
  const listener = new Listener();
  for (const name of Object.getOwnPropertyNames(Listener.prototype)) {
    if (name !== "constructor") {
      listener[name] = (x) => out.push(name + " " + x.getText());
    }
  }
  listener.visitTerminal = (t) => out.push("t " + t.getText());
  listener.visitErrorNode = (t) => out.push("e " + t.getText());
  ParseTreeWalker.DEFAULT.walk(listener, tree);
  return out;
}

// visited is what the grammar's visitor visits for tree: each method returns
// its name and its children's results.
function visited(tree) {
  class Recorder extends Visitor {
    visitChildren(ctx) {
      const out = [];
      for (const c of ctx.children || []) {
        out.push(c instanceof TerminalNode ? "t " + c.getText() : c.accept(this));
      }
      return out;
    }
  }
  for (const name of Object.getOwnPropertyNames(Visitor.prototype)) {
    if (/^visit[A-Z]/.test(name) && name !== "visitChildren") {
      Recorder.prototype[name] = function (ctx) {
        return [name].concat(this.visitChildren(ctx));
      };
    }
  }
  return tree.accept(new Recorder());
}

// Bail is BailErrorStrategy recording the exception it sets on the contexts.
class Bail extends BailErrorStrategy {
  constructor() {
    super();
    this.seen = [];
  }
  recover(recognizer, e) {
    try {
      super.recover(recognizer, e);
    } finally {
      this.seen.push(exc(recognizer._ctx.exception));
    }
  }
  recoverInline(recognizer) {
    try {
      return super.recoverInline(recognizer);
    } finally {
      this.seen.push(exc(recognizer._ctx.exception));
    }
  }
}

const method = (p) => typeof p[start] === "function" ? start : start + "_";

// parse is a parse of text with galop's classes or ANTLR's: its events, tree,
// toStringTree, walk, visits, stream position, parser state, syntax error
// count, how many tokens the stream read and how many it holds once filled;
// with bail, its errors, what it threw, the strategy's exception, and the
// stream's position and size, before and after filling it.
// Without listen, no parse listener: the events are the errors alone.
function parse(galop, text, bail = false, listen = true) {
  const out = [];
  const lexer = new (galop ? GalopLexer : Lexer)(CharStreams.fromString(text));
  lexer.removeErrorListeners();
  lexer.addErrorListener(new Errors(out, "lexer"));
  const stream = new CommonTokenStream(lexer);
  const parser = new (galop ? GalopParser : Parser)(stream);
  parser.removeErrorListeners();
  parser.addErrorListener(new Errors(out, "parser"));
  if (bail) {
    const strategy = new Bail();
    parser._errHandler = strategy;
    let thrown = null;
    try {
      parser[method(parser)](...args);
    } catch (e) {
      thrown = e instanceof runtime.RecognitionException ? kindOf(e) : e.constructor.name === "ParseCancellationException" ||
        Object.getPrototypeOf(e) === cancellation ? "cancelled" : "other " + e;
    }
    const at = [stream.index, stream.tokens.length];
    // Reading the stream on lexes the rest of the input, reporting the
    // lexer's errors after where the parse stopped.
    stream.fill();
    return show([out, thrown, strategy.seen, parser.state, at, stream.tokens.length]);
  }
  if (listen) {
    parser.addParseListener(new Trace(out));
  }
  const tree = parser[method(parser)](...args);
  const got = [out, dump(tree), tree.toStringTree(parser.ruleNames, parser), walked(tree), visited(tree),
    stream.index, parser.state, parser.syntaxErrorsCount, stream.tokens.length];
  // Reading the stream on lexes the rest of the input, reporting the lexer's
  // errors after where the parse stopped (into out).
  stream.fill();
  got.push(stream.tokens.length);
  return got;
}

// lexerErrors are the errors ANTLR's lexer reports lexing all of text.
function lexerErrors(text) {
  const out = [];
  const lexer = new Lexer(CharStreams.fromString(text));
  lexer.removeErrorListeners();
  lexer.addErrorListener(new Errors(out, "lexer"));
  new CommonTokenStream(lexer).fill();
  return out;
}

const firstMethod = "parse" + start[0].toUpperCase() + start.slice(1);
const GalopSyntaxError = galopModule[base + "GalopSyntaxError"];

// parseFirst is galop's parse<Start> of text: its errors and the tree, or
// the error it threw.
function parseFirst(text) {
  const out = [];
  const lexer = new GalopLexer(CharStreams.fromString(text));
  lexer.removeErrorListeners();
  lexer.addErrorListener(new Errors(out, "lexer"));
  const parser = new GalopParser(new CommonTokenStream(lexer));
  parser.removeErrorListeners();
  parser.addErrorListener(new Errors(out, "parser"));
  try {
    return [out, dump(parser[firstMethod](...args))];
  } catch (e) {
    if (!(e instanceof GalopSyntaxError)) {
      throw e;
    }
    return [out, [tok(e.token), e.msg, e.message]];
  }
}

// cancellation is the prototype of BailErrorStrategy's
// ParseCancellationException, whose class the runtime does not export.
const cancellation = (() => {
  const p = new Parser(new CommonTokenStream(new Lexer(CharStreams.fromString(""))));
  try {
    new BailErrorStrategy().recover(p, new InputMismatchException(p));
  } catch (e) {
    return Object.getPrototypeOf(e);
  }
  return null;
})();

// freshParse is ANTLR's parse as in a fresh process: with empty DFAs, which
// are put back after.
function freshParse(text, bail = false) {
  const saved = Parser.DecisionsToDFA;
  Parser.DecisionsToDFA = Parser._ATN.decisionToState.map((ds, i) => new DFA(ds, i));
  try {
    return parse(false, text, bail);
  } finally {
    Parser.DecisionsToDFA = saved;
  }
}

// samples are the sentences of a galop-sample file: each is its length in
// bytes on a line, then its text and a newline.
function samples(path) {
  const data = readFileSync(path);
  const out = [];
  let i = 0;
  while (i < data.length) {
    const j = data.indexOf(10, i);
    const n = Number(data.subarray(i, j).toString("ascii"));
    out.push(data.subarray(j + 1, j + 1 + n).toString("utf8"));
    i = j + 1 + n + 1;
  }
  return out;
}

// random is a small seeded generator (mulberry32), so the mutants are the
// same on every run.
function random(seed) {
  let a = seed >>> 0;
  return (n) => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return Math.floor((((t ^ (t >>> 14)) >>> 0) / 4294967296) * n);
  };
}

// mutants are each sentence with one token's text removed, duplicated or
// swapped with the next one's (ANTLR's lexer's default-channel tokens, whose
// spans count code points).
function mutants(sentences, rnd) {
  const out = [];
  for (const s of sentences) {
    const lexer = new Lexer(CharStreams.fromString(s));
    lexer.removeErrorListeners();
    const spans = [];
    for (let t = lexer.nextToken(); t.type !== -1; t = lexer.nextToken()) {
      if (t.channel === 0) {
        spans.push([t.start, t.stop + 1]);
      }
    }
    if (spans.length < 1) {
      continue;
    }
    const cs = Array.from(s);
    const cut = (x, y) => cs.slice(x, y).join("");
    const i = rnd(spans.length);
    const [a, b] = spans[i];
    out.push(cut(0, a) + cut(b));
    out.push(cut(0, b) + " " + cut(a, b) + cut(b));
    if (i + 1 < spans.length) {
      const [c, d] = spans[i + 1];
      out.push(cut(0, a) + cut(c, d) + cut(b, c) + cut(a, b) + cut(d));
    }
  }
  return out;
}

const sentences = samples(samplePath);
let inputs = sentences.map((s, i) => ["sample " + i, s]);
for (let r = firstRound; r <= lastRound; r++) {
  const name = r === 1 ? "mutant " : "mutant " + r + ".";
  inputs = inputs.concat(mutants(sentences, random(r)).map((s, i) => [name + i, s]));
}
for (let i = 0; i + 1 < sentences.length; i += 2) {
  inputs.push(["pair " + i / 2, sentences[i] + "\n" + sentences[i + 1]]);
}
// An argument @<list> names a file that lists input files, one a line.
for (const arg of files) {
  const paths = arg.startsWith("@") ? readFileSync(arg.slice(1), "utf8").split("\n").filter((l) => l.trim() !== "") : [arg];
  for (const f of paths) {
    inputs.push([f, readFileSync(f.trim(), "utf8")]);
  }
}

const PARTS = ["events", "tree", "toStringTree", "walk", "visits", "stream index", "state", "syntax errors", "stream size", "filled size"];
const times = [0, 0];
let valid = 0;
let errors = 0;
for (const [name, text] of inputs) {
  const brief = show(text.slice(0, 80));
  const t0 = performance.now();
  let want = parse(false, text);
  const t1 = performance.now();
  const got = parse(true, text);
  times[0] += t1 - t0;
  times[1] += performance.now() - t1;
  if (!want[0].some(isError)) {
    valid++;
  } else {
    errors++;
    want = freshParse(text);
    const wantBail = freshParse(text, true);
    const gotBail = parse(true, text, true);
    if (wantBail !== gotBail) {
      problems.push(name + " " + brief + ": BailErrorStrategy:\n  ANTLR " + wantBail + "\n  galop " + gotBail);
    }
  }
  // parse<Start>: the first syntax error ANTLR reports, or ANTLR's tree.
  const firstError = want[0].find((e) => e[0] === "parser");
  const wantFirst = show([lexerErrors(text), firstError === undefined ? want[1] :
    [firstError[5], firstError[3], "line " + firstError[1] + ":" + firstError[2] + " " + firstError[3]]]);
  const gotFirst = show(parseFirst(text));
  if (wantFirst !== gotFirst) {
    problems.push(name + " " + brief + ": " + firstMethod + ":\n  ANTLR " + wantFirst.slice(0, 600) + "\n  galop " + gotFirst.slice(0, 600));
  }
  // Without parse listeners galop builds the contexts directly where the
  // parse has no errors: the same tree and errors.
  const plain = parse(true, text, false, false);
  const wantPlain = [want[0].filter(isError)].concat(want.slice(1));
  const differ = PARTS.filter((_, i) => show(plain[i]) !== show(wantPlain[i]));
  if (differ.length > 0) {
    problems.push(name + " " + brief + ": without parse listeners, different " + differ.join(", "));
  }
  for (let i = 0; i < PARTS.length; i++) {
    let [w, g] = [want[i], got[i]];
    if (show(w) === show(g)) {
      continue;
    }
    if (i === 0) {
      let k = 0;
      while (k < w.length && k < g.length && show(w[k]) === show(g[k])) {
        k++;
      }
      [w, g] = [w.slice(k, k + 3), g.slice(k, k + 3)];
    } else if (i === 1) {
      [w, g] = firstDiff(w, g);
    }
    problems.push(name + " " + brief + ": different " + PARTS[i] + ":\n  ANTLR " + show(w).slice(0, 600) +
      "\n  galop " + show(g).slice(0, 600));
    break;
  }
}
console.log(inputs.length + " inputs (" + valid + " valid, " + errors + " with errors), " + problems.length +
  " problems; ANTLR " + (times[0] / 1000).toFixed(2) + "s, galop " + (times[1] / 1000).toFixed(2) + "s");
for (const p of problems.slice(0, 10)) {
  console.log(p);
}
if (problems.length > 10) {
  console.log("... " + problems.length + " in all");
}
process.exit(problems.length > 0 || (argv.includes("--none-valid") ? valid > 0 || inputs.length < 50 : valid === 0) ? 1 : 0);
