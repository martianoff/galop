// flavor_test.mjs checks galop's antlr flavor TypeScript lexer of a lexer
// grammar with code, or a superclass, against ANTLR's lexer of it.
//
// Usage: node flavor_test.mjs <ANTLR lexer dir> <galop lexer dir> <ANTLR
// lexer module> <galop lexer module> <inputs> <alphabet>
//
// The inputs are a file of inputs, one a line, with backslash escapes (\n,
// \t, \\, \xHH, \uHHHH), and mutants of each: code points of an alphabet
// inserted, code points removed or swapped. The alphabet is named: actions
// for TsActions.g4, seek for TsSeek.g4. For each input galop's lexer must
// give ANTLR's tokens (type, channel, start, stop, text, line, column,
// through EOF), token recognition errors and what the lexer records: the log
// its actions write, and what its superclass saw (TsActionsBase's seen and
// skips); where ANTLR's lexer throws, galop's must throw the same after the
// same records.
//
// It exits 1 on any mismatch.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { CharStreams, ErrorListener } from "antlr4";
import { namesFor, STREAMS } from "./streams.mjs";

const [antlrDir, galopDir, antlrModule, galopModule, inputsPath, alphabetName] = process.argv.slice(2);

// ALPHABETS are the code points the mutants insert, by grammar.
const ALPHABETS = {
  actions: "#<>/[]{}()\"!~%^*+@.$=az09A \né😀",
  seek: "0123..456789..<>ab \n",
};

const Lexer = (await import(pathToFileURL(join(antlrDir, antlrModule + ".js")).href)).default;
const FlavorLexer = (await import(pathToFileURL(join(galopDir, galopModule + ".js")).href)).default;

// lex is cls's lexer's tokens of text, through EOF, its errors, what it
// recorded, and what it threw; stream makes the stream it reads.
function lex(cls, text, stream = CharStreams.fromString) {
  const lexer = new cls(stream(text));
  lexer.removeErrorListeners();
  const tokens = [];
  const errors = [];
  const listener = new ErrorListener();
  listener.syntaxError = (recognizer, symbol, line, column, msg) => {
    errors.push([line, column, msg]);
  };
  lexer.addErrorListener(listener);
  let thrown = null;
  try {
    for (;;) {
      const t = lexer.nextToken();
      tokens.push([t.type, t.channel, t.start, t.stop, t.text, t.line, t.column]);
      if (t.type === -1) {
        break;
      }
    }
  } catch (e) {
    thrown = String(e);
  }
  return { tokens, errors, log: lexer.log, seen: lexer.seen, skips: lexer.skips, thrown };
}

// unescape reads an input line's backslash escapes.
function unescape(line) {
  return line.replace(/\\(x[0-9a-fA-F]{2}|u[0-9a-fA-F]{4}|.)/g, (_, e) => {
    switch (e[0]) {
      case "n":
        return "\n";
      case "r":
        return "\r";
      case "t":
        return "\t";
      case "x":
      case "u":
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

const lines = readFileSync(inputsPath, "utf8").split("\n").filter((l) => l !== "").map(unescape);
const alphabet = [...ALPHABETS[alphabetName]];
const rnd = random(1);
const inputs = [...lines];
for (let k = 0; k < 40; k++) {
  for (const s of lines) {
    const cs = [...s];
    for (let m = 1 + rnd(3); m > 0; m--) {
      const i = rnd(cs.length + 1);
      switch (rnd(3)) {
        case 0:
          cs.splice(i, 0, alphabet[rnd(alphabet.length)]);
          break;
        case 1:
          if (i < cs.length) {
            cs.splice(i, 1);
          }
          break;
        default:
          if (i + 1 < cs.length) {
            [cs[i], cs[i + 1]] = [cs[i + 1], cs[i]];
          }
      }
    }
    inputs.push(cs.join(""));
  }
}

const show = (x) => JSON.stringify(x);
let failures = 0;
let inserted = 0;
for (const [i, text] of inputs.entries()) {
  const want = lex(Lexer, text);
  const got = lex(FlavorLexer, text);
  if (show(got) !== show(want)) {
    failures++;
    if (failures <= 10) {
      console.log("%s:\n galop %s\n ANTLR %s", show(text), show(got), show(want));
    }
  }
  for (const name of namesFor(i, inputs.length)) {
    const wantOther = lex(Lexer, text, STREAMS[name]);
    const gotOther = lex(FlavorLexer, text, STREAMS[name]);
    if (show(gotOther) !== show(wantOther)) {
      failures++;
      if (failures <= 10) {
        console.log("%s through %s:\n galop %s\n ANTLR %s", show(text), name, show(gotOther), show(wantOther));
      }
    }
  }
  if (want.tokens.some((t) => t[4] === ";")) {
    inserted++;
  }
}
// With TsActionsBase, which inserts a ";" before each "\n", enough inputs
// must have one.
if (new Lexer(CharStreams.fromString("")).seen !== undefined && inserted < inputs.length / 20) {
  failures++;
  console.log("of %d inputs, only %d have a token the superclass inserted", inputs.length, inserted);
}
console.log("%d inputs, %d failures", inputs.length, failures);
process.exit(failures > 0 ? 1 : 0);
