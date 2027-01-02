package galopdiff;

import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;

/**
 * Checks galop's Java parser of Nested.g4, whose predicate parses with the same
 * class while a full-context prediction evaluates it. The trees of both parses
 * must be ANTLR's.
 *
 * <p>Each program is longer than the one before, so that both parses build
 * states that the prediction caches do not have yet.
 */
public final class NestedTest {
    private static final int PROGRAMS = 40;

    private static int nested;

    private NestedTest() {}

    /** program is n ifs in one another, the innermost m of them with an else. */
    private static String program(int n, int m) {
        return "if ".repeat(n) + "x" + " else x".repeat(m);
    }

    private static antlrgen.NestedParser antlr(String text) {
        return new antlrgen.NestedParser(new CommonTokenStream(new antlrgen.NestedLexer(CharStreams.fromString(text))));
    }

    private static galopgen.NestedParser galop(String text) {
        return new galopgen.NestedParser(galopgen.NestedLexer.lex(text));
    }

    private static void same(String what, String text, String got, String want) {
        if (!got.equals(want)) {
            throw new AssertionError(what + " " + text + ": " + got + ", ANTLR's tree is " + want);
        }
    }

    /** inner parses text, a little more each time, and says whether the predicate holds. */
    private static boolean inner(int n) {
        // Twice: the second full-context prediction of a kind is cached.
        for (int i = 0; i < 2; i++) {
            String text = program(n + nested % 7, nested % 5);
            antlrgen.NestedParser antlr = antlr(text);
            same("the nested parse of", text, galop(text).parsePlain().toString(), antlr.plain().toStringTree(antlr));
        }
        nested++;
        return n % 3 != 0;
    }

    public static void main(String[] args) {
        for (int n = 1; n <= PROGRAMS; n++) {
            for (int m = 0; m <= Math.min(n, 3); m++) {
                int size = n;
                String text = program(n, m);
                antlrgen.NestedParser antlr = antlr(text);
                antlr.inner = () -> size % 3 != 0;
                antlr.removeErrorListeners();
                galopgen.NestedParser galop = galop(text);
                galop.inner = () -> inner(size);
                same("the parse of", text, galop.parseProgWithRecovery().root.toString(), antlr.prog().toStringTree(antlr));
            }
        }
        if (nested < PROGRAMS) {
            throw new AssertionError("only " + nested + " nested parses");
        }
        System.out.println("NestedTest: " + PROGRAMS + " sizes, " + nested + " evaluations with nested parses, ok");
    }
}
