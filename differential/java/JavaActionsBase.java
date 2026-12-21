package galopdiff;

import java.util.ArrayList;
import java.util.List;
import org.antlr.v4.runtime.CharStream;
import org.antlr.v4.runtime.CommonToken;
import org.antlr.v4.runtime.Lexer;
import org.antlr.v4.runtime.Token;

/**
 * JavaActionsBase is the superclass of the lexers of the superclass tests of
 * the antlr flavor, ANTLR's and galop's, written as a grammar's superClass is
 * for ANTLR's Java target: it extends the runtime's Lexer and overrides
 * nextToken, calling Lexer's, as many grammars' superclasses do to insert
 * tokens.
 */
public abstract class JavaActionsBase extends Lexer {
  /**
   * seen is what nextToken saw after each token: the token's type, the
   * lexer's text, line, column and token start.
   */
  public final List<String> seen = new ArrayList<>();

  /** skips counts the calls of skip, from skip commands and actions. */
  public int skips;

  // A token nextToken holds back, to return after the one it made.
  private Token held;

  protected JavaActionsBase(CharStream input) {
    super(input);
  }

  /** skip counts the call and skips the token, as Lexer's. */
  @Override
  public void skip() {
    skips++;
    super.skip();
  }

  /**
   * nextToken is Lexer's tokens, with a token ";" of the same type before
   * each "\n", the "\n" held back for the next call.
   */
  @Override
  public Token nextToken() {
    if (held != null) {
      Token t = held;
      held = null;
      return t;
    }
    Token t = super.nextToken();
    seen.add(t.getType() + " <" + getText() + "> " + getLine() + ":" + getCharPositionInLine() + " from " + _tokenStartCharIndex);
    if ("\n".equals(t.getText())) {
      held = t;
      CommonToken semi = new CommonToken(t);
      semi.setText(";");
      return semi;
    }
    return t;
  }
}
