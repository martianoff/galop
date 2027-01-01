// Checks the order in which galop's TypeScript parser of PredAnd.g4 evaluates
// conjunctions of predicates.
//
// Usage: node pred_and_test.mjs with code_test.mjs's arguments, of which it reads
// <antlr dir>, <galop dir> and <programs>.
//
// ANTLR's JavaScript runtime seeds the order of an OR of conjunctions at random
// when it loads, so its trace is compared only by which predicates it has, pair
// by pair. galop's order must not depend on what the process parsed before: each
// program's trace must be the one it gives first, whatever came before it.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { CharStreams, CommonTokenStream, DFA } from "antlr4";

const [antlrDir, galopDir, , , , , programsPath] = process.argv.slice(2);
const PROGRAMS = readFileSync(programsPath, "utf8").split("\n").filter((l) => l !== "" && !l.startsWith("//"));
const url = (dir, name) => pathToFileURL(join(dir, name + ".js")).href;
const antlr = await import(url(antlrDir, "PredAndParser"));
const { default: Lexer } = await import(url(antlrDir, "PredAndLexer"));
const { lex } = await import(url(galopDir, "predand_lexer"));

function antlrTrace(text) {
  antlr.trace.length = 0;
  const p = new antlr.default(new CommonTokenStream(new Lexer(CharStreams.fromString(text))));
  p.removeErrorListeners();
  // As in a fresh process.
  p._interp.decisionToDFA = p._interp.atn.decisionToState.map((s, i) => new DFA(s, i));
  p.prog();
  return antlr.trace.slice();
}

// galop is a function for galop's trace of a text in a new instance of its
// parser's module, which has nothing cached.
let instances = 0;
async function galop() {
  const m = await import(url(galopDir, "predand_parser") + "?" + ++instances);
  return (text) => {
    m.trace.length = 0;
    new m.PredAndParser(lex(text)).parseProgWithRecovery();
    return m.trace.slice();
  };
}

// permutations of list.
function* permutations(list) {
  if (list.length === 0) {
    yield [];
  }
  for (const [i, x] of list.entries()) {
    for (const rest of permutations(list.toSpliced(i, 1))) {
      yield [x, ...rest];
    }
  }
}

const problems = [];
const alone = new Map();
for (const text of PROGRAMS) {
  const trace = (await galop())(text);
  alone.set(text, trace.join(" "));
  const want = antlrTrace(text);
  if (trace.toSorted().join(" ") !== want.toSorted().join(" ")) {
    problems.push(`${text}: ${trace}, ANTLR evaluates ${want}`);
  }
}
let parses = 0;
for (const order of permutations(PROGRAMS.slice(0, 4))) {
  const trace = await galop();
  for (const text of [...order, ...PROGRAMS]) {
    parses++;
    const got = trace(text).join(" ");
    if (got !== alone.get(text)) {
      problems.push(`${text}, after ${order.join(", ")}: ${got}, alone ${alone.get(text)}`);
    }
  }
}
if (new Set(alone.values()).size < 4 || problems.length > 0) {
  console.error(`pred_and_test: ${problems.length} problems\n${problems.slice(0, 10).join("\n")}`);
  process.exit(1);
}
console.log(`pred_and_test: ${PROGRAMS.length} programs, ${parses} parses, ok`);
