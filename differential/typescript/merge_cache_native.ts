// Pins what galop's native TypeScript parser gives on the input ANTLR parses in
// two ways (see //differential/mergecache:MergeCache.g4): the answer of ANTLR's
// second parse, every time. merge_cache_antlr.ts pins both of ANTLR's.

import { ParseError, parseX, parseY3, parseZ0 } from "./mergecache_parser.js";

const CASES: [(src: string) => { toStringTree(): string }, string, string][] = [
  [parseX, "ababbb", "(x a b (x a b b) b)"],
  [parseY3, "aabcb", "(y3 (y0 a (y3 a b c) b))"],
  [parseY3, "aabcba", "error"],
  [parseZ0, "bbbababb", "(z0 (z1 b) (z0 (z1 b) (z0 b) a b) a b)"],
];

for (const [parse, src, want] of [...CASES, ...CASES]) {
  let got = "error";
  try {
    got = parse(src).toStringTree();
  } catch (e) {
    if (!(e instanceof ParseError)) {
      throw e;
    }
  }
  if (got !== want) {
    throw new Error(`merge_cache_native: ${src} gives ${got}, want ${want}`);
  }
}
