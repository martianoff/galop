// fullcache_native.ts's check on galop's antlr-flavor TypeScript parser:
// thousands of distinct FullCache.g4 programs, each a block full-context
// prediction reads to its end, must not grow the heap the process keeps.

import { CharStreams, CommonTokenStream } from "antlr4";
import FullCacheGalopLexer from "./FullCacheGalopLexer.js";
import FullCacheGalopParser from "./FullCacheGalopParser.js";

// WARM programs fill the caches; MORE programs after them may grow the heap
// kept by at most LIMIT bytes.
const WARM = 500;
const MORE = 3000;
const LIMIT = 4 << 20;

// program is the i-th program: a type whose fields, one per binary digit of
// i, take arguments where the digit is 1, so no two programs have the same
// tokens.
function program(i: number): string {
  let s = "type t {";
  for (let n = i; n > 0; n >>= 1) {
    s += " f : g" + (n & 1 ? " (a : 1)" : "");
  }
  return s + " }";
}

function parse(text: string): void {
  new FullCacheGalopParser(new CommonTokenStream(new FullCacheGalopLexer(CharStreams.fromString(text)))).document();
}

// Node.js runs the test without --expose-gc; v8 turns it on, and a new
// context gets the gc function.
const v8 = await import(["node", "v8"].join(":"));
const vm = await import(["node", "vm"].join(":"));
v8.setFlagsFromString("--expose-gc");
const gc: () => void = vm.runInNewContext("gc");

function kept(): number {
  gc();
  gc();
  return (globalThis as any).process.memoryUsage().heapUsed;
}

for (let i = 1; i <= WARM; i++) {
  parse(program(i));
}
const before = kept();
for (let i = WARM + 1; i <= WARM + MORE; i++) {
  parse(program(i));
}
const grown = kept() - before;
console.log(`antlr flavor: ${MORE} more programs grew the heap kept by ${grown >> 10} KB`);
if (grown > LIMIT) {
  throw new Error(`fullcache_antlr: the heap kept grew by ${grown >> 10} KB, want at most ${LIMIT >> 10} KB`);
}
