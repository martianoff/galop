// Checks galop's TypeScript parser of Nested.g4, whose predicate parses with the
// same module while a full-context prediction evaluates it. The trees of both
// parses must be ANTLR's.
//
// Usage: node nested_test.mjs with code_test.mjs's arguments, of which it reads
// <antlr dir> and <galop dir>.
//
// Each program is longer than the one before, so that both parses build states
// that the prediction caches do not have yet. They run again with caches that start
// over every few states. Nothing the program keeps of those parses may hold caches
// that were replaced: the grammar has code, so a parser keeps its last walk, which
// used the same ones to its end.

import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { CharStreams, CommonTokenStream } from "antlr4";
import { keepsNone, open, SMALL } from "./caches.mjs";

const PROGRAMS = 30;
const [antlrDir, galopDir] = process.argv.slice(2);
const load = (dir, name) => import(pathToFileURL(join(dir, name + ".js")).href);
const antlr = await load(antlrDir, "NestedParser");
const { default: Lexer } = await load(antlrDir, "NestedLexer");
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

// check parses the programs with galop's parser module galop.
function check(what, galop) {
  let nested = 0;
  const parseNested = (n) => {
    const text = program(n + (nested % 7), nested % 5);
    if (!wanted.has(text)) {
      wanted.set(text, antlrTree(text, "plain"));
    }
    // Twice: the second full-context prediction of a kind is cached.
    for (let i = 0; i < 2; i++) {
      same("the nested parse of", text, new galop.NestedParser(lex(text)).parsePlain().toStringTree(), wanted.get(text));
    }
    nested++;
  };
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
  console.log(`nested_test: ${what}: ${PROGRAMS} sizes, ${nested} evaluations with nested parses, ok`);
}

check("the parser", await load(galopDir, "nested_parser"));
const small = await open(galopDir, "nested_parser", SMALL);
check("with small caches", small);

const parses = [];
for (let n = 1; n <= PROGRAMS; n++) {
  // Valid, and without the last token.
  for (const text of [program(n, 1), program(n, 1).slice(0, -2)]) {
    for (const rule of ["Plain", "Plain", "Prog"]) {
      parses.push(() => {
        const p = new small.NestedParser(lex(text));
        return [p, p["parse" + rule + "WithRecovery"](), p.result];
      });
    }
  }
}
await keepsNone("nested_test", small, parses);

// An action that throws ends a walk in SLL mode, after which the parser still
// takes errors that code reports, as ANTLR's does.
const thrown = new Error("the action's");
Object.defineProperty(small.inner, "holds", { get: () => () => true, set: () => { throw thrown; } });
const p = new small.NestedParser(lex(program(3, 1)));
try {
  p._walkAs(small.RULE_NAMES.indexOf("acts"), false, [], true);
  throw new Error("the action did not throw");
} catch (e) {
  if (e !== thrown) {
    throw e;
  }
}
p.notifyErrorListeners("told");
if (p.getNumberOfSyntaxErrors() !== 1) {
  throw new Error(`${p.getNumberOfSyntaxErrors()} errors after one was reported`);
}
