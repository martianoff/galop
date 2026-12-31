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
// tokens. The ')' after it is left unread, so the parse runs in LL mode (see
// the grammar).
function program(i: number): string {
  let s = "type t {";
  for (let n = i; n > 0; n >>= 1) {
    s += " f : g" + (n & 1 ? " (a : 1)" : "");
  }
  return s + " } )";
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

// GROUPS call stacks times BOXES depths of boxes are the working set of the
// grammar's shape: over 2^19 configurations, the bound galop 1.0.1's cache
// had. shape is one with BOXES boxes, one in the other, in i groups. It is
// parsed three times, since a call stack's automaton is built the second time
// it is predicted; a fourth pass must find every state it needs. The cache is
// private to the parser, so the test counts the states it puts in its maps.
const GROUPS = 100;
const BOXES = 60;

function shape(i: number): string {
  return "[ ".repeat(i) + "shape s" + " < A 1".repeat(BOXES) + " >".repeat(BOXES) + " ]".repeat(i) + " shape e )";
}

let states = 0;
let configs = 0;
const set = Map.prototype.set;
Map.prototype.set = function (this: Map<unknown, unknown>, key: unknown, value: any) {
  if (typeof key === "string" && value?.key === key && value.edges instanceof Map) {
    states++;
    configs += (key.split(",").length - 1) / 3;
  }
  return set.call(this, key, value);
};
for (let pass = 1; pass <= 4; pass++) {
  if (pass === 4) {
    console.log(`antlr flavor: the shapes keep ${states} full-context states with ${configs} configurations`);
    if (configs <= 1 << 19) {
      throw new Error(`fullcache_antlr: the shapes keep ${configs} configurations, want over 2^19`);
    }
    states = 0;
  }
  for (let i = 1; i <= GROUPS; i++) {
    parse(shape(i));
  }
}
if (states !== 0) {
  throw new Error(`fullcache_antlr: a fourth pass over the shapes computed ${states} full-context states again`);
}
