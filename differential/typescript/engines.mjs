// The engines and inputs bench.mjs and perfgate.mjs share: ANTLR's
// TypeScript parsers on its two runtimes, the antlr4 npm package and
// antlr4ng, and galop's native parser, each a function that lexes and parses
// one input and returns its count of syntax errors.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import * as antlr4 from "antlr4";
import * as ng from "antlr4ng";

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

/**
 * inputsOf reads the inputs spec names (see bench.mjs).
 */
export function inputsOf(spec) {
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
    case "nth": {
      const every = Number(rest[0]);
      const list = rest.slice(1).join(":");
      return readFileSync(list, "utf8").split("\n").filter((l) => l.trim() !== "").filter((_, i) => i % every === 0).map((f) => readFileSync(f.trim(), "utf8"));
    }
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

/**
 * engines loads a workload's compiled parsers and returns its engines, as
 * [name, run] pairs: ANTLR's on each runtime as it runs by default (LL) and
 * in two stages (SLL with BailErrorStrategy, then LL where that fails), and
 * galop's native parser, last.
 */
export async function engines(grammar, base, start, antlrDir, ngDir, galopDir) {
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
  return [
    ["antlr4 4.13.2, LL (default)", ll4],
    ["antlr4, SLL then LL", twoStage4],
    ["antlr4ng 3.1.0, LL (default)", llNg],
    ["antlr4ng, SLL then LL", twoStageNg],
    ["galop, native", runGalop],
  ];
}
