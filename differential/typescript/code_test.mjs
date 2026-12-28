// Checks galop's native TypeScript parser for a grammar with code in its
// parser rules against the parser ANTLR's tool generates for the same
// grammar, on ANTLR's JavaScript runtime (the `antlr4` npm package).
//
// Usage: node code_test.mjs <ANTLR dir> <galop dir> <grammar name>
// <native base> <start rule> <start arguments (JSON array)> <programs>
// [<mutants>]
//
// <ANTLR dir> holds ANTLR's lexer and parser compiled to JavaScript
// (<grammar name>Lexer.js, <grammar name>Parser.js); <galop dir> galop's
// (<native base>_lexer.js, <native base>_parser.js). Both parser modules
// export `trace`, an array the grammar's actions record what they see in
// (an empty one where they record nothing). The inputs are the programs,
// one a line in <programs> (or, as samples:<path>, the sentences of a
// galop-sample file), and <mutants> (default 3000) mutants of them: a
// program with one token removed, duplicated, swapped with the next one, or
// with the text of another token of the programs put before it. <mutants>
// A-B parses mutants A to B-1 alone, without the programs, so that a long
// run can be split.
//
// For each input, galop's parser (<Grammar>Parser.parse<Start>WithRecovery)
// must give what ANTLR's gives:
//   - the trace, everything the actions recorded, in order;
//   - the tree of contexts: each context's class, start and stop tokens,
//     invoking state, exception, attributes and labels, and children;
//   - every error, lexical or syntactic, those the code reports
//     (notifyErrorListeners) and failed predicates included (merged with the
//     lexer's errors, see mergeErrors);
// and where ANTLR reports a syntax error, galop's parse<Start> must throw
// ParseError with ANTLR's first error, once the trace holds what ANTLR's
// held when it reported it.
//
// ANTLR's parser is run as in a fresh process, with empty DFAs, so that its
// errors do not depend on the inputs before (galop's do not), and also with
// the DFAs it kept, whose trace and tree must be the same.
//
// It exits 1 on any mismatch, or when no input is valid.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import * as antlr4 from "antlr4";
import { CharStreams, CommonTokenStream, DFA, ErrorListener } from "antlr4";

const [antlrDir, galopDir, grammar, base, start, startArgs, programPath, count = "3000"] = process.argv.slice(2);
const args = JSON.parse(startArgs);

const load = async (dir, name) => import(pathToFileURL(join(dir, name + ".js")).href);
const Lexer = (await load(antlrDir, grammar + "Lexer")).default;
const antlrModule = await load(antlrDir, grammar + "Parser");
const Parser = antlrModule.default;
const native = await load(galopDir, base + "_lexer");
const parser = await load(galopDir, base + "_parser");
const GalopParser = parser[grammar + "Parser"];
const antlrTrace = antlrModule.trace ?? [];
const galopTrace = parser.trace ?? [];
const entry = "parse" + start[0].toUpperCase() + start.slice(1);

// Recorder records every error, the lexer's and the parser's, in order,
// with how long the trace was when the parser's first error was reported.
class Recorder extends ErrorListener {
  constructor(trace) {
    super();
    this.trace = trace;
    this.errors = [];
    this.first = null;
    this.firstTrace = 0;
  }

  syntaxError(recognizer, symbol, line, column, msg) {
    if (this.first === null && recognizer instanceof Parser) {
      this.first = [line, column, msg];
      this.firstTrace = this.trace.length;
    }
    this.errors.push([line, column, msg]);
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

// tokensOf are the [start, end) string indexes of the default-channel
// tokens of s, EOF left out (Tokens counts code points).
function tokensOf(s) {
  const ts = native.lex(s);
  const at = [];
  for (let i = 0; i <= s.length; i++) {
    if (i === s.length || !(s.charCodeAt(i) >= 0xdc00 && s.charCodeAt(i) <= 0xdfff && i > 0 &&
        s.charCodeAt(i - 1) >= 0xd800 && s.charCodeAt(i - 1) <= 0xdbff)) {
      at.push(i);
    }
  }
  const out = [];
  for (let i = 0; i + 1 < ts.types.length; i++) {
    out.push([at[ts.starts[i]], at[ts.ends[i]]]);
  }
  return out;
}

// mutants are n programs, each with one token removed, duplicated, swapped
// with the next one, or with a token of words put before it.
function mutants(programs, words, n, rnd) {
  const out = [];
  while (out.length < n) {
    const s = programs[rnd(programs.length)];
    const ts = tokensOf(s);
    if (ts.length < 1) {
      continue;
    }
    const i = rnd(ts.length);
    const [a, b] = ts[i];
    switch (rnd(4)) {
      case 0:
        out.push(s.slice(0, a) + s.slice(b));
        break;
      case 1:
        out.push(s.slice(0, b) + " " + s.slice(a, b) + s.slice(b));
        break;
      case 2:
        if (i + 1 < ts.length) {
          const [c, d] = ts[i + 1];
          out.push(s.slice(0, a) + s.slice(c, d) + s.slice(b, c) + s.slice(a, b) + s.slice(d));
        }
        break;
      default:
        out.push(s.slice(0, a) + words[rnd(words.length)] + " " + s.slice(a));
    }
  }
  return out;
}

const show = (x) => JSON.stringify(x);

// The fields every context has, which dump writes in its own way or not.
const common = new Set(["parser", "parentCtx", "invokingState", "children", "start", "stop", "exception", "ruleIndex", "_ruleIndex"]);

// unnamed are the fields ANTLR's contexts declare for a set or wildcard with
// a list label (`ops+=('*'|'/')`), which code cannot name: _tset<n>, where n
// is the set's index among the grammar's tokens, holding what was matched
// before it is appended, and _s<type> for each literal of the set, never
// set. galop's contexts do not have them (see docs/DESIGN.md, "The
// TypeScript target").
const unnamed = /^(__tset|_s)[0-9]+$/;

const isTerminal = (t) => t !== null && typeof t === "object" && t.symbol !== undefined;
const isContext = (t) => t !== null && typeof t === "object" && t.children !== undefined && t.parentCtx !== undefined;
const isToken = (t) => t !== null && typeof t === "object" && typeof t.tokenIndex === "number" && t.symbol === undefined;

// value writes an attribute or label's value: a token as its index and text,
// a context as its class and start, an array of them in brackets.
function value(v) {
  if (Array.isArray(v)) {
    return "[" + v.map(value).join(",") + "]";
  }
  if (v === null || v === undefined) {
    return String(v);
  }
  if (isToken(v)) {
    return "#" + v.tokenIndex + show(v.text);
  }
  if (isContext(v)) {
    return v.constructor.name + "@" + (v.start ? v.start.tokenIndex : "-");
  }
  return show(v);
}

// exceptionKind names exception e, an instance of one of the exception
// classes of module m (the antlr4 runtime's or galop's parser module).
function exceptionKind(e, m) {
  for (const k of ["NoViableAltException", "InputMismatchException", "FailedPredicateException"]) {
    if (e instanceof m[k]) {
      return k;
    }
  }
  return "other " + e.constructor.name;
}

// dump writes the tree under ctx: each context's class, start and stop,
// invoking state, exception, other fields (attributes and labels, sorted)
// and children; each terminal's token and whether it is an error node.
function dump(t, m) {
  if (isTerminal(t)) {
    const e = typeof t.isErrorNode === "function" && t.isErrorNode() ? "e" : "t";
    return e + "#" + t.symbol.tokenIndex + show(t.symbol.text);
  }
  const fields = Object.keys(t).filter((k) => !common.has(k) && !unnamed.test(k)).sort().map((k) => k + "=" + value(t[k]));
  const tok = (x) => x === null || x === undefined ? String(x) : "#" + x.tokenIndex;
  const exc = t.exception === null || t.exception === undefined ? "" : " !" +
    exceptionKind(t.exception, m) + (t.exception.offendingToken ? "#" + t.exception.offendingToken.tokenIndex : "");
  const kids = (t.children ?? []).map((c) => dump(c, m)).join(" ");
  return t.constructor.name + "<" + tok(t.start) + "," + tok(t.stop) + " inv=" + t.invokingState + exc + " " + fields.join(" ") + ">(" + kids + ")";
}

// around is a's text around where it first differs from b.
function around(a, b) {
  let k = 0;
  while (k < a.length && a[k] === b[k]) {
    k++;
  }
  return (k > 200 ? "..." : "") + a.slice(Math.max(0, k - 200), k + 200);
}

// antlrRun parses text with ANTLR's parser: with empty DFAs (fresh) or the
// ones it kept. It gives the trace, the tree, every error and the first
// syntax error with how long the trace was then.
function antlrRun(text, fresh) {
  const saved = Parser.DecisionsToDFA;
  if (fresh) {
    Parser.DecisionsToDFA = Parser._ATN.decisionToState.map((ds, i) => new DFA(ds, i));
  }
  const trace = antlrTrace;
  trace.length = 0;
  const recorder = new Recorder(trace);
  try {
    const lexer = new Lexer(CharStreams.fromString(text));
    lexer.removeErrorListeners();
    lexer.addErrorListener(recorder);
    const p = new Parser(new CommonTokenStream(lexer));
    p.removeErrorListeners();
    p.addErrorListener(recorder);
    let tree = null;
    let thrown = null;
    try {
      tree = p[start](...args);
    } catch (e) {
      thrown = String(e);
    }
    return { trace: trace.slice(), tree: tree === null ? "thrown " + thrown : dump(tree, antlr4), errors: recorder.errors, first: recorder.first, firstTrace: recorder.firstTrace };
  } finally {
    Parser.DecisionsToDFA = saved;
  }
}

// galopRun parses text with galop's parser, recovering from errors.
function galopRun(text) {
  const trace = galopTrace;
  trace.length = 0;
  const tokens = native.lex(text);
  const p = new GalopParser(tokens);
  try {
    const [root, errors] = p[entry + "WithRecovery"](...args);
    const merged = parser.mergeErrors(tokens, root, errors).map((e) => [e.line, e.column, e.msg]);
    return { trace: trace.slice(), tree: dump(p.result, parser), errors: merged };
  } catch (e) {
    return { trace: trace.slice(), tree: "thrown " + String(e), errors: [] };
  }
}

// galopFirst parses text with galop's parse<Start>, which stops at the first
// syntax error: it gives the error and the trace then, or null.
function galopFirst(text) {
  const trace = galopTrace;
  trace.length = 0;
  try {
    new GalopParser(native.lex(text))[entry](...args);
    return { error: null, trace: trace.slice() };
  } catch (e) {
    if (!(e instanceof parser.ParseError)) {
      return { error: ["thrown", String(e)], trace: trace.slice() };
    }
    return { error: [e.line, e.column, e.msg], trace: trace.slice() };
  }
}

const programs = programPath.startsWith("samples:") ? samples(programPath.slice("samples:".length)) :
  readFileSync(programPath, "utf8").split("\n").filter((l) => l.trim() !== "" && !l.startsWith("//"));
const words = [...new Set(programs.flatMap((s) => tokensOf(s).map(([a, b]) => s.slice(a, b))))];
const [first, end] = count.includes("-") ? count.split("-").map(Number) : [-1, Number(count)];
const inputs = (first >= 0 ? [] : programs.map((s, i) => ["program " + (i + 1), s]))
  .concat(mutants(programs, words, end, random(1)).map((s, i) => ["mutant " + i, s]).slice(Math.max(first, 0)));

const problems = [];
let valid = 0;
let invalid = 0;
let traced = 0;
for (const [name, text] of inputs) {
  const brief = name + " " + show(text.slice(0, 80));
  const want = antlrRun(text, true);
  const kept = antlrRun(text, false);
  if (show(kept.trace) !== show(want.trace) || kept.tree !== want.tree) {
    problems.push(brief + ": ANTLR's parser differs with the DFAs it kept (trace " + show(kept.trace).slice(0, 300) + ")");
    continue;
  }
  traced += want.trace.length;
  const got = galopRun(text);
  if (want.errors.length === 0) {
    valid++;
  } else {
    invalid++;
  }
  if (show(got.trace) !== show(want.trace)) {
    problems.push(brief + ": different traces:\n  ANTLR " + show(want.trace) + "\n  galop " + show(got.trace));
  } else if (got.tree !== want.tree) {
    problems.push(brief + ": different trees:\n  ANTLR " + around(want.tree, got.tree) + "\n  galop " + around(got.tree, want.tree));
  } else if (show(got.errors) !== show(want.errors)) {
    problems.push(brief + ": different errors:\n  ANTLR " + show(want.errors) + "\n  galop " + show(got.errors));
  }
  const first = galopFirst(text);
  const wantTrace = want.first === null ? want.trace : want.trace.slice(0, want.firstTrace);
  if (show(first.error) !== show(want.first)) {
    problems.push(brief + ": different first errors:\n  ANTLR " + show(want.first) + "\n  galop " + show(first.error));
  } else if (show(first.trace) !== show(wantTrace)) {
    problems.push(brief + ": different traces up to the first error:\n  ANTLR " + show(wantTrace) + "\n  galop " + show(first.trace));
  }
}
console.log(inputs.length + " inputs (" + valid + " without errors, " + invalid + " with), " + traced + " trace lines, " + problems.length + " problems");
for (const p of problems.slice(0, 10)) {
  console.log(p);
}
if (problems.length > 10) {
  console.log("... " + problems.length + " in all");
}
process.exit(problems.length > 0 || valid === 0 ? 1 : 0);
