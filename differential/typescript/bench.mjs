// Times galop's native TypeScript lexer and parser against ANTLR's two
// JavaScript runtimes: the `antlr4` npm package (ANTLR's own, with the
// TypeScript parser ANTLR 4.13.1's tool generates) and antlr4ng (with the
// parser antlr4ng-cli generates).
//
// Usage: node bench.mjs <workload>... where each workload is eight arguments:
// <label> <grammar name> <native base> <start rule> <ANTLR dir> <antlr4ng dir>
// <galop dir> <inputs>. The directories hold the compiled lexers and parsers
// (see parser_test.mjs). <inputs> is one of
//
//   samples:<file>          the sentences of a galop-sample file
//   json:<file>             a JSON array of strings
//   join:<bytes>:<n>:<file> n inputs of about <bytes> each: the strings
//                           of a JSON array in turn, each between
//                           parentheses, joined with " OR "
//   files:<list>            the files a list names, one a line
//
// keeping the inputs every engine parses without a syntax error.
//
// Each engine lexes and parses every input: ANTLR's runtimes as they run by
// default (LL prediction) and in two stages, their fastest: SLL prediction
// with ANTLR's BailErrorStrategy, and an LL parse again where that fails, as
// ANTLR's documentation advises; and galop's native lex and parse<Start>. After one pass to warm up (ANTLR's DFA caches are
// filled, as in a long-running process), the best of five passes is
// reported, as a Markdown table, with galop's speed-up against the fastest
// ANTLR configuration.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import * as antlr4 from "antlr4";
import * as ng from "antlr4ng";

const PASSES = Number(process.env.PASSES || 5);

const load = async (dir, name) => import(pathToFileURL(join(dir, name + ".js")).href);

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

function inputsOf(spec) {
  const [kind, ...rest] = spec.split(":");
  const arg = rest.join(":");
  switch (kind) {
    case "samples":
      return samples(arg);
    case "json":
      return JSON.parse(readFileSync(arg, "utf8"));
    case "join": {
      const [bytes, count] = [Number(rest[0]), Number(rest[1])];
      const exprs = JSON.parse(readFileSync(rest.slice(2).join(":"), "utf8"));
      const out = [];
      let k = 0;
      while (out.length < count) {
        const parts = [];
        let n = 0;
        while (n < bytes) {
          const e = "(" + exprs[k++ % exprs.length] + ")";
          parts.push(e);
          n += e.length + 4;
        }
        out.push(parts.join(" OR "));
      }
      return out;
    }
    case "files":
      return readFileSync(arg, "utf8").split("\n").filter((l) => l.trim() !== "").map((f) => readFileSync(f.trim(), "utf8"));
    default:
      throw new Error("unknown inputs " + spec);
  }
}

// counting counts the syntax errors reported to it.
function counting(base) {
  return class extends base {
    constructor() {
      super();
      this.n = 0;
    }

    syntaxError() {
      this.n++;
    }
  };
}

const Counter4 = counting(antlr4.ErrorListener);
const CounterNg = counting(ng.BaseErrorListener);

async function workload(label, grammar, base, start, antlrDir, ngDir, galopDir, spec) {
  const Lexer4 = (await load(antlrDir, grammar + "Lexer")).default;
  const Parser4 = (await load(antlrDir, grammar + "Parser")).default;
  const LexerNg = (await load(ngDir, grammar + "Lexer"))[grammar + "Lexer"];
  const ParserNg = (await load(ngDir, grammar + "Parser"))[grammar + "Parser"];
  const native = await load(galopDir, base + "_lexer");
  const parser = await load(galopDir, base + "_parser");
  const parse = parser["parse" + start[0].toUpperCase() + start.slice(1)];
  const rule = (p) => (typeof p[start] === "function" ? p[start]() : p[start + "_"]());

  // Each engine returns its count of syntax errors. In two stages, the
  // first bails out at its first error, and the second parses again in LL
  // mode with ANTLR's default error strategy.
  const ll4 = (text) => {
    const c = new Counter4();
    const lexer = new Lexer4(antlr4.CharStreams.fromString(text));
    lexer.removeErrorListeners();
    lexer.addErrorListener(c);
    const p = new Parser4(new antlr4.CommonTokenStream(lexer));
    p.removeErrorListeners();
    p.addErrorListener(c);
    rule(p);
    return c.n;
  };
  const twoStage4 = (text) => {
    const lexer = new Lexer4(antlr4.CharStreams.fromString(text));
    lexer.removeErrorListeners();
    const p = new Parser4(new antlr4.CommonTokenStream(lexer));
    p.removeErrorListeners();
    p._interp.predictionMode = antlr4.PredictionMode.SLL;
    p._errHandler = new antlr4.BailErrorStrategy();
    try {
      rule(p);
      return 0;
    } catch (e) {
      return ll4(text);
    }
  };
  const llNg = (text) => {
    const c = new CounterNg();
    const lexer = new LexerNg(ng.CharStream.fromString(text));
    lexer.removeErrorListeners();
    lexer.addErrorListener(c);
    const p = new ParserNg(new ng.CommonTokenStream(lexer));
    p.removeErrorListeners();
    p.addErrorListener(c);
    rule(p);
    return c.n;
  };
  const twoStageNg = (text) => {
    const lexer = new LexerNg(ng.CharStream.fromString(text));
    lexer.removeErrorListeners();
    const p = new ParserNg(new ng.CommonTokenStream(lexer));
    p.removeErrorListeners();
    p.interpreter.predictionMode = ng.PredictionMode.SLL;
    p.errorHandler = new ng.BailErrorStrategy();
    try {
      rule(p);
      return 0;
    } catch (e) {
      return llNg(text);
    }
  };
  const runGalop = (text) => {
    const ts = native.lex(text);
    try {
      parse(ts);
      return ts.errors.length;
    } catch (e) {
      if (e instanceof parser.ParseError) {
        return 1;
      }
      throw e;
    }
  };
  const engines = [
    ["antlr4 4.13.2, LL (default)", ll4],
    ["antlr4, SLL then LL", twoStage4],
    ["antlr4ng 3.1.0, LL (default)", llNg],
    ["antlr4ng, SLL then LL", twoStageNg],
    ["galop, native", runGalop],
  ];
  // The warm-up pass, which also keeps the inputs every engine accepts.
  const all = inputsOf(spec);
  const texts = all.filter((t) => engines.every(([, run]) => run(t) === 0));
  const times = engines.map(([name, run]) => {
    let best = Infinity;
    for (let k = 0; k < PASSES; k++) {
      const t0 = performance.now();
      for (const t of texts) {
        run(t);
      }
      best = Math.min(best, performance.now() - t0);
    }
    return [name, best];
  });
  const bytes = texts.reduce((n, t) => n + Buffer.byteLength(t), 0);
  return { label, count: texts.length, dropped: all.length - texts.length, bytes, times };
}

function fmt(ms) {
  if (ms >= 1000) {
    return (ms / 1000).toFixed(2) + " s";
  }
  return ms >= 10 ? ms.toFixed(0) + " ms" : ms.toFixed(1) + " ms";
}

function size(bytes) {
  return bytes >= 1e6 ? (bytes / 1e6).toFixed(1) + " MB" : Math.round(bytes / 1e3) + " KB";
}

const args = process.argv.slice(2);
const rows = [];
for (let i = 0; i + 8 <= args.length; i += 8) {
  rows.push(await workload(...args.slice(i, i + 8)));
}
const names = rows[0].times.map(([n]) => n);
console.log("| Lex and parse, warm | " + names.join(" | ") + " |");
console.log("|---|" + names.map(() => "---:").join("|") + "|");
for (const r of rows) {
  const antlrBest = Math.min(...r.times.slice(0, -1).map(([, t]) => t));
  const cells = r.times.map(([n, t], k) => (k === r.times.length - 1 ? fmt(t) + " (" + (antlrBest / t).toFixed(1) + "×)" : fmt(t)));
  console.log("| " + r.label + " (" + r.count + " inputs, " + size(r.bytes) + ") | " + cells.join(" | ") + " |");
  if (r.dropped > 0) {
    console.error(r.label + ": " + r.dropped + " inputs dropped (an engine reported a syntax error)");
  }
}
console.log("\nNode " + process.version + "; best of " + PASSES + " warm passes; speed-ups against the fastest ANTLR column.");
