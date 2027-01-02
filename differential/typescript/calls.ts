// Checks a program's second and later calls of rule methods on one parser.
//
// ANTLR's error strategy goes on in the state the call before left it in, until
// a token matches, the parser is reset or it gets another strategy. galop's
// antlr flavor must report the same errors and build the same trees as ANTLR's
// parser, and leave the strategy in the same state, for all inputs of up to 5
// tokens (4 where something happens between the calls) of
// //differential/calls:Calls.g4.

import { BailErrorStrategy, CharStreams, CommonTokenStream, DefaultErrorStrategy } from "antlr4";
import CallsGalopParser from "./CallsGalopParser.js";
import CallsLexer from "./CallsLexer.js";
import CallsParser from "./CallsParser.js";

// The runtime's declarations have neither the strategy nor reset.
type AnyParser = any;

const tokens = (text: string): CommonTokenStream => new CommonTokenStream(new CallsLexer(CharStreams.fromString(text)));

// SCENARIOS are what the program does after call i.
const SCENARIOS: Record<string, (p: AnyParser, i: number, text: string, strategies: unknown[]) => void> = {
  nothing: () => {},
  list: () => {},
  bail: () => {},
  reset: (p) => p.reset(),
  "new stream": (p, _i, text) => p.setTokenStream(tokens(text)),
  "new strategy": (p) => {
    p._errHandler = new DefaultErrorStrategy();
  },
  "two strategies in turn": (p, i, _text, strategies) => {
    p._errHandler = strategies[(i + 1) % 2];
  },
};

// run is what three rule calls give. For "list" the second is list, else all
// are stat.
function run(p: AnyParser, name: string, text: string): string {
  const heard: string[] = [];
  p.removeErrorListeners();
  p.addErrorListener({
    syntaxError(_r: unknown, _t: unknown, line: number, column: number, msg: string, e: AnyParser): void {
      heard.push(`${line}:${column} ${msg} @${e?.offendingState}`);
    },
    reportAmbiguity(): void {},
    reportAttemptingFullContext(): void {},
    reportContextSensitivity(): void {},
  });
  if (name === "bail") {
    p._errHandler = new BailErrorStrategy();
  }
  const strategies = [p._errHandler, new DefaultErrorStrategy()];
  for (let i = 0; i < 3; i++) {
    try {
      const tree = name === "list" && i === 1 ? p.list() : p.stat();
      heard.push(tree.toStringTree(CallsParser.ruleNames, p));
    } catch (e) {
      if (name !== "bail") {
        throw e;
      }
      heard.push("cancelled");
    }
    heard.push(String(p._errHandler.errorRecoveryMode));
    SCENARIOS[name](p, i, text, strategies);
  }
  return [...heard, p._syntaxErrors].join(" | ");
}

// inputs are all the inputs of up to tokens tokens.
function inputs(tokens: number): string[] {
  const all = [""];
  for (let n = 0, from = 0; n < tokens; n++) {
    const to = all.length;
    for (const text of all.slice(from, to)) {
      all.push(...["a", "b", "c", "(", ")"].map((t) => text + t));
    }
    from = to;
  }
  return all;
}

const problems: string[] = [];
let count = 0;
for (const name of Object.keys(SCENARIOS)) {
  for (const text of inputs(name === "nothing" || name === "list" ? 5 : 4)) {
    count++;
    const want = run(new CallsParser(tokens(text)), name, text);
    const got = run(new CallsGalopParser(tokens(text)), name, text);
    if (got !== want) {
      problems.push(`${name}, ${JSON.stringify(text)}:\n got ${got}\nwant ${want}`);
    }
  }
}
if (problems.length > 0) {
  throw new Error(`${problems.length} inputs differ\n${problems.slice(0, 5).join("\n")}`);
}
console.log(`calls: ${count} inputs, ok`);
