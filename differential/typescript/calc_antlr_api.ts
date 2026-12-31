// The TypeScript target's antlr-flavor API as docs/api/typescript.md
// documents it, called on Calc.g4's parser: the lexer and parser classes,
// ANTLR's rule methods and galop's parse<Rule> methods. It is compiled with
// tsc --strict against galop's CalcGalopParser.ts and the declarations of
// ANTLR's CalcParser.ts and the antlr4 package, so a renamed or removed name,
// or a changed type, fails the build; run under Node.js, it fails when a name
// stops doing what the reference says.

import { BailErrorStrategy, CharStream, CharStreams, CommonTokenStream, DefaultErrorStrategy, ErrorListener, ErrorStrategy, Lexer, LexerATNSimulator, Parser, RecognitionException, Recognizer, Token } from "antlr4";
import CalcGalopLexer from "./CalcGalopLexer.js";
import CalcLexer from "./CalcLexer.js";
import CalcParser from "./CalcParser.js";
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

// differences pins how the antlr flavor matches ANTLR's runtime (DESIGN.md,
// the TypeScript antlr flavor): the parser reads the token stream to EOF
// before it parses, then leaves it holding what ANTLR's parse reads, and an
// exception of the token source comes where ANTLR's parse would meet it;
// the lexer counts lines through a simulator put in its _interp, as ANTLR's
// does.
function differences(): void {
  // stat() stops after "x = 1;". Both streams then hold the tokens through
  // the one after the statement, y.
  const src = "x = 1; y = 2;";
  const antlrStream = new CommonTokenStream(new CalcLexer(CharStreams.fromString(src)));
  const antlrStat: StatContext = new CalcParser(antlrStream).stat();
  const galopLexer = new CalcGalopLexer(CharStreams.fromString(src));
  const galopStream = new CommonTokenStream(galopLexer);
  const galopStat: StatContext = new CalcGalopParser(galopStream).stat();
  same(galopStat.getText(), antlrStat.getText(), "stat()");
  const last = (s: CommonTokenStream): Token => s.tokens[s.tokens.length - 1];
  same([antlrStream.index, antlrStream.tokens.length, last(antlrStream).text], [4, 5, "y"], "ANTLR's stream after stat()");
  same([galopStream.index, galopStream.tokens.length, last(galopStream).text], [4, 5, "y"], "galop's stream after stat()");
  // Read on, the stream gets the rest of the tokens, and the lexer its own
  // nextToken back.
  const texts = (s: CommonTokenStream): string[] => s.tokens.map((t) => t.text);
  antlrStream.fill();
  galopStream.fill();
  same(texts(galopStream), texts(antlrStream), "galop's stream filled");
  same(Object.prototype.hasOwnProperty.call(galopLexer, "nextToken"), false, "galop's lexer's nextToken");

  // A lexer that throws at its token past limit.
  const limited = <L extends Lexer>(lexer: L, limit: number): L => {
    let n = 0;
    const next = lexer.nextToken.bind(lexer);
    lexer.nextToken = (): Token => {
      if (++n > limit) {
        throw new Error("token limit " + limit);
      }
      return next();
    };
    return lexer;
  };
  const thrown = (f: () => void): string => {
    try {
      f();
    } catch (e) {
      return (e as Error).message;
    }
    return "";
  };
  // stat() never asks for the sixth token, and reading on does.
  for (const [name, stat] of [
    ["ANTLR's", (s: CommonTokenStream) => new CalcParser(s).stat()],
    ["galop's", (s: CommonTokenStream) => new CalcGalopParser(s).stat()],
  ] as const) {
    const lexer = name === "ANTLR's" ? new CalcLexer(CharStreams.fromString(src)) : new CalcGalopLexer(CharStreams.fromString(src));
    const stream = new CommonTokenStream(limited(lexer, 5));
    stat(stream);
    same(thrown(() => stream.fill()), "token limit 5", name + " fill() after stat()");
  }
  // prog() asks for the fourth, and throws before it reports the syntax
  // error at the end of the tokens before it.
  for (const [name, prog] of [
    ["ANTLR's", (s: CommonTokenStream) => new CalcParser(s)],
    ["galop's", (s: CommonTokenStream) => new CalcGalopParser(s)],
  ] as const) {
    const lexer = name === "ANTLR's" ? new CalcLexer(CharStreams.fromString(src)) : new CalcGalopLexer(CharStreams.fromString(src));
    const parser = prog(new CommonTokenStream(limited(lexer, 3)));
    const errors: string[] = [];
    parser.removeErrorListeners();
    parser.addErrorListener(new Errors<Token>(errors, "parser"));
    same([thrown(() => parser.prog()), errors.length], ["token limit 3", 0], name + " prog()");
  }

  // Making a parser reads nothing: listeners put on the lexer after it, and a
  // stream set later, count, whatever the lexer.
  class Super extends CalcGalopLexer {
    nextToken(): Token {
      return super.nextToken();
    }
  }
  const setUpAfter = (make: (s: CommonTokenStream) => CalcParser | CalcGalopParser, lexers: (s: CharStream) => Lexer): string[] => {
    const out: string[] = [];
    let parser: CalcParser | CalcGalopParser | null = null;
    for (const src of ["x = # ; print 1 #;", "y = # 2; z"]) {
      const lexer = lexers(CharStreams.fromString(src));
      const stream = new CommonTokenStream(lexer);
      if (parser === null) {
        parser = make(stream);
        parser.removeErrorListeners();
        parser.addErrorListener(new Errors<Token>(out, "parser"));
      } else {
        (parser as unknown as { setTokenStream(s: CommonTokenStream): void }).setTokenStream(stream);
      }
      same(stream.tokens.length, 0, "tokens read before a rule's method");
      lexer.removeErrorListeners();
      lexer.addErrorListener(new Errors<number>(out, "lexer"));
      out.push(parser.prog().getText());
    }
    return out;
  };
  const want = setUpAfter((s) => new CalcParser(s), (s) => new CalcLexer(s));
  same(want.length, 7, "ANTLR's parser, set up after it was made");
  const galop = (s: CommonTokenStream): CalcGalopParser => new CalcGalopParser(s);
  same(setUpAfter(galop, (s) => new CalcGalopLexer(s)), want, "galop's lexer, set up after the parser");
  same(setUpAfter(galop, (s) => new CalcLexer(s)), want, "ANTLR's lexer, set up after galop's parser");
  same(setUpAfter(galop, (s) => new Super(s)), want, "a lexer's subclass, set up after the parser");

  // An interpreter that counts a lone CR as a line break: both lexers count
  // lines through its consume.
  class CrLines extends LexerATNSimulator {
    consume(input: CharStream): void {
      const self = this as unknown as { line: number; column: number };
      const c = input.LA(1);
      if (c === 10 || (c === 13 && input.LA(2) !== 10)) {
        self.line++;
        self.column = 0;
      } else {
        self.column++;
      }
      input.consume();
    }
  }
  type Sim = ConstructorParameters<typeof LexerATNSimulator>;
  const secondLine = (lexer: Lexer): number => {
    // The runtime's declarations leave out the simulator's other fields.
    const old = lexer._interp as unknown as { atn: Sim[1]; sharedContextCache: Sim[3] };
    lexer._interp = new CrLines(lexer, old.atn, lexer._interp.decisionToDFA, old.sharedContextCache);
    return lexer.getAllTokens()[1].line;
  };
  same(secondLine(new CalcLexer(CharStreams.fromString("x\ry"))), 2, "ANTLR's lexer with CrLines");
  same(secondLine(new CalcGalopLexer(CharStreams.fromString("x\ry"))), 2, "galop's lexer with CrLines");
}

// Recording is a DefaultErrorStrategy subclass that records which of its
// methods the parser calls, each once, in the order first called.
class Recording extends DefaultErrorStrategy {
  constructor(readonly calls: string[]) {
    super();
  }

  note(name: string): void {
    if (!this.calls.includes(name)) {
      this.calls.push(name);
    }
  }

  sync(r: Parser): void {
    this.note("sync");
    super.sync(r);
  }

  reportMatch(r: Parser): void {
    this.note("reportMatch");
    super.reportMatch(r);
  }

  reportError(r: Parser, e: RecognitionException): void {
    this.note("reportError");
    super.reportError(r, e);
  }

  recover(r: Parser, e: RecognitionException): void {
    this.note("recover");
    super.recover(r, e);
  }

  recoverInline(r: Parser): Token {
    this.note("recoverInline");
    return super.recoverInline(r);
  }
}

// RecordingBail is a BailErrorStrategy subclass that records its calls as
// Recording does.
class RecordingBail extends BailErrorStrategy {
  constructor(readonly calls: string[]) {
    super();
  }

  note(name: string): void {
    if (!this.calls.includes(name)) {
      this.calls.push(name);
    }
  }

  sync(r: Parser): void {
    this.note("sync");
    super.sync(r);
  }

  reportError(r: Parser, e: RecognitionException): void {
    this.note("reportError");
    super.reportError(r, e);
  }

  recover(r: Parser, e: RecognitionException): void {
    this.note("recover");
    super.recover(r, e);
  }

  recoverInline(r: Parser): Token {
    this.note("recoverInline");
    return super.recoverInline(r);
  }
}

// strategies pins a documented difference from ANTLR's runtime (DESIGN.md,
// the TypeScript antlr flavor): the rule methods recover as ANTLR's default
// error strategy does whatever strategy the parser has, so a strategy of the
// program's own is not called, a subclass of DefaultErrorStrategy included;
// and a BailErrorStrategy, or a subclass, gets the calls that throw (its
// recover, or its recoverInline for a failed match), not the others.
function strategies(): void {
  // run parses src with ANTLR's parser or galop's under the strategy
  // strategy(calls) makes: the errors heard, what was thrown, and the calls.
  const run = (galop: boolean, src: string, strategy: (calls: string[]) => ErrorStrategy): [string[], string, string[]] => {
    const out: string[] = [];
    const calls: string[] = [];
    const lexer = new CalcLexer(CharStreams.fromString(src));
    lexer.removeErrorListeners();
    const tokens = new CommonTokenStream(lexer);
    const p: Parser & { prog(): ProgContext } = galop ? new CalcGalopParser(tokens) : new CalcParser(tokens);
    p.removeErrorListeners();
    p.addErrorListener(new Errors<Token>(out, "parser"));
    p._errHandler = strategy(calls);
    let thrown = "";
    try {
      p.prog();
    } catch (e) {
      thrown = e instanceof RecognitionException ? "RecognitionException" : "cancelled";
    }
    return [out, thrown, calls];
  };
  const mine = (calls: string[]): ErrorStrategy => new Recording(calls);
  const bail = (calls: string[]): ErrorStrategy => new RecordingBail(calls);

  // A DefaultErrorStrategy subclass: ANTLR calls it, galop's parse does not,
  // and reports and recovers as the default strategy does.
  const src = "x = ; print 1;";
  const errs = ["parser 1:4 mismatched input ';' expecting {'-', '(', ID, INT}"];
  same(run(false, src, mine), [errs, "", ["sync", "reportMatch", "reportError", "recover"]], "ANTLR's parser with its own strategy");
  same(run(true, src, mine), [errs, "", []], "galop's parser with its own strategy");
  same(run(true, "x = 1; print 1;", mine), [[], "", []], "galop's parser with its own strategy, valid input");

  // A BailErrorStrategy subclass: a failed prediction is reported and the
  // strategy's recover cancels; a failed match cancels in its recoverInline.
  const noViable = ["parser 1:4 no viable alternative at input ';'"];
  same(run(false, src, bail), [noViable, "cancelled", ["sync", "reportError", "recover"]], "ANTLR's parser, failed prediction under bail");
  same(run(true, src, bail), [noViable, "cancelled", ["recover"]], "galop's parser, failed prediction under bail");
  same(run(false, "x = 1 print 1;", bail), [[], "cancelled", ["sync", "recoverInline", "recover"]], "ANTLR's parser, failed match under bail");
  same(run(true, "x = 1 print 1;", bail), [[], "cancelled", ["recoverInline", "recover"]], "galop's parser, failed match under bail");
}

valid();
errors();
differences();
strategies();
console.log("calc_antlr_api: ok");
