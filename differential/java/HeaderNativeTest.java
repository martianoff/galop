package galopdiff;

/**
 * Parses with galop's native classes of Header.g4, whose @header declares
 * their package: it compiles only where the @header puts both the lexer and
 * the parser in galopheader.
 */
public final class HeaderNativeTest {
    private HeaderNativeTest() {}

    public static void main(String[] args) {
        int ids = galopheader.HeaderParser.parseS("a bc d").ID().size();
        if (ids != 3) {
            throw new AssertionError("got " + ids + " IDs, want 3");
        }
        System.out.println("HeaderNativeTest: ok");
    }
}
