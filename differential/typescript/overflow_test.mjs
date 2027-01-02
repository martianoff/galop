// Checks that a stack overflow a program catches leaves galop's TypeScript parser
// right: what prediction stores for later parses must be complete before they can
// see it.
//
// Usage: node overflow_test.mjs <dir of overflow_parser.js> [small], with small for
// caches that start over every few states (see caches.mjs).
//
// It parses an input of Overflow.g4 (see //differential/java) at every stack depth
// at which the parse overflows, each time in a new instance of the parser's module,
// and then a list of inputs in the same one. They must get the answers they get
// without an overflow before. It runs in V8's interpreter, where a function's frame
// has the same size every time.

import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";
import { open, released, SMALL } from "./caches.mjs";

const FLAGS = ["--no-opt", "--no-sparkplug", "--no-maglev"];
if (!process.execArgv.includes(FLAGS[0])) {
  execFileSync(process.execPath, [...FLAGS, fileURLToPath(import.meta.url), ...process.argv.slice(2)], { stdio: "inherit" });
  process.exit(0);
}

// WARM are inputs whose prediction never falls back. After them, making the start
// states a fallback asks for is what takes INPUT the most stack.
const WARM = ["ab", "bca", "cba", "+ab"];
const INPUT = "baa";
// AFTER begins with an input whose error makes a second state of those ANTLR takes
// for one, and then one whose fallback asks for all start states.
const AFTER = ["babbc", "babb", "baa", "bbb", "b+bbbab*babb", "xxd"];
const [dir, small] = process.argv.slice(2);
Error.stackTraceLimit = Infinity;

async function fresh() {
  const m = await open(dir, "overflow_parser", small ? SMALL : {});
  const parser = (text) => {
    try {
      return m.parseE0(text).toStringTree();
    } catch (e) {
      if (e instanceof m.ParseError) {
        return e.toString();
      }
      throw e;
    }
  };
  WARM.forEach(parser);
  // restarts is how often the prediction caches started over in the parses since.
  const before = m.cachesNow().resets;
  parser.restarts = () => m.cachesNow().resets - before;
  return parser;
}

const at = (depth, parser) => (depth === 0 ? parser(INPUT) : at(depth - 1, parser));

// overflow is the functions on the stack where the parse overflows it from depth
// calls down, or null if it does not.
function overflow(depth, parser) {
  try {
    at(depth, parser);
    return null;
  } catch (e) {
    if (!(e instanceof RangeError)) {
      throw e;
    }
    return e.stack;
  }
}

const answers = (parser) => AFTER.map(parser).join("\n  ");
const want = answers(await fresh());
let low = 0;
let high = 1 << 20;
while (high - low > 1) {
  const mid = (low + high) >> 1;
  if (overflow(mid, await fresh()) !== null) {
    high = mid;
  } else {
    low = mid;
  }
}
// From where the parse just overflows to where the stack is used up before the
// parser runs.
const problems = [];
let inside = 0;
let starting = 0;
let restarted = 0;
let outside = 0;
for (let depth = high; outside < 20; depth++) {
  const parser = await fresh();
  const stack = overflow(depth, parser);
  if (stack === null) {
    continue;
  }
  if (!stack.includes("_parse")) {
    outside++;
    continue;
  }
  outside = 0;
  inside++;
  if (stack.includes("_scanStarts")) {
    starting++;
  }
  if (parser.restarts() > 0) {
    restarted++;
  }
  let got;
  try {
    got = answers(parser);
  } catch (e) {
    got = e.stack.split("\n", 2).join(" ");
  }
  if (got !== want) {
    problems.push(`depth ${depth}, overflow in ${stack.split("\n").slice(1, 6).map((l) => l.trim().split(" ")[1]).join(" < ")}:\n  ${got}\nwant\n  ${want}`);
  }
}
console.log(`overflow_test: ${problems.length} problems, ${inside} overflows in the parser, ${starting} of them making the start states, ${restarted} after the caches started over`);
problems.slice(0, 3).forEach((p) => console.error(p));
if (small) {
  // The errors a program keeps of overflows hold no caches that were replaced.
  const m = await open(dir, "overflow_parser", SMALL);
  const parser = (text) => m.parseE0(text);
  const caches = [];
  const errors = [];
  for (let depth = high; depth < high + inside; depth += 5) {
    caches.push(new WeakRef(m.cachesNow().caches));
    try {
      at(depth, parser);
    } catch (e) {
      if (e instanceof RangeError) {
        errors.push(e);
      }
    }
    AFTER.forEach((text) => {
      try {
        parser(text);
      } catch {
        // A syntax error.
      }
    });
  }
  await released("overflow_test, errors kept", m, caches, errors);
  if (errors.length < 20) {
    throw new Error(`only ${errors.length} errors kept`);
  }
}
if (problems.length > 0 || inside < 20 || (small ? restarted : starting) === 0) {
  process.exit(1);
}
