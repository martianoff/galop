// lexer_test.mjs checks galop's native TypeScript lexer against ANTLR's.
//
// Usage: node lexer_test.mjs <ANTLR lexer dir> <galop lexer dir> <ANTLR
// lexer module> <galop lexer module> <inputs> [<galop antlr-flavor module>]
//
// The ANTLR module (a lexer grammar's is its own name, `Modes`) default-exports
// ANTLR's lexer class; the galop module has lex(). The inputs are a file of
// inputs, one a line, with backslash escapes (\n, \t, \\, \xHH, \uHHHH), as
// the Python target's lexer test reads them; with them come mutants (code
// points inserted, inputs cut short), the inputs joined into one, and a few
// edge cases. For each input both lexers must give the same tokens (type,
// channel, text, line, column, through EOF), the same token recognition
// errors, and each error after the same number of default-channel tokens; a
// lexer that pops more modes than it pushed must fail on both. The token
// constants of ANTLR's lexer must be the galop module's too.
//
// With an antlr-flavor module (in the galop dir), its lexer, which extends
// the runtime's Lexer as ANTLR's does, must give what ANTLR's lexer gives
// too: the same tokens (start and stop too) and errors, read directly and
// through a CaseChangingStream (which upper- or lower-cases what LA returns,
// ANTLR's documented way to lex case insensitively), and with its _interp
// replaced by CrLines, on the input and on the input with its line feeds
// turned into carriage returns; and the same constants and static name
// lists.
//
// It exits 1 on any mismatch.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { CharStreams, ErrorListener, LexerATNSimulator } from "antlr4";

const [antlrDir, galopDir, antlrModule, galopModule, inputsPath, flavorModule] = process.argv.slice(2);

const Lexer = (await import(pathToFileURL(join(antlrDir, antlrModule + ".js")).href)).default;
const native = await import(pathToFileURL(join(galopDir, galopModule + ".js")).href);
const FlavorLexer = flavorModule === undefined ? null :
  (await import(pathToFileURL(join(galopDir, flavorModule + ".js")).href)).default;

// antlrTokens are ANTLR's lexer's tokens of text, through EOF, as [type,
// channel, start, end, text, line, column] (start and end in code points, as
// ANTLR's start and stop + 1), its errors, and for each error how many
// default-channel tokens came before it; or the error it throws.
function antlrTokens(text) {
  const lexer = new Lexer(CharStreams.fromString(text));
  lexer.removeErrorListeners();
  const tokens = [];
  const errors = [];
  const errorAt = [];
  const listener = new ErrorListener();
  listener.syntaxError = (recognizer, symbol, line, column, msg) => {
    errors.push([line, column, msg]);
    errorAt.push(tokens.filter((t) => t[1] === 0).length);
  };
  lexer.addErrorListener(listener);
  try {
    for (;;) {
      const t = lexer.nextToken();
      tokens.push([t.type, t.channel, t.start, t.stop + 1, t.text, t.line, t.column]);
      if (t.type === -1) {
        return { tokens, errors, errorAt };
      }
    }
  } catch (e) {
    return { thrown: true };
  }
}

// galopTokens are galop's tokens of text as antlrTokens gives ANTLR's.
function galopTokens(text) {
  let ts;
  try {
    ts = native.lex(text);
  } catch (e) {
    if (e instanceof native.LexerModeError) {
      return { thrown: true };
    }
    throw e;
  }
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

// unescape reads an input line's backslash escapes: \n, \r, \t, \xHH,
// \uHHHH and \UHHHHHHHH, as Python's unicode_escape codec reads them.
function unescape(line) {
  return line.replace(/\\(x[0-9a-fA-F]{2}|u[0-9a-fA-F]{4}|U[0-9a-fA-F]{8}|.)/g, (_, e) => {
    switch (e[0]) {
      case "n":
        return "\n";
      case "r":
        return "\r";
      case "t":
        return "\t";
      case "x":
      case "u":
      case "U":
        return String.fromCodePoint(parseInt(e.slice(1), 16));
      default:
        return e;
    }
  });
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

// mutants are each input with three code points inserted, and cut short.
function mutants(inputs, rnd) {
  const noise = [..."$#@`~\\\"'\n\r\t \x00é€→😀{}[]()/*-+=<>!?.,;:|&^%09azAZ_"];
  const out = [];
  for (const s of inputs) {
    const cs = [...s];
    for (let k = 0; k < 3; k++) {
      cs.splice(rnd(cs.length + 1), 0, noise[rnd(noise.length)]);
    }
    out.push(cs.join(""));
    const ps = [...s];
    if (ps.length > 1) {
      out.push(ps.slice(0, 1 + rnd(ps.length - 1)).join(""));
    }
  }
  return out;
}

// caseChanging is ANTLR's CaseChangingStream (doc/resources in ANTLR's
// repository) over stream: LA returns each character upper- or lower-cased,
// everything else is the stream's. A character whose other case is longer
// is left as it is.
function caseChanging(stream, upper) {
  return new Proxy(stream, {
    get(target, prop) {
      if (prop === "LA") {
        return (i) => {
          const c = target.LA(i);
          if (c <= 0) {
            return c;
          }
          const s = String.fromCodePoint(c);
          const t = upper ? s.toUpperCase() : s.toLowerCase();
          return [...t].length === 1 ? t.codePointAt(0) : c;
        };
      }
      const v = Reflect.get(target, prop, target);
      return typeof v === "function" ? v.bind(target) : v;
    },
    set(target, prop, value) {
      return Reflect.set(target, prop, value, target);
    },
  });
}

// CrLines is a simulator that also counts a carriage return not followed by
// a line feed as a line break, as some projects put in their lexers' _interp:
// ANTLR's lexer counts lines through its consume.
class CrLines extends LexerATNSimulator {
  consume(input) {
    const c = input.LA(1);
    if (c === 10 || (c === 13 && input.LA(2) !== 10)) {
      this.line++;
      this.column = 0;
    } else {
      this.column++;
    }
    input.consume();
  }
}

// lexWith is the tokens of cls's lexer for text, read through a
// CaseChangingStream when upper is true or false, with a CrLines simulator
// when cr is set: [type, channel, start, stop, text, line, column], with the
// errors among them; or the error it throws.
function lexWith(cls, text, upper, cr = false) {
  const input = CharStreams.fromString(text);
  const lexer = new cls(upper === undefined ? input : caseChanging(input, upper));
  if (cr) {
    const old = lexer._interp;
    lexer._interp = new CrLines(lexer, old.atn, old.decisionToDFA, old.sharedContextCache);
  }
  lexer.removeErrorListeners();
  const out = [];
  const listener = new ErrorListener();
  listener.syntaxError = (recognizer, symbol, line, column, msg) => out.push(["error", line, column, msg]);
  lexer.addErrorListener(listener);
  try {
    for (;;) {
      const t = lexer.nextToken();
      out.push([t.type, t.channel, t.start, t.stop, t.text, t.line, t.column, t.tokenIndex]);
      if (t.type === -1) {
        return out;
      }
    }
  } catch (e) {
    return { thrown: true };
  }
}

const show = (x) => JSON.stringify(x);
const problems = [];

if (FlavorLexer !== null) {
  // The static fields but the ATN's (_serializedATN, DecisionsToDFA), which
  // galop's lexer has none of.
  for (const [k, v] of Object.entries(Lexer)) {
    if (k.startsWith("_") || k === "DecisionsToDFA") {
      continue;
    }
    if (show(FlavorLexer[k]) !== show(v)) {
      problems.push("antlr flavor: " + k + ": ANTLR " + show(v) + ", galop " + show(FlavorLexer[k]));
    }
  }
  const [a, g] = [new Lexer(CharStreams.fromString("")), new FlavorLexer(CharStreams.fromString(""))];
  for (const k of ["channelNames", "literalNames", "symbolicNames", "modeNames", "ruleNames", "grammarFileName"]) {
    if (show(a[k]) !== show(g[k])) {
      problems.push("antlr flavor: " + k + ": ANTLR " + show(a[k]) + ", galop " + show(g[k]));
    }
  }
}

for (const [k, v] of Object.entries(Lexer)) {
  if (typeof v !== "number" || k.startsWith("_") || k === k.toLowerCase()) {
    continue;
  }
  if (["DEFAULT_MODE", "MORE", "SKIP", "DEFAULT_TOKEN_CHANNEL", "HIDDEN", "MIN_CHAR_VALUE", "MAX_CHAR_VALUE", "EOF"].includes(k)) {
    continue;
  }
  const names = [k, k + "_"].filter((n) => n in native);
  if (!names.some((n) => native[n] === v)) {
    problems.push("constant " + k + ": ANTLR " + v + ", galop " + names.map((n) => native[n]).join(" "));
  }
}

const lines = readFileSync(inputsPath, "utf8").split("\n");
if (lines[lines.length - 1] === "") {
  lines.pop();
}
const sentences = lines.map(unescape);
let inputs = sentences.map((s, i) => ["input " + i, s]);
inputs = inputs.concat(mutants(sentences, random(1)).map((s, i) => ["mutant " + i, s]));
inputs.push(["joined", sentences.join("\n")], ["empty", ""], ["newline", "\n"]);
for (const c of "\"'/\\{@$\x00é😀") {
  inputs.push(["one code point " + show(c), c]);
}

let mismatches = 0;
for (const [name, text] of inputs) {
  const want = antlrTokens(text);
  const got = galopTokens(text);
  if (show(want) !== show(got)) {
    mismatches++;
    if (mismatches <= 5) {
      problems.push(name + " " + show(text.slice(0, 80)) + ":\n  ANTLR " + show(want).slice(0, 600) + "\n  galop " + show(got).slice(0, 600));
    }
  }
  if (FlavorLexer === null) {
    continue;
  }
  for (const upper of [undefined, true, false]) {
    const w = lexWith(Lexer, text, upper);
    const g = lexWith(FlavorLexer, text, upper);
    if (show(w) !== show(g)) {
      mismatches++;
      if (mismatches <= 5) {
        problems.push(name + " " + show(text.slice(0, 80)) + ": antlr flavor" + (upper === undefined ? "" : upper ? ", upper case" : ", lower case") +
          ":\n  ANTLR " + show(w).slice(0, 600) + "\n  galop " + show(g).slice(0, 600));
      }
      break;
    }
  }
  for (const t of [text, text.replaceAll("\n", "\r")]) {
    const w = lexWith(Lexer, t, undefined, true);
    const g = lexWith(FlavorLexer, t, undefined, true);
    if (show(w) !== show(g)) {
      mismatches++;
      if (mismatches <= 5) {
        problems.push(name + " " + show(t.slice(0, 80)) + ": antlr flavor with CrLines:\n  ANTLR " + show(w).slice(0, 600) +
          "\n  galop " + show(g).slice(0, 600));
      }
      break;
    }
  }
}
console.log(inputs.length + " inputs, " + mismatches + " mismatches");
if (mismatches > 5) {
  problems.push("... " + mismatches + " inputs differ in all");
}
for (const p of problems) {
  console.log(p);
}
process.exit(problems.length > 0 ? 1 : 0);
