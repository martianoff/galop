// What the prediction caches of galop's TypeScript parsers hold (_Caches), for the
// tests and the performance gate. A parser's module exports none of it, so they
// load a copy that does.

import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { setTimeout } from "node:timers/promises";
import { pathToFileURL } from "node:url";
import v8 from "node:v8";
import vm from "node:vm";

let copies = 0;

// open loads a copy of parser module name of directory dir that also exports
// cachesNow, which gives its prediction caches, with constants changed, each of
// which must be there once.
export async function open(dir, name, constants = {}) {
  let src = readFileSync(join(dir, name + ".js"), "utf8");
  for (const [constant, value] of Object.entries(constants)) {
    const parts = src.split(new RegExp(`^const ${constant} = .*;$`, "m"));
    if (parts.length !== 2) {
      throw new Error(`${name}.js declares ${constant} ${parts.length - 1} times`);
    }
    src = parts.join(`const ${constant} = ${value};`);
  }
  const file = join(dir, `${name}_copy${++copies}.js`);
  writeFileSync(file, src + "\nexport const cachesNow = () => ({ caches: _caches, width: _WIDTH, resets: _resets, bound: _CACHE_BYTES });\n");
  return import(pathToFileURL(file).href);
}

// SMALL makes a parser's prediction caches start over every few states, in the
// middle of a parse.
export const SMALL = { _CACHE_CONTEXTS: 20 };

// keepsNone checks that nothing a program keeps of a parse holds on to prediction
// caches that were replaced, in module m, which open loaded with SMALL. parses are
// functions that parse and return what to keep.
export async function keepsNone(what, m, parses) {
  const kept = [];
  const made = [];
  for (const parse of parses) {
    made.push(new WeakRef(m.cachesNow().caches));
    kept.push(parse());
  }
  await released(what, m, made, kept);
  if (m.cachesNow().resets < 10) {
    throw new Error(`${what}: the caches were replaced only ${m.cachesNow().resets} times`);
  }
}

// released checks that of made, weak references to caches module m had, only the
// current ones are there while the program keeps kept.
export async function released(what, m, made, kept) {
  v8.setFlagsFromString("--expose-gc");
  const gc = vm.runInNewContext("gc");
  let alive = 0;
  for (let i = 0; i < 20; i++) {
    // A WeakRef holds what it gave until the program waits.
    await setTimeout(5);
    gc();
    alive = new Set(made.map((r) => r.deref()).filter((c) => c !== undefined && c !== m.cachesNow().caches)).size;
    if (alive === 0) {
      break;
    }
  }
  console.log(`${what}: ${kept.length} results kept hold ${alive} replaced caches, of ${m.cachesNow().resets}`);
  // kept.length keeps them to here.
  if (alive > 0 && kept.length > 0) {
    throw new Error(`${what}: what the program keeps holds ${alive} caches that were replaced`);
  }
}

// held is how many contexts of pool the contexts ids reach, and EMPTY. A parent's
// id is below its child's.
function held(pool, ids) {
  const reached = new Uint8Array(pool.kept);
  reached[0] = 1;
  for (const id of ids) {
    reached[id] = 1;
  }
  let n = 0;
  for (let id = pool.kept - 1; id >= 0; id--) {
    if (reached[id] === 1) {
      n++;
      for (let i = pool.start[id] + 1; i < pool.start[id + 1]; i += 2) {
        if (pool.data[i] >= 0) {
          reached[pool.data[i]] = 1;
        }
      }
    }
  }
  return n;
}

// count counts the caches of module m, which open loaded: the states of the SLL
// DFAs and of the full-context automata, the contexts kept for each, and those of
// them the states' configurations reach.
export function count(m) {
  const { caches, width } = m.cachesNow();
  const sll = [];
  let sllStates = 0;
  for (const dfa of caches.dfas) {
    for (const st of [...dfa.starts.values(), ...dfa.states]) {
      if (st !== null) {
        sllStates++;
        // State, alternative, context and more of each configuration.
        for (let i = st.at + 2; i < st.at + st.length; i += width) {
          sll.push(caches.configs[i]);
        }
      }
    }
  }
  const full = [];
  for (const key of caches.fullStates.keys()) {
    // The decision, then state, alternative and context of each configuration.
    const a = key.split(",");
    for (let i = 3; i < a.length; i += 3) {
      full.push(+a[i]);
    }
  }
  return {
    sllStates,
    sllContexts: caches.sllPool.kept,
    sllHeld: held(caches.sllPool, sll),
    fullStates: caches.fullStates.size,
    fullContexts: caches.fullPool.kept,
    fullHeld: held(caches.fullPool, full),
  };
}
