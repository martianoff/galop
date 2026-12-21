import { CharStream, Lexer, Token } from "antlr4";

/**
 * TsActionsBase is the superclass of the lexers of the superclass tests of
 * the antlr flavor, ANTLR's and galop's, written as a grammar's superClass is
 * for ANTLR's TypeScript target: it extends the runtime's Lexer and overrides
 * nextToken, calling Lexer's, as many grammars' superclasses do to insert
 * tokens.
 */
export default class TsActionsBase extends Lexer {
  // What nextToken saw after each token: the token's type, the lexer's text,
  // line, column and token start.
  seen: string[] = [];
  // The calls of skip, from the grammar's skip commands and actions.
  skips = 0;
  // A token nextToken holds back, to return after the one it made.
  private held: Token | null = null;

  constructor(input: CharStream) {
    super(input);
  }

  /** skip counts the call and skips the token, as Lexer's. */
  skip(): void {
    this.skips++;
    super.skip();
  }

  /**
   * nextToken is Lexer's tokens, with a token ";" of the same type before
   * each "\n", the "\n" held back for the next call.
   */
  nextToken(): Token {
    if (this.held !== null) {
      const t = this.held;
      this.held = null;
      return t;
    }
    const t = super.nextToken();
    this.seen.push(t.type + " " + JSON.stringify(this.text) + " " + this.line + ":" + this.column + " from " + this._tokenStartCharIndex);
    if (t.text === "\n") {
      this.held = t;
      const semi = t.clone();
      semi.text = ";";
      return semi;
    }
    return t;
  }
}
