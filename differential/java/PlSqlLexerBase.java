package galopdiff;

import org.antlr.v4.runtime.CharStream;
import org.antlr.v4.runtime.Lexer;

/**
 * PlSqlLexerBase is PlSqlLexer.g4's superclass for ANTLR's Java lexer and
 * galop's antlr flavor: the two predicates the grammar's rules call.
 */
public abstract class PlSqlLexerBase extends Lexer {
  protected PlSqlLexerBase(CharStream input) {
    super(input);
  }

  /**
   * IsNewlineAtPos is whether the code point pos places from the input's
   * position (LA's offset) is a newline or out of the input.
   */
  public boolean IsNewlineAtPos(int pos) {
    int c = _input.LA(pos);
    return c == -1 || c == '\n';
  }

  /**
   * IsQQuoteDelimiter is whether a q'...' string's closing delimiter, the
   * code point before the input's position, matches its opening one, the
   * third of the token: a bracket its pair, any other code point itself.
   */
  public boolean IsQQuoteDelimiter() {
    int opening = _input.LA(_tokenStartCharIndex + 2 - _input.index());
    int closing = _input.LA(-2);
    switch (opening) {
      case '[':
        return closing == ']';
      case '{':
        return closing == '}';
      case '<':
        return closing == '>';
      case '(':
        return closing == ')';
      default:
        return closing == opening;
    }
  }
}
