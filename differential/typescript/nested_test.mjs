// Checks galop's TypeScript parser of Nested.g4, whose predicate parses with the
// same module while a full-context prediction evaluates it. The trees of both
// parses must be ANTLR's.
//
// Usage: node nested_test.mjs with code_test.mjs's arguments, of which it reads
// <antlr dir> and <galop dir>.
//
// Each program is longer than the one before, so that both parses build states
// that the prediction caches do not have yet.

import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { CharStreams, CommonTokenStream } from "antlr4";

const PROGRAMS = 30;
const [antlrDir, galopDir] = process.argv.slice(2);
const load = (dir, name) => import(pathToFileURL(join(dir, name + ".js")).href);
const antlr = await load(antlrDir, "NestedParser");
const { default: Lexer } = await load(antlrDir, "NestedLexer");
const galop = await load(galopDir, "nested_parser");
const { lex } = await load(galopDir, "nested_lexer");

// program is n ifs in one another, the innermost m of them with an else.
const program = (n, m) => "if ".repeat(n) + "x" + " else x".repeat(m);

function antlrTree(text, rule) {
  const p = new antlr.default(new CommonTokenStream(new Lexer(CharStreams.fromString(text))));
  p.removeErrorListeners();
  return p[rule]().toStringTree(antlr.default.ruleNames, p);
}

function same(what, text, got, want) {
  if (got !== want) {
    throw new Error(`${what} ${text}: ${got}, ANTLR's tree is ${want}`);
  }
}

// wanted are ANTLR's trees of the nested programs.
const wanted = new Map();
let nested = 0;
function parseNested(n) {
  const text = program(n + (nested % 7), nested % 5);
  if (!wanted.has(text)) {
    wanted.set(text, antlrTree(text, "plain"));
  }
  // Twice: the second full-context prediction of a kind is cached.
  for (let i = 0; i < 2; i++) {
    same("the nested parse of", text, new galop.NestedParser(lex(text)).parsePlain().toStringTree(), wanted.get(text));
  }
  nested++;
}

for (let n = 1; n <= PROGRAMS; n++) {
  for (let m = 0; m <= Math.min(n, 3); m++) {
    const text = program(n, m);
    const holds = n % 3 !== 0;
    antlr.inner.holds = () => holds;
    const want = antlrTree(text, "prog");
    galop.inner.holds = () => {
      parseNested(n);
      return holds;
    };
    same("the parse of", text, new galop.NestedParser(lex(text)).parseProgWithRecovery()[0].toStringTree(), want);
  }
}
if (nested < PROGRAMS) {
  throw new Error(`only ${nested} nested parses`);
}
console.log(`nested_test: ${PROGRAMS} sizes, ${nested} evaluations with nested parses, ok`);
