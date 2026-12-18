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
//     ANTLR reports, in order.
//
// It exits 1 on any mismatch, or when no input is valid.
//
// With --negated-sets, ANTLR's runtime is compared with IntervalSet.removeRange
// corrected. The JavaScript runtime's drops the whole complement of a `~` set
// whose first run starts at token type 1 and spans two types or more, so its
// sync, expected sets and recovery lose the set; galop keeps the correct set
// (the known difference in docs/DESIGN.md, "The TypeScript target"). The test
// then also parses every input with the runtime as it is, and fails unless
// some input shows the difference, so that it stays covered.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { CharStreams, CommonTokenStream, DFA, ErrorListener, Interval, IntervalSet } from "antlr4";

const argv = process.argv.slice(2);
const negatedSets = argv.includes("--negated-sets");
const [antlrDir, galopDir, grammar, base, start, samplePath, ...files] = argv.filter((a) => a !== "--negated-sets");

const load = async (dir, name, query = "") => import(pathToFileURL(join(dir, name + ".js")).href + query);
const Lexer = (await load(antlrDir, grammar + "Lexer")).default;
const Parser = (await load(antlrDir, grammar + "Parser")).default;
// RawParser is a second instance of ANTLR's parser module, with an ATN of its
// own: the sets it caches are those of the runtime as it is.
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
    const [a, b] = [ts.starts[i], ts.ends[i]];
    out.push(s.slice(0, a) + s.slice(b));
    out.push(s.slice(0, b) + " " + s.slice(a, b) + s.slice(b));
    if (i + 1 < n) {
      const [c, d] = [ts.starts[i + 1], ts.ends[i + 1]];
      out.push(s.slice(0, a) + s.slice(c, d) + s.slice(b, c) + s.slice(a, b) + s.slice(d));
    }
  }
  return out;
}

// antlrTokens are ANTLR's lexer's tokens of text, through EOF, as [type,
// channel, text, line, column], its errors, and for each error how many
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
    tokens.push([t.type, t.channel, t.type === -1 ? "<EOF>" : t.text, t.line, t.column]);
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
      tokens.push([t.type, t.channel, text.slice(t.start, t.end), t.line, t.column]);
    }
    tokens.push([ts.types[i], 0, ts.text(i), ts.lines[i], ts.columns[i]]);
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
  return [tree.toStringTree(p.ruleNames, p), counter, recorder];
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

const sentences = samples(samplePath);
let inputs = sentences.map((s, i) => ["sample " + i, s]);
inputs = inputs.concat(mutants(sentences, random(1)).map((s, i) => ["mutant " + i, s]));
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
  let [tree, counter, recorder] = antlrParse(text);
  const t1 = performance.now();
  let galop = null;
  let error = null;
  try {
    galop = parse(native.lex(text)).toStringTree();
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
    }
    continue;
  }
  [tree, counter, recorder] = freshParse(text);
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
  const [root, errors] = recover(tokens);
  const gotErrors = parser.mergeErrors(tokens, root, errors).map((e) => [e.line, e.column, e.msg]);
  if (root.toStringTree() !== tree) {
    problems.push(name + " " + brief + ": different recovered trees:\n  ANTLR " + tree + "\n  galop " + root.toStringTree());
  } else if (show(gotErrors) !== show(recorder.errors)) {
    problems.push(name + " " + brief + ": different errors:\n  ANTLR " + show(recorder.errors) + "\n  galop " + show(gotErrors));
  }
}
console.log(inputs.length + " inputs (" + valid + " valid), " + problems.length + " problems; ANTLR " +
  (times[0] / 1000).toFixed(2) + "s, galop " + (times[1] / 1000).toFixed(2) + "s");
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
process.exit(problems.length > 0 || valid === 0 ? 1 : 0);
