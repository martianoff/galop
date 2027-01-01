// Pins the input ANTLR's JavaScript runtime parses in two ways (see
// //differential/mergecache:MergeCache.g4): what its first parse gives, and what
// its second and galop's antlr flavor give, every time.

import { CharStreams, CommonTokenStream, DFA, ErrorListener, Parser, ParserRuleContext, Recognizer, Token } from "antlr4";
import MergeCacheGalopParser from "./MergeCacheGalopParser.js";
import MergeCacheLexer from "./MergeCacheLexer.js";
import MergeCacheParser from "./MergeCacheParser.js";

// The rule, the input, ANTLR's first answer and its second, which is galop's.
const CASES: ["x" | "y3" | "z0", string, string, string][] = [
  ["x", "ababbb", "(x a b (x a b b))", "(x a b (x a b b) b)"],
  ["y3", "aabcb", "(y3 a a b c)", "(y3 (y0 a (y3 a b c) b))"],
  // Not the tree alone: here the second parse reports a syntax error.
  ["y3", "aabcba", "(y3 a a b c)", "error"],
  ["z0", "bbbababb", "(z0 (z1 b b) (z0 b) a b)", "(z0 (z1 b) (z0 (z1 b) (z0 b) a b) a b)"],
];

class Errors extends ErrorListener<Token> {
  n = 0;

  syntaxError(_r: Recognizer<Token>, _symbol: Token, _line: number, _column: number, _msg: string): void {
    this.n++;
  }
}

function answer(p: Parser & Record<"x" | "y3" | "z0", () => ParserRuleContext>, rule: "x" | "y3" | "z0"): string {
  const errors = new Errors();
  p.removeErrorListeners();
  p.addErrorListener(errors);
  const tree = p[rule]();
  return errors.n > 0 ? "error" : tree.toStringTree(MergeCacheParser.ruleNames, p);
}

function check(who: string, src: string, got: string, want: string): void {
  if (got !== want) {
    throw new Error(`merge_cache_antlr: ${who} of ${src} gives ${got}, want ${want}`);
  }
}

const tokens = (src: string): CommonTokenStream => new CommonTokenStream(new MergeCacheLexer(CharStreams.fromString(src)));

for (const [rule, src, first, second] of CASES) {
  // As in a fresh process.
  MergeCacheParser.DecisionsToDFA = MergeCacheParser._ATN.decisionToState.map((s, i) => new DFA(s, i));
  check("ANTLR's first parse", src, answer(new MergeCacheParser(tokens(src)), rule), first);
  check("ANTLR's second parse", src, answer(new MergeCacheParser(tokens(src)), rule), second);
  for (let i = 0; i < 2; i++) {
    check("galop's parse", src, answer(new MergeCacheGalopParser(tokens(src)), rule), second);
  }
}
