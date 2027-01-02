// Checks that the prediction caches of galop's TypeScript parser keep only
// contexts their states hold, on Chain.g4's input, which makes many more.
//
// Usage: node contexts_test.mjs <dir of chain_parser.js> <inputs, a JSON array>

import { readFileSync } from "node:fs";
import { count, open } from "./caches.mjs";

const [dir, file] = process.argv.slice(2);
const inputs = JSON.parse(readFileSync(file, "utf8"));
const m = await open(dir, "chain_parser");

function check(when) {
  const c = count(m);
  console.log(`contexts_test: ${when}: ${c.sllStates} SLL states with ${c.sllContexts} contexts, ${c.fullStates} full-context states with ${c.fullContexts}`);
  if (c.sllContexts !== c.sllHeld || c.fullContexts !== c.fullHeld) {
    throw new Error(`${when}, the states hold ${c.sllHeld} of ${c.sllContexts} SLL contexts and ${c.fullHeld} of ${c.fullContexts} full-context ones`);
  }
  if (c.sllStates < 1000 || c.fullStates < 100) {
    throw new Error("too few states to tell");
  }
}

for (const text of inputs) {
  m.parseProg(text);
}
check("after the inputs");
for (const text of inputs) {
  m.parseProgWithRecovery(text.slice(0, text.length / 2));
}
check("after inputs with errors");
