package graphql.parser.antlr;

/**
 * NumericLiteralTooLongException stands in for graphql-java's class of that
 * name, which Graphql.g4's lexer code throws when a numeric literal is longer
 * than the lexer allows: line and column are where the literal starts, and
 * maxCharacters is the limit.
 */
public class NumericLiteralTooLongException extends RuntimeException {
  private static final long serialVersionUID = 1L;

  public final int line;
  public final int column;
  public final int maxCharacters;

  public NumericLiteralTooLongException(int line, int column, int maxCharacters) {
    super("numeric literal longer than " + maxCharacters + " characters at " + line + ":" + column);
    this.line = line;
    this.column = column;
    this.maxCharacters = maxCharacters;
  }
}
