// Times galop's TypeScript lexers and parsers, native and antlr flavor,
// against ANTLR's on its two JavaScript runtimes: the `antlr4` npm package (ANTLR's own, with the
// TypeScript parser ANTLR 4.13.1's tool generates) and antlr4ng (with the
// parser antlr4ng-cli generates).
//
// Usage: node bench.mjs <workload>... where each workload is nine arguments:
// <label> <grammar name> <native base> <start rule> <ANTLR dir> <antlr4ng dir>
// <galop dir> <antlr flavor dir> <inputs>. The directories hold the compiled
// lexers and parsers (see parser_test.mjs and antlr_parser_test.mjs); the
// antlr flavor dir is "-" where the antlr flavor is ANTLR's own parser (a
// grammar with code in its parser rules), which is not timed (its cell is
// "—").
// <inputs> is one of
//
//   samples:<file>          the sentences of a galop-sample file
//   json:<file>             a JSON array of strings
//   join:<bytes>:<n>:<file> n inputs of about <bytes> each: the strings
//                           of a JSON array in turn, each between
//                           parentheses, joined with " OR "
//   files:<list>            the files a list names, one a line
//   nth:<n>:<list>          every nth of them, from the first
//
// keeping the inputs every engine parses without a syntax error.
//
// Each engine lexes and parses every input: ANTLR's runtimes as they run by
// default (LL prediction) and in two stages, their fastest: SLL prediction
// with ANTLR's BailErrorStrategy, and an LL parse again where that fails, as
// ANTLR's documentation advises; galop's native lex and parse<Start>; and
// galop's antlr flavor, its lexer and parser classes called as ANTLR's are
// (see engines.mjs). After a pass that fills ANTLR's DFA caches, as in a
// long-running process, each engine runs untimed passes for at least
// WARM_MS, so that a short workload is timed in optimized code, as a long
// one is; then the best of five samples is reported, each the mean pass of
// as many passes as take SAMPLE_MS (one, for a pass that takes longer), as a
// Markdown table, with galop's speed-ups against the fastest
// ANTLR configuration and, for the antlr flavor, against ANTLR's on the
// antlr4 runtime it runs on.

import { engines, inputsOf } from "./engines.mjs";

const PASSES = Number(process.env.PASSES || 5);
const WARM_MS = 1000;
const SAMPLE_MS = 50;

async function workload(label, grammar, base, start, antlrDir, ngDir, galopDir, flavorDir, spec) {
  const all = inputsOf(spec);
  const runs = await engines(grammar, base, start, antlrDir, ngDir, galopDir, flavorDir);
  // The first pass, which also keeps the inputs every engine accepts.
  const texts = all.filter((t) => runs.every(([, run]) => run === null || run(t) === 0));
  const pass = (run) => {
    const t0 = performance.now();
    for (const t of texts) {
      run(t);
    }
    return performance.now() - t0;
  };
  const times = runs.map(([name, run]) => {
    if (run === null) {
      return [name, null];
    }
    let spent = 0;
    while (spent < WARM_MS) {
      spent += pass(run);
    }
    let best = Infinity;
    for (let k = 0; k < PASSES; k++) {
      let n = 0;
      let t = 0;
      do {
        t += pass(run);
        n++;
      } while (t < SAMPLE_MS);
      best = Math.min(best, t / n);
    }
    return [name, best];
  });
  const bytes = texts.reduce((n, t) => n + Buffer.byteLength(t), 0);
  return { label, count: texts.length, dropped: all.length - texts.length, bytes, times };
}

function fmt(ms) {
  if (ms >= 1000) {
    return (ms / 1000).toFixed(2) + " s";
  }
  return ms >= 10 ? ms.toFixed(0) + " ms" : ms.toFixed(1) + " ms";
}

function size(bytes) {
  return bytes >= 1e6 ? (bytes / 1e6).toFixed(1) + " MB" : Math.round(bytes / 1e3) + " KB";
}

const args = process.argv.slice(2);
const rows = [];
for (let i = 0; i + 9 <= args.length; i += 9) {
  rows.push(await workload(...args.slice(i, i + 9)));
}
const names = rows[0].times.map(([n]) => n);
console.log("| Lex and parse, warm | " + names.join(" | ") + " |");
console.log("|---|" + names.map(() => "---:").join("|") + "|");
for (const r of rows) {
  const antlr = r.times.filter(([n]) => !n.startsWith("galop"));
  const antlrBest = Math.min(...antlr.map(([, t]) => t));
  // The antlr flavor runs on the antlr4 runtime: against ANTLR's there.
  const antlr4Best = Math.min(...antlr.filter(([n]) => n.startsWith("antlr4,") || n.startsWith("antlr4 ")).map(([, t]) => t));
  const cells = r.times.map(([n, t]) => t === null ? "—" : n === "galop, antlr flavor" ? fmt(t) + " (" + (antlr4Best / t).toFixed(1) + "×)" :
    n.startsWith("galop") ? fmt(t) + " (" + (antlrBest / t).toFixed(1) + "×)" : fmt(t));
  console.log("| " + r.label + " (" + r.count + " inputs, " + size(r.bytes) + ") | " + cells.join(" | ") + " |");
  if (r.dropped > 0) {
    console.error(r.label + ": " + r.dropped + " inputs dropped (an engine reported a syntax error)");
  }
}
console.log("\nNode " + process.version + "; best of " + PASSES + " warm samples; speed-ups against the fastest ANTLR column, " +
  "the antlr flavor's against the faster antlr4 column.");
