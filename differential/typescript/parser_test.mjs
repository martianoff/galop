// Checks galop's native TypeScript lexer and parser against ANTLR's
// JavaScript runtime (the `antlr4` npm package) and the TypeScript parser
// ANTLR's tool generates for the same grammar.
//
// Usage: node parser_test.mjs <ANTLR dir> <galop dir> <grammar name>
// <native base> <start rule> <samples> [<input file> | @<list> ...]
//
// <ANTLR dir> holds ANTLR's lexer and parser compiled to JavaScript
// (<grammar name>Lexer.js, <grammar name>Parser.js); <galop dir> galop's
// (<native base>_lexer.js, <native base>_parser.js). The inputs are the
// galop-sample sentences in <samples>, mutants of them (a token's text
// removed, duplicated or swapped with the next one's), the sentences joined
// in pairs, and the input files (@<list> names a file that lists them, one a
// line).
//
// For each input:
//   - galop's lex must give ANTLR's lexer's tokens (type, channel, text,
//     line, column) and token recognition errors, each error with the index
//     of the first default-channel token after it;
//   - where ANTLR's parser reports no error, galop's parse<Start> must give
//     the same tree (ANTLR's toStringTree);
//   - where ANTLR reports a syntax error (parsing again with empty DFAs, as
//     in a fresh process: galop reports what ANTLR reports there), galop's
//     parse<Start> must throw ParseError with ANTLR's first error;
//   - where ANTLR reports any error, lexical or syntactic,
//     parse<Start>WithRecovery must give the tree ANTLR's error recovery
//     builds and, merged with the lexer's errors (mergeErrors), every error
//     ANTLR reports, in order;
//   - wherever the trees are compared and equal, galop's typed API must give
//     what ANTLR's generated contexts give (see apiProblems): each node's
//     class, every getter and label, the listener's walk (walk) and the
//     visitor's visits.
//
// It exits 1 on any mismatch, or when no input is valid.
//
// With --mutant-rounds=A-B, the sentences' mutants are made in rounds A to B,
// round r from seed r (round 1 alone by default), so that a long run can be
// split over tests.
//
// With --negated-sets, ANTLR's runtime is compared with IntervalSet.removeRange
// corrected. The JavaScript runtime's drops the whole complement of a `~` set
// whose first run starts at token type 1 and spans two types or more, so its
// sync, expected sets and recovery lose the set; galop keeps the correct set
// (the known difference in docs/DESIGN.md, "The TypeScript target"). The test
// then also parses every input with the runtime as it is, and fails unless
// some input shows the difference, so that it stays covered.
//
// The test fails if ANTLR accepts no input. With --none-valid, for a start rule
// ANTLR accepts nothing from, it fails if ANTLR accepts one, or if fewer than 50
// inputs were compared.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { CharStreams, CommonTokenStream, DFA, ErrorListener, Interval, IntervalSet, ParserRuleContext, ParseTreeWalker } from "antlr4";

const argv = process.argv.slice(2);
const negatedSets = argv.includes("--negated-sets");
// --mutant-rounds=A-B makes rounds A to B of mutants of the sentences, round r
// from seed r, where round 1 alone is the default.
const [firstRound, lastRound] = (argv.find((a) => a.startsWith("--mutant-rounds="))?.split("=")[1] ?? "1-1").split("-").map(Number);
const [antlrDir, galopDir, grammar, base, start, samplePath, ...files] = argv.filter((a) => !a.startsWith("--"));

const load = async (dir, name, query = "") => import(pathToFileURL(join(dir, name + ".js")).href + query);
const Lexer = (await load(antlrDir, grammar + "Lexer")).default;
const Parser = (await load(antlrDir, grammar + "Parser")).default;
// RawParser is a second instance of ANTLR's parser module, with an ATN of its
// own: the sets it caches are those of the runtime as it is.
// apiName is the grammar's name as ANTLR names its listener and visitor:
// CalcListener for grammar Calc, MoreParserListener for parser grammar
// MoreParser.
const apiName = Parser.prototype.grammarFileName.replace(/\.g4$/, "");
const RawParser = negatedSets ? (await load(antlrDir, grammar + "Parser", "?raw")).default : null;

// removeRange is IntervalSet.removeRange corrected: it removes the interval v
// (its stop exclusive) from each interval it overlaps.
const rawRemoveRange = IntervalSet.prototype.removeRange;
function removeRange(v) {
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
}
if (negatedSets) {
  IntervalSet.prototype.removeRange = removeRange;
}
const native = await load(galopDir, base + "_lexer");
const parser = await load(galopDir, base + "_parser");
const entry = "parse" + start[0].toUpperCase() + start.slice(1);
const parse = parser[entry];
const recover = parser[entry + "WithRecovery"];

// Recorder records every error, the lexer's and the parser's, in order.
class Recorder extends ErrorListener {
  constructor() {
    super();
    this.errors = [];
  }

  syntaxError(recognizer, symbol, line, column, msg) {
    this.errors.push([line, column, msg]);
  }
}

// Counter counts the parser's syntax errors and keeps the first.
class Counter extends ErrorListener {
  constructor() {
    super();
    this.errors = 0;
    this.first = null;
  }

  syntaxError(recognizer, symbol, line, column, msg) {
    if (this.first === null) {
      this.first = [line, column, msg];
    }
    this.errors++;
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
// swapped with the next one's, so that many of them are not in the language.
function mutants(sentences, rnd) {
  const out = [];
  for (const s of sentences) {
    const ts = native.lex(s);
    const n = ts.types.length - 1;
    if (n < 1) {
      continue;
    }
    const i = rnd(n);
    // Tokens' spans count code points.
    const cs = Array.from(s);
    const cut = (x, y) => cs.slice(x, y).join("");
    const [a, b] = [ts.starts[i], ts.ends[i]];
    out.push(cut(0, a) + cut(b));
    out.push(cut(0, b) + " " + cut(a, b) + cut(b));
    if (i + 1 < n) {
      const [c, d] = [ts.starts[i + 1], ts.ends[i + 1]];
      out.push(cut(0, a) + cut(c, d) + cut(b, c) + cut(a, b) + cut(d));
    }
  }
  return out;
}

// antlrTokens are ANTLR's lexer's tokens of text, through EOF, as [type,
// channel, start, end, text, line, column] (start and end in code points, as
// ANTLR's start and stop + 1), its errors, and for each error how many
// default-channel tokens came before it.
function antlrTokens(text) {
  const lexer = new Lexer(CharStreams.fromString(text));
  lexer.removeErrorListeners();
  const tokens = [];
  const errorAt = [];
  const rec = new Recorder();
  rec.syntaxError = (recognizer, symbol, line, column, msg) => {
    rec.errors.push([line, column, msg]);
    errorAt.push(tokens.filter((t) => t[1] === 0).length);
  };
  lexer.addErrorListener(rec);
  for (;;) {
    const t = lexer.nextToken();
    tokens.push([t.type, t.channel, t.start, t.stop + 1, t.text, t.line, t.column]);
    if (t.type === -1) {
      return { tokens, errors: rec.errors, errorAt };
    }
  }
}

// galopTokens are galop's tokens of text as antlrTokens gives ANTLR's.
function galopTokens(text) {
  const ts = native.lex(text);
  const tokens = [];
  let h = 0;
  for (let i = 0; i < ts.types.length; i++) {
    for (; h < ts.hidden.length && ts.hidden[h].next === i; h++) {
      const t = ts.hidden[h];
      tokens.push([t.type, t.channel, t.start, t.end, ts.hiddenText(h), t.line, t.column]);
    }
    tokens.push([ts.types[i], 0, ts.starts[i], ts.ends[i], ts.text(i), ts.lines[i], ts.columns[i]]);
  }
  return { tokens, errors: ts.errors.map((e) => [e.line, e.column, e.msg]), errorAt: ts.errorAt };
}

// antlrParse is ANTLR's parse of text: its tree, the parser's errors (a
// Counter) and every error, the lexer's and the parser's (a Recorder).
function antlrParse(text, P = Parser) {
  const lexer = new Lexer(CharStreams.fromString(text));
  lexer.removeErrorListeners();
  const recorder = new Recorder();
  lexer.addErrorListener(recorder);
  const p = new P(new CommonTokenStream(lexer));
  p.removeErrorListeners();
  const counter = new Counter();
  p.addErrorListener(counter);
  p.addErrorListener(recorder);
  // ANTLR's TypeScript target escapes a rule named like a reserved word.
  const tree = typeof p[start] === "function" ? p[start]() : p[start + "_"]();
  return [tree.toStringTree(p.ruleNames, p), counter, recorder, tree];
}

// freshParse is antlrParse as in a fresh process: with empty DFAs, which are
// put back after.
function freshParse(text, P = Parser) {
  const saved = P.DecisionsToDFA;
  P.DecisionsToDFA = P._ATN.decisionToState.map((ds, i) => new DFA(ds, i));
  try {
    return antlrParse(text, P);
  } finally {
    P.DecisionsToDFA = saved;
  }
}

// rawDiffers reports whether the runtime as it is, with its removeRange,
// gives another tree or other errors for text than the corrected one.
function rawDiffers(text) {
  const [tree, , recorder] = freshParse(text);
  IntervalSet.prototype.removeRange = rawRemoveRange;
  try {
    const [rawTree, , rawRecorder] = freshParse(text, RawParser);
    return rawTree !== tree || show(rawRecorder.errors) !== show(recorder.errors);
  } finally {
    IntervalSet.prototype.removeRange = removeRange;
  }
}

const show = (x) => JSON.stringify(x);

// The typed API. ANTLR's TypeScript target names a getter of a rule or token
// that may occur more than once x_list() (galop: x()), and x(i) the i-th; a
// label _x (galop: a getter); a context class XContext (galop: XNode).

// pairs lists each of ANTLR's contexts in tree with galop's node at the same
// place, in preorder.
function pairs(tree, root) {
  const out = [];
  const stack = [[tree, root]];
  while (stack.length > 0) {
    const [ctx, node] = stack.pop();
    out.push([ctx, node]);
    const kids = node.children;
    for (let i = kids.length - 1; i >= 0; i--) {
      if (kids[i] instanceof parser.Node) {
        stack.push([ctx.getChild(i), kids[i]]);
      }
    }
  }
  return out;
}

const isErrorNode = (t) => typeof t.isErrorNode === "function" && t.isErrorNode();

// same says whether ANTLR's value a (a context, terminal node, token, null
// or an array of them) is galop's b; nodes maps each context to galop's node
// index.
function same(a, b, nodes) {
  if (Array.isArray(a)) {
    return Array.isArray(b) && a.length === b.length && a.every((x, i) => same(x, b[i], nodes));
  }
  if (a === null || a === undefined) {
    return b === null;
  }
  if (a instanceof ParserRuleContext) {
    return b instanceof parser.Node && nodes.get(a) === b.index;
  }
  if (!(b instanceof parser.Terminal)) {
    return false;
  }
  // A terminal node or a token.
  const tok = a.symbol !== undefined ? a.symbol : a;
  return tok.type === b.type && tok.text === b.text && tok.line === b.line && tok.column === b.column &&
    (a.symbol === undefined || isErrorNode(a) === b.isError);
}

// describe writes ANTLR's or galop's value v (see same), for a message.
const describe = (v) => Array.isArray(v) ? "[" + v.map(describe).join(", ") + "]" :
  v === null || v === undefined ? "null" : v instanceof parser.Node ? v.constructor.name + "@" + v.start :
  v instanceof parser.Terminal ? show(v.text) + "@" + v.line + ":" + v.column : v instanceof ParserRuleContext ?
  v.constructor.name + "@" + v.start.tokenIndex : show((v.symbol !== undefined ? v.symbol : v).text);

// antlrGetters lists the methods of ANTLR's context classes (name and arity),
// from ctx's class up to ParserRuleContext, but those every context has.
const skip = new Set(["constructor", "ruleIndex", "copyFrom", "enterRule", "exitRule", "accept"]);
function antlrGetters(ctx) {
  const out = [];
  for (let proto = Object.getPrototypeOf(ctx); proto !== ParserRuleContext.prototype; proto = Object.getPrototypeOf(proto)) {
    for (const name of Object.getOwnPropertyNames(proto)) {
      const d = Object.getOwnPropertyDescriptor(proto, name);
      if (!skip.has(name) && typeof d.value === "function") {
        out.push([name, d.value.length]);
      }
    }
  }
  return out;
}

// escaped is the name of galop's getter for ANTLR's getter or label field
// name: with a trailing underscore when Node has a member of that name.
const escaped = (name) => name in parser.Node.prototype ? name + "_" : name;

// galopLabels lists the label getters (_x) of galop's node classes.
function galopLabels(node) {
  const out = [];
  for (let proto = Object.getPrototypeOf(node); proto !== parser.Node.prototype; proto = Object.getPrototypeOf(proto)) {
    for (const name of Object.getOwnPropertyNames(proto)) {
      if (name.startsWith("_") && !name.startsWith("__") && Object.getOwnPropertyDescriptor(proto, name).get !== undefined) {
        out.push(name);
      }
    }
  }
  return out;
}

// hasMethods says whether ANTLR's context class for ctx has listener and
// visitor methods: all but a labeled rule's own context.
const hasMethods = (ctx) => {
  const rule = parser.RULE_NAMES[ctx.ruleIndex];
  return parser.ALT_NAMES[ctx.ruleIndex].length === 0 || ctx.constructor.name !== rule[0].toUpperCase() + rule.slice(1) + "Context";
};

const kind = (ctx) => ctx.constructor.name.slice(0, -"Context".length);

// antlrEvents is what galop's walk must tell a listener for ANTLR's tree, as
// ANTLR's ParseTreeWalker walks it.
function antlrEvents(tree) {
  const out = [];
  ParseTreeWalker.DEFAULT.walk({
    enterEveryRule: (ctx) => out.push("enterEveryRule", ...(hasMethods(ctx) ? ["enter" + kind(ctx)] : [])),
    exitEveryRule: (ctx) => out.push(...(hasMethods(ctx) ? ["exit" + kind(ctx)] : []), "exitEveryRule"),
    visitTerminal: (t) => out.push("t " + t.getText()),
    visitErrorNode: (t) => out.push("e " + t.getText()),
  }, tree);
  return out;
}

// galopEvents is what galop's walk tells a listener for root.
function galopEvents(root) {
  const out = [];
  const listener = new parser[apiName + "Listener"]();
  for (const name of Object.getOwnPropertyNames(Object.getPrototypeOf(listener))) {
    if (name !== "constructor" && !name.startsWith("visit")) {
      listener[name] = () => out.push(name);
    }
  }
  listener.visitTerminal = (t) => out.push("t " + t.getText());
  listener.visitErrorNode = (t) => out.push("e " + t.getText());
  parser.walk(listener, root);
  return out;
}

// antlrVisits is what galop's visitor must visit for ANTLR's tree, in order:
// the method of each node that has one, and the tokens.
function antlrVisits(tree) {
  const out = [];
  const stack = [tree];
  while (stack.length > 0) {
    const t = stack.pop();
    if (t instanceof ParserRuleContext) {
      if (hasMethods(t)) {
        out.push("visit" + kind(t));
      }
      for (let i = t.getChildCount() - 1; i >= 0; i--) {
        stack.push(t.getChild(i));
      }
    } else {
      out.push((isErrorNode(t) ? "e " : "t ") + t.getText());
    }
  }
  return out;
}

// galopVisits is what galop's visitor visits for root: each method returns
// its name and its children's results, as aggregateResult joins them.
function galopVisits(root) {
  const Visitor = parser[apiName + "Visitor"];
  class Recorder extends Visitor {
    defaultResult() {
      return [];
    }
    aggregateResult(aggregate, next) {
      return aggregate.concat(next);
    }
    visitTerminal(t) {
      return ["t " + t.getText()];
    }
    visitErrorNode(t) {
      return ["e " + t.getText()];
    }
  }
  for (const name of Object.getOwnPropertyNames(Visitor.prototype)) {
    if (/^visit[A-Z]/.test(name) && !["visitChildren", "visitTerminal", "visitErrorNode"].includes(name)) {
      Recorder.prototype[name] = function (node) {
        return [name].concat(this.visitChildren(node));
      };
    }
  }
  return new Recorder().visit(root);
}

// apiProblems compares galop's typed API on root, the root of a tree equal
// to ANTLR's tree, with ANTLR's generated contexts: for each node its class
// (XContext and XNode), each of ANTLR's getters and galop's labels; then the
// events of a walk and the visits of a visitor. It gives the first
// difference, or null.
let apiNodes = 0;
function apiProblems(tree, root) {
  const ps = pairs(tree, root);
  apiNodes += ps.length;
  const nodes = new Map(ps.map(([ctx, node]) => [ctx, node.index]));
  for (const [ctx, node] of ps) {
    const where = node.constructor.name + " at token " + node.start + ": ";
    if (node.constructor.name !== kind(ctx) + "Node") {
      return where + "ANTLR's context is a " + ctx.constructor.name;
    }
    for (const [name, arity] of antlrGetters(ctx)) {
      const list = arity === 0 && name.endsWith("_list");
      const g = escaped(list ? name.slice(0, -"_list".length) : name);
      if (typeof node[g] !== "function") {
        return where + "no getter " + g + " for ANTLR's " + name;
      }
      if (arity === 0) {
        const want = ctx[name]();
        if (!same(want, node[g](), nodes)) {
          return where + g + "() is " + describe(node[g]()) + ", ANTLR's " + name + "() " + describe(want);
        }
        continue;
      }
      for (let i = -1; i <= ctx.getChildCount(); i++) {
        const want = ctx[name](i);
        if (!same(want, node[g](i), nodes)) {
          return where + g + "(" + i + ") is " + describe(node[g](i)) + ", ANTLR's " + describe(want);
        }
      }
    }
    for (const label of galopLabels(node)) {
      const field = label.endsWith("_") && escaped(label.slice(0, -1)) === label ? label.slice(0, -1) : label;
      if (!same(ctx[field], node[label], nodes)) {
        return where + label + " is " + describe(node[label]) + ", ANTLR's " + field + " " + describe(ctx[field]);
      }
    }
  }
  if (typeof parser.walk === "function") {
    const want = antlrEvents(tree);
    const got = galopEvents(root);
    if (show(want) !== show(got)) {
      return "the walk's events differ:\n  ANTLR " + show(want).slice(0, 400) + "\n  galop " + show(got).slice(0, 400);
    }
  }
  if (typeof parser[apiName + "Visitor"] === "function") {
    const want = antlrVisits(tree);
    const got = galopVisits(root);
    if (show(want) !== show(got)) {
      return "the visits differ:\n  ANTLR " + show(want).slice(0, 400) + "\n  galop " + show(got).slice(0, 400);
    }
  }
  return null;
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

const problems = [];
const times = [0, 0];
let valid = 0;
let known = 0;
for (const [name, text] of inputs) {
  if (negatedSets && rawDiffers(text)) {
    known++;
  }
  const brief = show(text.slice(0, 80));
  const want = antlrTokens(text);
  const got = galopTokens(text);
  if (show(want) !== show(got)) {
    problems.push(name + " " + brief + ": different tokens:\n  ANTLR " + show(want) + "\n  galop " + show(got));
    continue;
  }
  const t0 = performance.now();
  let [tree, counter, recorder, ctx] = antlrParse(text);
  const t1 = performance.now();
  let galop = null;
  let root = null;
  let error = null;
  try {
    root = parse(native.lex(text));
    galop = root.toStringTree();
  } catch (e) {
    if (!(e instanceof parser.ParseError)) {
      throw e;
    }
    error = e;
  }
  times[0] += t1 - t0;
  times[1] += performance.now() - t1;
  if (recorder.errors.length === 0) {
    valid++;
    if (galop !== tree) {
      problems.push(name + " " + brief + ":\n  ANTLR " + tree + "\n  galop " + (error === null ? galop : error.message));
    } else {
      const p = apiProblems(ctx, root);
      if (p !== null) {
        problems.push(name + " " + brief + ": the typed API differs: " + p);
      }
    }
    continue;
  }
  [tree, counter, recorder, ctx] = freshParse(text);
  if (counter.errors === 0) {
    if (galop !== tree) {
      problems.push(name + " " + brief + ":\n  ANTLR " + tree + "\n  galop " + (error === null ? galop : error.message));
    }
  } else if (error === null) {
    problems.push(name + " " + brief + ": ANTLR reports " + counter.errors + " syntax errors, galop none:\n  galop " + galop);
  } else if (show([error.line, error.column, error.msg]) !== show(counter.first)) {
    problems.push(name + " " + brief + ": different first errors:\n  ANTLR " + show(counter.first) + "\n  galop " + show([error.line, error.column, error.msg]));
  }
  const tokens = native.lex(text);
  const [recovered, errors] = recover(tokens);
  const gotErrors = parser.mergeErrors(tokens, recovered, errors).map((e) => [e.line, e.column, e.msg]);
  if (recovered.toStringTree() !== tree) {
    problems.push(name + " " + brief + ": different recovered trees:\n  ANTLR " + tree + "\n  galop " + recovered.toStringTree());
  } else if (show(gotErrors) !== show(recorder.errors)) {
    problems.push(name + " " + brief + ": different errors:\n  ANTLR " + show(recorder.errors) + "\n  galop " + show(gotErrors));
  } else {
    const p = apiProblems(ctx, recovered);
    if (p !== null) {
      problems.push(name + " " + brief + ": the typed API of the recovered tree differs: " + p);
    }
  }
}
console.log(inputs.length + " inputs (" + valid + " valid), " + problems.length + " problems; ANTLR " +
  (times[0] / 1000).toFixed(2) + "s, galop " + (times[1] / 1000).toFixed(2) + "s; the typed API compared on " + apiNodes + " nodes");
if (negatedSets) {
  console.log(known + " inputs where ANTLR's runtime as it is differs, the known difference of its removeRange");
  if (known === 0) {
    problems.push("no input shows the known difference of ANTLR's removeRange: is the test still needed?");
  }
}
for (const p of problems.slice(0, 10)) {
  console.log(p);
}
if (problems.length > 10) {
  console.log("... " + problems.length + " in all");
}
process.exit(problems.length > 0 || (argv.includes("--none-valid") ? valid > 0 || inputs.length < 50 : valid === 0) ? 1 : 0);
