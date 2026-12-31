// actions_test.mjs checks galop's TypeScript lexers for TsActions.g4, a
// lexer grammar with embedded actions and predicates, against ANTLR's.
//
// Usage: node actions_test.mjs <ANTLR lexer dir> <galop lexer dir> <ANTLR
// lexer module> <galop lexer module> <inputs> [<galop antlr-flavor module>],
// as lexer_test.mjs; the ANTLR module is TsActions, which is also the native
// lexer class's name.
//
// The inputs are a file of inputs, one a line, with backslash escapes (\n,
// \t, \\, \xHH, \uHHHH), and mutants of each: code points inserted, removed
// or swapped. For each input galop's lexer must give ANTLR's tokens (type,
// channel, text, line, column, through EOF), with the texts the actions set,
// and token recognition errors, and its actions must log what ANTLR's log;
// where ANTLR's lexer throws (popMode with no saved mode), galop's must throw
// a LexerModeError after the same log. With an antlr-flavor module, its
// lexer must give ANTLR's tokens, errors and log too, and throw where ANTLR's
// throws, also with its _interp replaced by a CrLines simulator, on the
// input and on the input with its line feeds turned into carriage returns,
// and read through the streams of streams.mjs.
//
// It exits 1 on any mismatch.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { CharStreams, ErrorListener, LexerATNSimulator } from "antlr4";
import { namesFor, STREAMS } from "./streams.mjs";

const [antlrDir, galopDir, antlrModule, galopModule, inputsPath, flavorModule] = process.argv.slice(2);

const Lexer = (await import(pathToFileURL(join(antlrDir, antlrModule + ".js")).href)).default;
const native = await import(pathToFileURL(join(galopDir, galopModule + ".js")).href);
const FlavorLexer = flavorModule === undefined ? null :
  (await import(pathToFileURL(join(galopDir, flavorModule + ".js")).href)).default;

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

// antlrTokens are the tokens of text of ANTLR's lexer, or another class like
// it, through EOF, as [type, channel, text, line, column], its errors and its
// actions' log; thrown is set when it throws. With cr, the lexer's _interp is
// a CrLines simulator; stream makes the stream it reads.
function antlrTokens(text, cls = Lexer, cr = false, stream = CharStreams.fromString) {
  const lexer = new cls(stream(text));
  if (cr) {
    const old = lexer._interp;
    lexer._interp = new CrLines(lexer, old.atn, old.decisionToDFA, old.sharedContextCache);
  }
  lexer.removeErrorListeners();
  const tokens = [];
  const errors = [];
  const listener = new ErrorListener();
  listener.syntaxError = (recognizer, symbol, line, column, msg) => {
    errors.push([line, column, msg]);
  };
  lexer.addErrorListener(listener);
  try {
    for (;;) {
      const t = lexer.nextToken();
      tokens.push([t.type, t.channel, t.text, t.line, t.column]);
      if (t.type === -1) {
        return { tokens, errors, log: lexer.log };
      }
    }
  } catch (e) {
    return { thrown: true, log: lexer.log };
  }
}

// galopTokens are galop's tokens of text as antlrTokens gives ANTLR's.
function galopTokens(text) {
  const lexer = new native[antlrModule]();
  let ts;
  try {
    ts = lexer.lex(text);
  } catch (e) {
    if (e instanceof native.LexerModeError) {
      return { thrown: true, log: lexer.log };
    }
    throw e;
  }
  const tokens = [];
  let h = 0;
  for (let i = 0; i < ts.types.length; i++) {
    for (; h < ts.hidden.length && ts.hidden[h].next === i; h++) {
      const t = ts.hidden[h];
      tokens.push([t.type, t.channel, ts.hiddenText(h), t.line, t.column]);
    }
    tokens.push([ts.types[i], 0, ts.text(i), ts.lines[i], ts.columns[i]]);
  }
  return { tokens, errors: ts.errors.map((e) => [e.line, e.column, e.msg]), log: lexer.log };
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
const rnd = random(1);
const alphabet = [..."#<>/[]{}()\"!~%^*+@.$=az09A \né😀"];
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
let withErrors = 0;
let withLogs = 0;
for (const [i, text] of inputs.entries()) {
  const want = antlrTokens(text);
  const got = galopTokens(text);
  if (show(got) !== show(want)) {
    failures++;
    console.log("%s:\n galop %s\n ANTLR %s", show(text), show(got), show(want));
  }
  if (FlavorLexer !== null) {
    const flavor = antlrTokens(text, FlavorLexer);
    if (show(flavor) !== show(want)) {
      failures++;
      console.log("%s, antlr flavor:\n galop %s\n ANTLR %s", show(text), show(flavor), show(want));
    }
    for (const t of [text, text.replaceAll("\n", "\r")]) {
      const wantCr = antlrTokens(t, Lexer, true);
      const gotCr = antlrTokens(t, FlavorLexer, true);
      if (show(gotCr) !== show(wantCr)) {
        failures++;
        console.log("%s, antlr flavor with CrLines:\n galop %s\n ANTLR %s", show(t), show(gotCr), show(wantCr));
      }
    }
    for (const name of namesFor(i, inputs.length)) {
      const wantOther = antlrTokens(text, Lexer, false, STREAMS[name]);
      const gotOther = antlrTokens(text, FlavorLexer, false, STREAMS[name]);
      if (show(gotOther) !== show(wantOther)) {
        failures++;
        console.log("%s, antlr flavor through %s:\n galop %s\n ANTLR %s", show(text), name, show(gotOther), show(wantOther));
      }
    }
  }
  if (want.errors && want.errors.length > 0) {
    withErrors++;
  }
  if (want.log.length > 0) {
    withLogs++;
  }
}
if (withErrors < inputs.length / 10 || withLogs < inputs.length / 5) {
  failures++;
  console.log("of %d inputs, only %d have token recognition errors and %d log actions", inputs.length, withErrors, withLogs);
}
console.log("%d inputs, %d failures", inputs.length, failures);
process.exit(failures > 0 ? 1 : 0);
