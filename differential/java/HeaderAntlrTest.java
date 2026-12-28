package galopdiff;

import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;

/**
 * Parses with galop's antlr-flavor classes of Header.g4, whose @header
 * declares their package: it compiles only where the @header puts the lexer
 * and the parser in galopheader, with ANTLR's parser, whose contexts the
 * flavor's parser returns.
 */
public final class HeaderAntlrTest {
    private HeaderAntlrTest() {}

    public static void main(String[] args) {
        galopheader.HeaderGalopParser parser = new galopheader.HeaderGalopParser(
            new CommonTokenStream(new galopheader.HeaderGalopLexer(CharStreams.fromString("a bc d"))));
        galopheader.HeaderParser.SContext s = parser.parseS();
        if (s.ID().size() != 3) {
            throw new AssertionError("got " + s.ID().size() + " IDs, want 3");
        }
        System.out.println("HeaderAntlrTest: ok");
    }
}
