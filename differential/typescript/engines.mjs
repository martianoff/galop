// The engines and inputs bench.mjs and perfgate.mjs share: ANTLR's
// TypeScript parsers on its two runtimes, the antlr4 npm package and
// antlr4ng, galop's native parser, and galop's antlr flavor (on the antlr4
// runtime), each a function that lexes and parses one input and returns its
// count of syntax errors.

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

// mutants is count inputs made from texts, in turn, each with one to three
// edits at places a fixed seed picks: a punctuation character or a space
// inserted, a character removed, or two swapped. Most have a syntax error;
// perfgate.mjs keeps those every engine finds one in.
function mutants(texts, count) {
  let seed = 1;
  const next = (n) => {
    // xorshift32
    seed ^= seed << 13;
    seed ^= seed >>> 17;
    seed ^= seed << 5;
    return (seed >>> 0) % n;
  };
  const alphabet = Array.from("(){}[];,.=+:\" \n");
  const out = [];
  for (let k = 0; k < count; k++) {
    const s = Array.from(texts[k % texts.length]);
    for (let n = 1 + next(3); n > 0; n--) {
      const i = next(s.length + 1);
      switch (next(3)) {
        case 0:
          s.splice(i, 0, alphabet[next(alphabet.length)]);
          break;
        case 1:
          s.splice(i, 1);
          break;
        default:
          if (i + 1 < s.length) {
            [s[i], s[i + 1]] = [s[i + 1], s[i]];
          }
      }
    }
    out.push(s.join(""));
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
    case "mutants":
      return mutants(inputsOf(rest.slice(1).join(":")), Number(rest[0]));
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
 * in two stages (SLL with BailErrorStrategy, then LL where that fails); then
 * galop's native parser and its antlr flavor (with ANTLR's lexer and parser
 * API, as a project that uses ANTLR's parser calls it), whose names start
 * with "galop". With flavorDir "-", for a grammar whose antlr flavor is
 * ANTLR's own parser (a grammar with code in its parser rules), the antlr
 * flavor's run is null.
 */
export async function engines(grammar, base, start, antlrDir, ngDir, galopDir, flavorDir) {
  const e = await runs(grammar, base, start, antlrDir, ngDir, galopDir, flavorDir);
  return [
    ["antlr4 4.13.2, LL (default)", e.ll4],
    ["antlr4, SLL then LL", e.twoStage4],
    ["antlr4ng 3.1.0, LL (default)", e.llNg],
    ["antlr4ng, SLL then LL", e.twoStageNg],
    ["galop, native", e.runGalop],
    ["galop, antlr flavor", e.flavor],
  ];
}

/**
 * recoveringEngines is the engines for input with syntax errors, which
 * report them all and build the tree error recovery makes: ANTLR's on each
 * runtime at its fastest there, SLL prediction with its default error
 * strategy; galop's native parse<Start>WithRecovery with the lexer's errors
 * merged in, and its antlr flavor with ANTLR's default error strategy.
 */
export async function recoveringEngines(grammar, base, start, antlrDir, ngDir, galopDir, flavorDir) {
  const e = await runs(grammar, base, start, antlrDir, ngDir, galopDir, flavorDir);
  return [
    ["antlr4 4.13.2, SLL", e.sll4],
    ["antlr4ng 3.1.0, SLL", e.sllNg],
    ["galop, native, recovering", e.recoverGalop],
    ["galop, antlr flavor", e.flavor],
  ];
}

/**
 * lexerEngines is a lexer grammar's engines, as an object: ANTLR's lexer on
 * the antlr4 runtime (antlr4), galop's native lexer (native) and its antlr
 * flavor (antlrflavor), each a function that lexes one input and returns
 * its default channel's token types, EOF's last.
 */
export async function lexerEngines(grammar, antlrDir, galopDir, flavorDir) {
  const base = grammar.slice(0, -"Lexer".length);
  const Lexer4 = (await load(antlrDir, grammar)).default;
  const native = await load(galopDir, base.toLowerCase() + "_lexer");
  const FlavorLexer = (await load(flavorDir, base + "GalopLexer")).default;
  const antlrTypes = (Lexer) => (text) => {
    const lexer = new Lexer(antlr4.CharStreams.fromString(text));
    lexer.removeErrorListeners();
    const types = [];
    for (;;) {
      const t = lexer.nextToken();
      if (t.channel === 0) {
        types.push(t.type);
      }
      if (t.type === antlr4.Token.EOF) {
        return types;
      }
    }
  };
  return {
    antlr4: antlrTypes(Lexer4),
    native: (text) => Array.from(native.lex(text).types),
    antlrflavor: antlrTypes(FlavorLexer),
  };
}

async function runs(grammar, base, start, antlrDir, ngDir, galopDir, flavorDir) {
  const Lexer4 = (await load(antlrDir, grammar + "Lexer")).default;
  const Parser4 = (await load(antlrDir, grammar + "Parser")).default;
  const LexerNg = (await load(ngDir, grammar + "Lexer"))[grammar + "Lexer"];
  const ParserNg = (await load(ngDir, grammar + "Parser"))[grammar + "Parser"];
  const native = await load(galopDir, base + "_lexer");
  const parser = await load(galopDir, base + "_parser");
  const parse = parser["parse" + start[0].toUpperCase() + start.slice(1)];
  const withFlavor = flavorDir !== "-";
  const FlavorLexer = withFlavor ? (await load(flavorDir, grammar + "GalopLexer")).default : null;
  const FlavorParser = withFlavor ? (await load(flavorDir, grammar + "GalopParser")).default : null;
  const rule = (p) => (typeof p[start] === "function" ? p[start]() : p[start + "_"]());

  // Each engine returns its count of syntax errors. In two stages, the
  // first bails out at its first error, and the second parses again in LL
  // mode with ANTLR's default error strategy.
  const ll4 = (text, sll = false) => {
    const c = new Counter4();
    const lexer = new Lexer4(antlr4.CharStreams.fromString(text));
    lexer.removeErrorListeners();
    lexer.addErrorListener(c);
    const p = new Parser4(new antlr4.CommonTokenStream(lexer));
    p.removeErrorListeners();
    p.addErrorListener(c);
    if (sll) {
      p._interp.predictionMode = antlr4.PredictionMode.SLL;
    }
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
  const llNg = (text, sll = false) => {
    const c = new CounterNg();
    const lexer = new LexerNg(ng.CharStream.fromString(text));
    lexer.removeErrorListeners();
    lexer.addErrorListener(c);
    const p = new ParserNg(new ng.CommonTokenStream(lexer));
    p.removeErrorListeners();
    p.addErrorListener(c);
    if (sll) {
      p.interpreter.predictionMode = ng.PredictionMode.SLL;
    }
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
  // The antlr flavor as a project calls ANTLR's parser, which reports every
  // error and builds the tree ANTLR's error recovery makes.
  const flavor = (text) => {
    const c = new Counter4();
    const lexer = new FlavorLexer(antlr4.CharStreams.fromString(text));
    lexer.removeErrorListeners();
    lexer.addErrorListener(c);
    const p = new FlavorParser(new antlr4.CommonTokenStream(lexer));
    p.removeErrorListeners();
    p.addErrorListener(c);
    rule(p);
    return c.n;
  };
  const parseWithRecovery = parser["parse" + start[0].toUpperCase() + start.slice(1) + "WithRecovery"];
  const recoverGalop = (text) => {
    const ts = native.lex(text);
    const [root, errors] = parseWithRecovery(ts);
    return parser.mergeErrors(ts, root, errors).length;
  };
  return {
    ll4: (text) => ll4(text),
    sll4: (text) => ll4(text, true),
    twoStage4,
    llNg: (text) => llNg(text),
    sllNg: (text) => llNg(text, true),
    twoStageNg,
    runGalop,
    recoverGalop,
    flavor: withFlavor ? flavor : null,
  };
}
