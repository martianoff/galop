// The TypeScript target's antlr-flavor API for a grammar with code in its
// parser rules, as docs/api/typescript.md documents it, called on Code.g4's
// parser: ANTLR's parser, which runs the code, with galop's parse<Rule>
// methods, which take the rule's arguments. It is compiled with tsc --strict
// against galop's CodeGalopParser.ts and the declarations of ANTLR's
// CodeParser.ts and the antlr4 package, so a renamed or removed name, or a
// changed type, fails the build; run under Node.js, it fails when a name
// stops doing what the reference says.

import { CharStreams, CommonTokenStream, ErrorListener, Recognizer, Token } from "antlr4";
import CodeGalopLexer from "./CodeGalopLexer.js";
import CodeGalopParser, { CodeGalopSyntaxError, ProgContext, trace } from "./CodeGalopParser.js";

function check(ok: boolean, what: string): void {
  if (!ok) {
    throw new Error("code_antlr_api: " + what);
  }
}

function same<T>(got: T, want: T, what: string): void {
  check(JSON.stringify(got) === JSON.stringify(want), `${what}: got ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
}

// Errors records what the error listeners hear, as "who L:C msg".
class Errors<T> extends ErrorListener<T> {
  constructor(readonly out: string[], readonly who: string) {
    super();
  }

  syntaxError(_r: Recognizer<T>, _symbol: T, line: number, column: number, msg: string): void {
    this.out.push(`${this.who} ${line}:${column} ${msg}`);
  }
}

// parser is CodeGalopParser on CodeGalopLexer's tokens of src, its errors
// recorded in out.
function parser(src: string, out: string[]): CodeGalopParser {
  const lexer = new CodeGalopLexer(CharStreams.fromString(src));
  lexer.removeErrorListeners();
  lexer.addErrorListener(new Errors<number>(out, "lexer"));
  const p = new CodeGalopParser(new CommonTokenStream(lexer));
  p.removeErrorListeners();
  p.addErrorListener(new Errors<Token>(out, "parser"));
  return p;
}

function valid(): void {
  const src = "x = 1; print a, b;";
  const out: string[] = [];
  trace.length = 0;
  const tree: ProgContext = parser(src, out).prog(0);
  const ran = trace.slice();
  trace.length = 0;
  // parseProg takes prog's argument, runs the code as prog does and returns
  // its context.
  const first: ProgContext = parser(src, out).parseProg(0);
  same(trace, ran, "parseProg runs the code");
  same([first.getText(), first.count], [tree.getText(), tree.count], "parseProg and prog");
  same(first.count, 3, "prog's return value");
  same(out, [], "no errors");
}

function errors(): void {
  const src = "x = ; y = 2 @ ; z = ;";
  const out: string[] = [];
  parser(src, out).prog(0);
  const prog = out.slice();
  check(prog.filter((e) => e.startsWith("parser")).length > 1, "prog reports every error");

  // parseProg reports the lexer's errors and throws the first syntax error,
  // reporting nothing to the parser's error listeners.
  out.length = 0;
  const p = parser(src, out);
  let err: CodeGalopSyntaxError | null = null;
  try {
    p.parseProg(0);
  } catch (e) {
    check(e instanceof CodeGalopSyntaxError && e instanceof Error, "CodeGalopSyntaxError");
    err = e as CodeGalopSyntaxError;
  }
  check(err !== null, "parseProg throws");
  const token: Token = err!.token;
  same([token.text, token.line, token.column], [";", 1, 4], "token");
  same("parser 1:4 " + err!.msg, prog[0], "msg");
  same(err!.message, "line 1:4 " + err!.msg, "message");
  same(out, prog.filter((e) => e.startsWith("lexer")), "parseProg's errors");

  // The parser's error listeners are back after it.
  out.length = 0;
  p.reset();
  p.prog(0);
  same(out.filter((e) => e.startsWith("parser")), prog.filter((e) => e.startsWith("parser")), "listeners restored");
}

valid();
errors();
console.log("code_antlr_api: ok");
