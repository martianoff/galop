// Checks a port of ANTLR visitor and listener code to galop's typed API:
// calc_port.ts, compiled with tsc --strict against galop's Calc parser, must
// give what the same code, written against the contexts ANTLR generates for
// Calc.g4 (antlrRender below), gives on ANTLR's trees.
//
// Usage: node port_test.mjs <ANTLR dir> <galop dir> <samples>
//
// <ANTLR dir> holds ANTLR's CalcLexer.js and CalcParser.js; <galop dir>
// galop's modules and calc_port.js. The inputs are the galop-sample
// sentences in <samples>. It exits 1 on any difference, or when no input is
// valid.

import { readFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { CharStreams, CommonTokenStream, ParseTreeWalker } from "antlr4";

const [antlrDir, galopDir, samplePath] = process.argv.slice(2);
const load = async (dir, name) => import(pathToFileURL(join(dir, name + ".js")).href);
const Lexer = (await load(antlrDir, "CalcLexer")).default;
const Parser = (await load(antlrDir, "CalcParser")).default;
const port = await load(galopDir, "calc_port");

// render is calc_port.ts's Printer and Targets as written for ANTLR's
// contexts, the code the port started from.
function render(ctx) {
  switch (ctx.constructor.name) {
    case "ProgContext":
      return ctx.stat_list().map(render).join("\n");
    case "AssignContext":
      return ctx._target.text + " := " + render(ctx._value);
    case "PrintContext":
      return "print(" + ctx._args.map(render).join(", ") + ")";
    case "BlockContext":
      return "{ " + ctx._body.map(render).join("; ") + " }";
    case "IfContext":
      return "if " + render(ctx._cond) + " then " + render(ctx._then) +
        (ctx._otherwise ? " else " + render(ctx._otherwise) : "");
    case "ExprContext": {
      let acc = render(ctx._left);
      for (let i = 0; i < ctx._ops.length; i++) {
        acc = "(" + acc + " " + ctx._ops[i].text + " " + render(ctx._rights[i]) + ")";
      }
      return acc;
    }
    case "TermContext": {
      let acc = render(ctx.factor(0));
      for (let i = 1; i < ctx.getChildCount(); i += 2) {
        acc = "(" + acc + " " + ctx.getChild(i).getText() + " " + render(ctx.getChild(i + 1)) + ")";
      }
      return acc;
    }
    case "FactorContext":
      return ctx._inner ? "-" + render(ctx._inner) : render(ctx._atom);
    case "PrimaryContext": {
      if (ctx._name) {
        return ctx._name.text + "(" + ctx._args.map(render).join(", ") + ")";
      }
      const literal = ctx.INT() ?? ctx.ID();
      return literal !== null ? literal.getText() : "[" + render(ctx.expr(0)) + "]";
    }
  }
  throw new Error("no case for " + ctx.constructor.name);
}

function antlrRender(text) {
  const p = new Parser(new CommonTokenStream(new Lexer(CharStreams.fromString(text))));
  p.removeErrorListeners();
  const tree = p.prog();
  if (p.syntaxErrorsCount > 0) {
    return null;
  }
  let depth = 0;
  const out = [];
  ParseTreeWalker.DEFAULT.walk({
    enterEveryRule: (ctx) => {
      if (ctx.constructor.name === "BlockContext") {
        depth++;
      } else if (ctx.constructor.name === "AssignContext") {
        out.push(ctx._target.text + "@" + depth);
      }
    },
    exitEveryRule: (ctx) => {
      if (ctx.constructor.name === "BlockContext") {
        depth--;
      }
    },
    visitTerminal: () => {},
    visitErrorNode: () => {},
  }, tree);
  return render(tree) + "\nassigns " + out.join(" ");
}

// samples are the sentences of a galop-sample file: each is its length in
// bytes on a line, then its text and a newline.
function samples(path) {
  const data = readFileSync(path);
  const out = [];
  let i = 0;
  while (i < data.length) {
    const j = data.indexOf(10, i);
    const n = Number(data.subarray(i, j).toString());
    out.push(data.subarray(j + 1, j + 1 + n).toString("utf8"));
    i = j + 1 + n + 1;
  }
  return out;
}

const problems = [];
let valid = 0;
for (const text of samples(samplePath)) {
  const want = antlrRender(text);
  if (want === null) {
    continue;
  }
  valid++;
  const got = port.render(text);
  if (got !== want) {
    problems.push(JSON.stringify(text.slice(0, 80)) + ":\n  ANTLR " + want.slice(0, 300) + "\n  galop " + got.slice(0, 300));
  }
}
console.log(valid + " valid inputs, " + problems.length + " problems");
for (const p of problems.slice(0, 10)) {
  console.log(p);
}
process.exit(problems.length > 0 || valid === 0 ? 1 : 0);
