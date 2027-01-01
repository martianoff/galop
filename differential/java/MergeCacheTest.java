package galopdiff;

import org.antlr.v4.runtime.BaseErrorListener;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;
import org.antlr.v4.runtime.Parser;
import org.antlr.v4.runtime.ParserRuleContext;
import org.antlr.v4.runtime.RecognitionException;
import org.antlr.v4.runtime.Recognizer;

/**
 * Pins the input ANTLR's Java runtime parses in two ways (see
 * //differential/mergecache:MergeCache.g4): what its first parse gives, and
 * what its second and galop's parsers give, every time.
 */
public final class MergeCacheTest {
    // The rule, the input, ANTLR's first answer and its second, which is
    // galop's.
    private static final String[][] CASES = {
        {"x", "ababbb", "(x a b (x a b b))", "(x a b (x a b b) b)"},
        {"y3", "aabcb", "(y3 a a b c)", "(y3 (y0 a (y3 a b c) b))"},
        // Not the tree alone: here the second parse reports a syntax error.
        {"y3", "aabcba", "(y3 a a b c)", "error"},
        {"z0", "bbbababb", "(z0 (z1 b b) (z0 b) a b)", "(z0 (z1 b) (z0 (z1 b) (z0 b) a b) a b)"},
    };

    private MergeCacheTest() {}

    public static void main(String[] args) throws Exception {
        for (String[] c : CASES) {
            // As in a fresh process.
            parser(c[1]).getInterpreter().clearDFA();
            check("ANTLR's first parse", c, antlr(parser(c[1]), c[0]), c[2]);
            check("ANTLR's second parse", c, antlr(parser(c[1]), c[0]), c[3]);
            for (int i = 0; i < 2; i++) {
                check("galop's native flavor", c, nativeAnswer(c[0], c[1]), c[3]);
                check("galop's antlr flavor", c, antlr(new antlrflavor.MergeCacheGalopParser(new CommonTokenStream(
                        new antlrflavor.MergeCacheLexer(CharStreams.fromString(c[1])))), c[0]), c[3]);
            }
        }
        System.out.println("MergeCacheTest: ok");
    }

    private static antlrflavor.MergeCacheParser parser(String src) {
        return new antlrflavor.MergeCacheParser(new CommonTokenStream(
                new antlrflavor.MergeCacheLexer(CharStreams.fromString(src))));
    }

    private static String antlr(Parser p, String rule) throws ReflectiveOperationException {
        int[] errors = {0};
        p.removeErrorListeners();
        p.addErrorListener(new BaseErrorListener() {
            @Override
            public void syntaxError(Recognizer<?, ?> r, Object symbol, int line, int column, String msg,
                    RecognitionException e) {
                errors[0]++;
            }
        });
        ParserRuleContext tree = (ParserRuleContext) p.getClass().getMethod(rule).invoke(p);
        return errors[0] > 0 ? "error" : tree.toStringTree(p);
    }

    private static String nativeAnswer(String rule, String src) {
        try {
            switch (rule) {
                case "x":
                    return galopgen.MergeCacheParser.parseX(src).toStringTree();
                case "y3":
                    return galopgen.MergeCacheParser.parseY3(src).toStringTree();
                default:
                    return galopgen.MergeCacheParser.parseZ0(src).toStringTree();
            }
        } catch (galopgen.MergeCacheParser.ParseError e) {
            return "error";
        }
    }

    private static void check(String who, String[] c, String got, String want) {
        if (!got.equals(want)) {
            throw new AssertionError(who + " of " + c[1] + " from " + c[0] + " gives " + got + ", want " + want);
        }
    }
}
