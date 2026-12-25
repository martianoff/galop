package galopdiff;

/**
 * JavaActionsMembers is the superclass of the native JavaActions lexer of
 * the superclass test. A native lexer's superclass has no ANTLR lexer to
 * build on: it adds members the grammar's code may use, here a count of the
 * lexers made.
 */
public class JavaActionsMembers {
  /** made counts the lexers made. */
  public static int made;

  /** JavaActionsMembers counts the lexer made. */
  public JavaActionsMembers() {
    made++;
  }
}
