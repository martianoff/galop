// Checks the bound of the prediction caches of galop's TypeScript parser (_Caches),
// with a copy of Chain.g4's parser whose caches may keep LIMIT contexts, where the
// inputs need several times as many.
//
// Usage: node bound_test.mjs <dir of chain_parser.js> <inputs, a JSON array>
//
// The trees and errors must be those of the parser as galop writes it, whose caches
// do not start over on them. After a parse the caches must be within the bound but
// for what one prediction adds. A large input with a syntax error near its end goes
// past the bound, as the parse that recovers from it uses the same caches to its
// end; nothing may keep those after it.
//
// Where the arrays of the caches may not grow as large as they have to, a parse must
// give the same answer with caches that started over, or end with a RangeError where
// it is a walk, and the parses after it must not fail for that.
//
// The bound itself must be a quarter of V8's heap limit here, and the fixed one
// where the runtime does not say what that is.

import { readFileSync } from "node:fs";
import v8 from "node:v8";
import { count, keepsNone, open, released } from "./caches.mjs";

const LIMIT = 50_000;
// MORE is what a prediction may add to full caches.
const MORE = 25_000;
const [dir, file] = process.argv.slice(2);
const inputs = JSON.parse(readFileSync(file, "utf8"));

const { getBuiltinModule } = process;
const quarter = v8.getHeapStatistics().heap_size_limit / 4;
const fixed = 1 << 28;
const heap = (limit) => () => ({ getHeapStatistics: () => ({ heap_size_limit: limit }) });
const bound = async (what, value, want) => {
  process.getBuiltinModule = value;
  const got = (await open(dir, "chain_parser")).cachesNow().bound;
  process.getBuiltinModule = getBuiltinModule;
  if (got !== want) {
    throw new Error(`${what}, the bound is ${got} bytes, want ${want}`);
  }
};
await bound("in Node.js", getBuiltinModule, getBuiltinModule === undefined ? fixed : quarter);
await bound("without getBuiltinModule", undefined, fixed);
await bound("without node:v8", () => undefined, fixed);
await bound("where it throws", () => { throw new Error("not here"); }, fixed);
await bound("where the limit is 0", heap(0), fixed);
await bound("with a heap of 64 GB", heap(2 ** 36), 2 ** 31);
await bound("with a heap of 1 byte", heap(1), 2 ** 24);
Object.defineProperty(process.versions, "bun", { value: "1", configurable: true });
await bound("in Bun", getBuiltinModule, fixed);
delete process.versions.bun;

const whole = await open(dir, "chain_parser");
const small = await open(dir, "chain_parser", { _CACHE_CONTEXTS: LIMIT });
const answer = (m, text) => {
  const [root, errors] = m.parseProgWithRecovery(text);
  return root.toStringTree() + "\n" + errors.join("\n");
};
const contexts = () => {
  const c = count(small);
  return c.sllContexts + c.fullContexts;
};
function same(text) {
  if (answer(small, text) !== answer(whole, text)) {
    throw new Error(`with a bound, another tree or other errors for an input of ${text.length} characters`);
  }
}

let most = 0;
for (let pass = 0; pass < 2; pass++) {
  for (const text of inputs) {
    same(text);
    most = Math.max(most, contexts());
  }
}
const { resets } = small.cachesNow();
console.log(`bound_test: ${resets} restarts, at most ${most} contexts after a parse`);
if (resets < 10 || most > LIMIT + MORE) {
  throw new Error(`want at least 10 restarts, and at most ${LIMIT + MORE} contexts`);
}
if (whole.cachesNow().resets !== 0) {
  throw new Error("the parser as it is started over too");
}

// One large input that lacks its last token.
const joined = inputs.join("\n");
const large = joined.slice(0, joined.lastIndexOf(";"));
await keepsNone("bound_test", small, [() => small.parseProgWithRecovery(large), () => same(large)]);
if (contexts() > LIMIT + MORE) {
  throw new Error("the large input's own caches stayed");
}

// Arrays of 65,536 numbers at most, where whole inputs need far more.
const tight = await open(dir, "chain_parser", { _MAX_INTS: 1 << 16 });
let parsed = 0;
let failed = 0;
const errors = [];
const caches = [];
for (const text of inputs) {
  // Pieces that end with a semicolon: statements, and broken ones.
  for (const piece of text.split(/(?<=;) /)) {
    for (let pass = 0; pass < 2; pass++) {
      caches.push(new WeakRef(tight.cachesNow().caches));
      try {
        if (answer(tight, piece) !== answer(whole, piece)) {
          throw new Error(`with small arrays, another tree or other errors for ${piece}`);
        }
        parsed++;
      } catch (e) {
        if (!(e instanceof RangeError)) {
          throw e;
        }
        failed++;
        errors.push(e);
      }
      // What failed may not keep a small input from being parsed.
      if (answer(tight, "a = b ;") !== answer(whole, "a = b ;")) {
        throw new Error("another tree after a parse that failed");
      }
    }
  }
}
// What the program keeps of the walks that failed, their errors, may hold none of
// the caches that had no room.
await released("bound_test, errors kept", tight, caches, errors);
const tightResets = tight.cachesNow().resets;
console.log(`bound_test: with small arrays, ${parsed} parses, ${failed} without room, ${tightResets} restarts`);
if (parsed < 9 * failed || tightResets < 10) {
  throw new Error("want at least 10 restarts, and nine in ten parses to end");
}
