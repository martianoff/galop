// Checks that what galop's TypeScript parsers make of an input does not depend
// on what the process parsed before.
//
// Usage: node reuse_order_test.mjs <native dir> <flavor dir> <answers>
//
// <native dir> holds fallback_parser.js and fallback_lexer.js, <flavor dir>
// FallbackGalopParser.js and ANTLR's modules, and <answers> lists rules, inputs
// and ANTLR's answers in a fresh process
// (//differential/reuse:fallback_answers.txt). Both flavors parse them in one
// process, in the file's order, where pairs that once went wrong come first,
// and then in random orders. Each answer must be ANTLR's every time, also where
// the bounds on a fallback's check and on what a parse remembers for a walk
// are others, as they decide only how an answer is found.

import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { CharStream, CommonTokenStream } from "antlr4";
import { keepsNone, open, SMALL } from "./caches.mjs";

const [nativeDir, flavorDir, answersPath] = process.argv.slice(2);
const ORDERS = 5;
const ROWS = readFileSync(answersPath, "utf8")
  .split("\n")
  .filter((l) => l !== "" && !l.startsWith("#"))
  .map((l) => l.split("\t"));

const load = (dir, name) => import(pathToFileURL(join(dir, name + ".js")).href);

// variant is the module name of dir with constants changed, each of which must
// be there once.
let variants = 0;
async function variant(dir, name, constants) {
  let src = readFileSync(join(dir, name + ".js"), "utf8");
  for (const [constant, value] of Object.entries(constants)) {
    const parts = src.split(new RegExp(`^const ${constant} = .*;$`, "m"));
    if (parts.length !== 2) {
      throw new Error(`${name}.js declares ${constant} ${parts.length - 1} times`);
    }
    src = parts.join(`const ${constant} = ${value};`);
  }
  const file = `${name}_${++variants}`;
  writeFileSync(join(dir, file + ".js"), src);
  return load(dir, file);
}

// shuffled is rows in the random order of seed, or as they are for 0.
function shuffled(rows, seed) {
  const out = rows.slice();
  let x = seed;
  for (let i = out.length - 1; i > 0 && seed !== 0; i--) {
    x = (x * 1103515245 + 12345) % 2147483648;
    const j = x % (i + 1);
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

const capital = (rule) => rule[0].toUpperCase() + rule.slice(1);

const native = (p) => (rule, text) => {
  try {
    return p["parse" + capital(rule)](text).toStringTree();
  } catch (e) {
    if (!(e instanceof p.ParseError)) {
      throw e;
    }
    return e.msg.includes("galop:") ? e.msg : "error";
  }
};

const recovering = (p) => (rule, text) => {
  const [root, errors] = p["parse" + capital(rule) + "WithRecovery"](text);
  return errors.length > 0 ? "error" : root.toStringTree();
};

const flavor = (Parser, Lexer) => (rule, text) => {
  const p = new Parser(new CommonTokenStream(new Lexer(new CharStream(text))));
  let errors = 0;
  p.removeErrorListeners();
  p.addErrorListener({ syntaxError: () => errors++ });
  const tree = p[rule]();
  return errors > 0 ? "error" : tree.toStringTree(Parser.ruleNames, p);
};

let failed = false;
function check(what, parse, orders) {
  for (let seed = 0; seed < orders; seed++) {
    const wrong = [];
    for (const [rule, text, want] of shuffled(ROWS, seed)) {
      const got = parse(rule, text);
      if (got !== want) {
        wrong.push(`${rule} ${text}: ${got}, want ${want}`);
      }
    }
    if (wrong.length > 0) {
      failed = true;
      console.error(`${what}, order ${seed}: ${wrong.length} of ${ROWS.length} answers differ:\n  ${wrong.slice(0, 5).join("\n  ")}`);
    }
  }
}

const parser = await load(nativeDir, "fallback_parser");
check("native", native(parser), ORDERS + 1);
check("recovering", recovering(parser), ORDERS + 1);
const { default: FlavorParser } = await load(flavorDir, "FallbackGalopParser");
const { default: FlavorLexer } = await load(flavorDir, "FallbackLexer");
check("antlr flavor", flavor(FlavorParser, FlavorLexer), ORDERS + 1);
for (const constants of [
  { _SCAN_BUILD: 0 },
  { _SCAN_BUILD: 1 },
  { _SCAN_BUILD: Infinity },
  // A walk computes the full-context predictions the parser no longer
  // remembered: here all but the first.
  { _SCAN_BUILD: 0, _KEEP_MAX: 0 },
  // The prediction caches start over at every state they build, or at every few,
  // so again and again in the middle of a parse.
  { _CACHE_CONTEXTS: 1 },
  SMALL,
  { ...SMALL, _SCAN_BUILD: 0 },
]) {
  const p = await variant(nativeDir, "fallback_parser", constants);
  const what = JSON.stringify(constants, (_k, v) => (v === Infinity ? "none" : v));
  check("native with " + what, native(p), 2);
  check("recovering with " + what, recovering(p), 1);
}
// Nothing a program keeps of a parse holds caches that were replaced.
const small = await open(nativeDir, "fallback_parser", SMALL);
await keepsNone("native", small, ROWS.map(([rule, text]) => () => {
  let first;
  try {
    first = small["parse" + capital(rule)](text);
  } catch (e) {
    first = e;
  }
  return [first, small["parse" + capital(rule) + "WithRecovery"](text)];
}));
const smallFlavor = await open(flavorDir, "FallbackGalopParser", SMALL);
await keepsNone("antlr flavor", smallFlavor, ROWS.map(([rule, text]) => () => {
  const p = new smallFlavor.default(new CommonTokenStream(new FlavorLexer(new CharStream(text))));
  p.removeErrorListeners();
  return [p, p[rule]()];
}));
// Nor do the errors of walks whose caches had no room to grow.
const roomless = { _MAX_INTS: 1 << 10 };
const errorsOf = (parses) => parses.map((parse) => () => {
  try {
    parse();
    return null;
  } catch (e) {
    if (!(e instanceof RangeError)) {
      throw e;
    }
    roomErrors++;
    return e;
  }
});
let roomErrors = 0;
const noRoom = await open(nativeDir, "fallback_parser", roomless);
await keepsNone("native, without room", noRoom, errorsOf(ROWS.map(([rule, text]) => () =>
  noRoom["parse" + capital(rule) + "WithRecovery"](text))));
const noRoomFlavor = await open(flavorDir, "FallbackGalopParser", roomless);
await keepsNone("antlr flavor, without room", noRoomFlavor, errorsOf(ROWS.map(([rule, text]) => () => {
  const p = new noRoomFlavor.default(new CommonTokenStream(new FlavorLexer(new CharStream(text))));
  p.removeErrorListeners();
  p[rule]();
})));
if (roomErrors < 20) {
  throw new Error(`only ${roomErrors} errors kept`);
}
if (failed) {
  process.exit(1);
}
console.log(`reuse_order_test: ${ROWS.length} answers in ${ORDERS + 1} orders, ok`);
