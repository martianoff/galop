package galopdiff;

import galopgen.PlSqlLexer;

/**
 * PlSqlLexerMembers is PlSqlLexer.g4's superclass for galop's native Java
 * lexer, which extends it: the two predicates the grammar's rules call. A
 * native lexer's superclass has no ANTLR lexer to build on, so it reads the
 * lexer's members (_input, _tokenStartCharIndex) through the lexer class,
 * which it is compiled with.
 */
public abstract class PlSqlLexerMembers {
  /** PlSqlLexerMembers is the superclass of a native PlSqlLexer. */
  protected PlSqlLexerMembers() {}

  /**
   * IsNewlineAtPos is whether the code point pos places from the input's
   * position (LA's offset) is a newline or out of the input.
   */
  public boolean IsNewlineAtPos(int pos) {
    int c = ((PlSqlLexer) this)._input.LA(pos);
    return c == -1 || c == '\n';
  }

  /**
   * IsQQuoteDelimiter is whether a q'...' string's closing delimiter, the
   * code point before the input's position, matches its opening one, the
   * third of the token: a bracket its pair, any other code point itself.
   */
  public boolean IsQQuoteDelimiter() {
    PlSqlLexer lexer = (PlSqlLexer) this;
    int opening = lexer._input.LA(lexer._tokenStartCharIndex + 2 - lexer._input.index());
    int closing = lexer._input.LA(-2);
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
