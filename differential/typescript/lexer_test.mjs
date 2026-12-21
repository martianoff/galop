// lexer_test.mjs checks galop's native TypeScript lexer against ANTLR's.
//
// Usage: node lexer_test.mjs <ANTLR lexer dir> <galop lexer dir> <ANTLR
// lexer module> <galop lexer module> <inputs>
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
// It exits 1 on any mismatch.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { CharStreams, ErrorListener } from "antlr4";

const [antlrDir, galopDir, antlrModule, galopModule, inputsPath] = process.argv.slice(2);

const Lexer = (await import(pathToFileURL(join(antlrDir, antlrModule + ".js")).href)).default;
const native = await import(pathToFileURL(join(galopDir, galopModule + ".js")).href);

// antlrTokens are ANTLR's lexer's tokens of text, through EOF, as [type,
// channel, text, line, column], its errors, and for each error how many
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
      tokens.push([t.type, t.channel, t.text, t.line, t.column]);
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
      tokens.push([t.type, t.channel, text.slice(t.start, t.end), t.line, t.column]);
    }
    tokens.push([ts.types[i], 0, ts.text(i), ts.lines[i], ts.columns[i]]);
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

const show = (x) => JSON.stringify(x);
const problems = [];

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
}
console.log(inputs.length + " inputs, " + mismatches + " mismatches");
if (mismatches > 5) {
  problems.push("... " + mismatches + " inputs differ in all");
}
for (const p of problems) {
  console.log(p);
}
process.exit(problems.length > 0 ? 1 : 0);
