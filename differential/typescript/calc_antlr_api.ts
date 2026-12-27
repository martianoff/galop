// The TypeScript target's antlr-flavor API as docs/api/typescript.md
// documents it, called on Calc.g4's parser: the lexer and parser classes,
// ANTLR's rule methods and galop's parse<Rule> methods. It is compiled with
// tsc --strict against galop's CalcGalopParser.ts and the declarations of
// ANTLR's CalcParser.ts and the antlr4 package, so a renamed or removed name,
// or a changed type, fails the build; run under Node.js, it fails when a name
// stops doing what the reference says.

import { CharStreams, CommonTokenStream, ErrorListener, Lexer, Parser, Recognizer, Token } from "antlr4";
import CalcGalopLexer from "./CalcGalopLexer.js";
import CalcGalopParser, { CalcGalopSyntaxError, ProgContext, StatContext } from "./CalcGalopParser.js";

function check(ok: boolean, what: string): void {
  if (!ok) {
    throw new Error("calc_antlr_api: " + what);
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

// parser is CalcGalopParser on CalcGalopLexer's tokens of src, its errors
// recorded in out.
function parser(src: string, out: string[]): CalcGalopParser {
  const lexer = new CalcGalopLexer(CharStreams.fromString(src));
  check(lexer instanceof Lexer, "CalcGalopLexer extends Lexer");
  lexer.removeErrorListeners();
  lexer.addErrorListener(new Errors<number>(out, "lexer"));
  const p = new CalcGalopParser(new CommonTokenStream(lexer));
  check(p instanceof Parser, "CalcGalopParser extends Parser");
  p.removeErrorListeners();
  p.addErrorListener(new Errors<Token>(out, "parser"));
  return p;
}

function valid(): void {
  const src = "x = 1; print x, 2;";
  const out: string[] = [];
  const tree: ProgContext = parser(src, out).prog();
  const first: ProgContext = parser(src, out).parseProg();
  same(first.getText(), "x=1;printx,2;<EOF>", "parseProg");
  same(first.getText(), tree.getText(), "parseProg and prog");
  same(first.stat_list().length, 2, "contexts");
  const stat: StatContext = parser("y = 2;", out).parseStat();
  same(stat.getText(), "y=2;", "parseStat");
  same(out, [], "no errors");
  same(CalcGalopLexer.DEFAULT_MODE, 0, "DEFAULT_MODE");
}

function errors(): void {
  const src = "x = ; print 1 # ;";
  const out: string[] = [];
  // prog reports every error and recovers.
  const tree: ProgContext = parser(src, out).prog();
  same(tree.stat_list().length, 2, "prog recovers");
  same(out, [
    "parser 1:4 mismatched input ';' expecting {'-', '(', ID, INT}",
    "lexer 1:14 token recognition error at: '#'",
  ], "prog's errors");

  // parseProg reports the lexer's errors and throws the first syntax error.
  out.length = 0;
  let err: CalcGalopSyntaxError | null = null;
  try {
    parser(src, out).parseProg();
  } catch (e) {
    check(e instanceof CalcGalopSyntaxError && e instanceof Error, "CalcGalopSyntaxError");
    err = e as CalcGalopSyntaxError;
  }
  check(err !== null, "parseProg throws");
  const token: Token = err!.token;
  same([token.text, token.line, token.column, token.tokenIndex], [";", 1, 4, 2], "token");
  same(err!.msg, "mismatched input ';' expecting {'-', '(', ID, INT}", "msg");
  same(err!.message, "line 1:4 mismatched input ';' expecting {'-', '(', ID, INT}", "message");
  same(out, ["lexer 1:14 token recognition error at: '#'"], "parseProg's errors");
}

valid();
errors();
console.log("calc_antlr_api: ok");
