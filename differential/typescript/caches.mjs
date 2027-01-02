// What the prediction caches of galop's TypeScript parsers hold (_Caches), for the
// tests and the performance gate. A parser's module exports none of it, so they
// load a copy that does.

import { readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";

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
  writeFileSync(file, src + "\nexport const cachesNow = () => ({ caches: _caches, width: _WIDTH });\n");
  return import(pathToFileURL(file).href);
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
