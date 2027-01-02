// Checks that a recovering parse of //differential/endless:Endless.g4, which has rules
// no input ends, ends with galop's native TypeScript parser: with the syntax errors up
// to there, one that names the rule, and the tree built so far. endless_antlr.ts checks
// the antlr flavor.

import { parseSWithRecovery } from "./endless_parser.js";

// The inputs, with the tree and the errors, the same in every target.
const CASES: [string, string, string[]][] = [
  ["", "s", ["line 1:0 mismatched input '<EOF>' expecting {'k', 'm', 'x'}"]],
  ["x", "(s (a (b x) (a b (a (b <EOF>)))))", ["line 1:1 mismatched input '<EOF>' expecting 'x'", "line 1:1 parse stopped: rule a can never end, it calls itself again without reading a token"]],
  ["x x", "(s (a (b x) (a (b x) (a b (a (b <EOF>))))))", ["line 1:3 mismatched input '<EOF>' expecting 'x'", "line 1:3 parse stopped: rule a can never end, it calls itself again without reading a token"]],
  ["x y", "(s (a (b x) (a (b y) (a b (a (b <EOF>))))))", ["line 1:2 mismatched input 'y' expecting 'x'", "line 1:3 parse stopped: rule a can never end, it calls itself again without reading a token"]],
  ["y", "(s y)", ["line 1:0 mismatched input 'y' expecting {'k', 'm', 'x'}"]],
  ["k", "(s k (t u) <EOF>)", ["line 1:1 mismatched input '<EOF>' expecting 'y'"]],
  ["k y", "(s k (t (u y (t u))) <EOF>)", ["line 1:3 mismatched input '<EOF>' expecting 'y'"]],
  ["k y y x", "(s k (t (u y (t (u y (t (t u) x))))) <EOF>)", ["line 1:6 mismatched input 'x' expecting 'y'"]],
  ["k x", "(s k (t (t u) x) <EOF>)", ["line 1:2 mismatched input 'x' expecting 'y'"]],
  ["m", "(s m (l b (l (b <EOF>))))", ["line 1:1 mismatched input '<EOF>' expecting 'x'", "line 1:1 parse stopped: rule l can never end, it calls itself again without reading a token"]],
  ["m x", "(s m (l (b x) (l b (l (b <EOF>)))))", ["line 1:3 mismatched input '<EOF>' expecting 'x'", "line 1:3 parse stopped: rule l can never end, it calls itself again without reading a token"]],
  ["m x y", "(s m (l (b x) (l b (l (b y) (l (b <EOF>))))))", ["line 1:4 mismatched input 'y' expecting 'x'", "line 1:5 parse stopped: rule l can never end, it calls itself again without reading a token"]],
  ["m y x y", "(s m (l (b y x) (l b (l (b y) (l (b <EOF>))))))", ["line 1:2 extraneous input 'y' expecting 'x'", "line 1:6 mismatched input 'y' expecting 'x'", "line 1:7 parse stopped: rule l can never end, it calls itself again without reading a token"]],
];

for (const [src, tree, errors] of CASES) {
  const [root, found] = parseSWithRecovery(src);
  const answer = JSON.stringify([root.toStringTree(), found.map((e) => `line ${e.line}:${e.column} ${e.msg}`)]);
  const want = JSON.stringify([tree, errors]);
  if (answer !== want) {
    throw new Error(`endless_native: ${src} gives ${answer}, want ${want}`);
  }
}
