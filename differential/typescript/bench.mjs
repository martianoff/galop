// Times galop's native TypeScript lexer and parser against ANTLR's two
// JavaScript runtimes: the `antlr4` npm package (ANTLR's own, with the
// TypeScript parser ANTLR 4.13.1's tool generates) and antlr4ng (with the
// parser antlr4ng-cli generates).
//
// Usage: node bench.mjs <workload>... where each workload is eight arguments:
// <label> <grammar name> <native base> <start rule> <ANTLR dir> <antlr4ng dir>
// <galop dir> <inputs>. The directories hold the compiled lexers and parsers
// (see parser_test.mjs). <inputs> is one of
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
// ANTLR's documentation advises; and galop's native lex and parse<Start>
// (see engines.mjs). After one pass to warm up (ANTLR's DFA caches are
// filled, as in a long-running process), the best of five passes is
// reported, as a Markdown table, with galop's speed-up against the fastest
// ANTLR configuration.

import { engines, inputsOf } from "./engines.mjs";

const PASSES = Number(process.env.PASSES || 5);

async function workload(label, grammar, base, start, antlrDir, ngDir, galopDir, spec) {
  const all = inputsOf(spec);
  const runs = await engines(grammar, base, start, antlrDir, ngDir, galopDir);
  // The warm-up pass, which also keeps the inputs every engine accepts.
  const texts = all.filter((t) => runs.every(([, run]) => run(t) === 0));
  const times = runs.map(([name, run]) => {
    let best = Infinity;
    for (let k = 0; k < PASSES; k++) {
      const t0 = performance.now();
      for (const t of texts) {
        run(t);
      }
      best = Math.min(best, performance.now() - t0);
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
for (let i = 0; i + 8 <= args.length; i += 8) {
  rows.push(await workload(...args.slice(i, i + 8)));
}
const names = rows[0].times.map(([n]) => n);
console.log("| Lex and parse, warm | " + names.join(" | ") + " |");
console.log("|---|" + names.map(() => "---:").join("|") + "|");
for (const r of rows) {
  const antlrBest = Math.min(...r.times.slice(0, -1).map(([, t]) => t));
  const cells = r.times.map(([n, t], k) => (k === r.times.length - 1 ? fmt(t) + " (" + (antlrBest / t).toFixed(1) + "×)" : fmt(t)));
  console.log("| " + r.label + " (" + r.count + " inputs, " + size(r.bytes) + ") | " + cells.join(" | ") + " |");
  if (r.dropped > 0) {
    console.error(r.label + ": " + r.dropped + " inputs dropped (an engine reported a syntax error)");
  }
}
console.log("\nNode " + process.version + "; best of " + PASSES + " warm passes; speed-ups against the fastest ANTLR column.");
