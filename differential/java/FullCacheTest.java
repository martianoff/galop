package galopdiff;

import java.util.function.IntConsumer;

import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;

/**
 * Parses thousands of distinct FullCache.g4 programs (see the grammar) with
 * galop's native and antlr-flavor Java parsers, each a block full-context
 * prediction reads to its end, and checks that the heap the process keeps
 * does not grow with them: the full-context cache keeps a state per set of
 * configurations, which the blocks share, not per token sequence read.
 */
public final class FullCacheTest {
    // WARM programs fill the caches; MORE programs after them may grow the
    // heap kept by at most LIMIT bytes. A cache with a state per token
    // sequence kept about 7 KB more with each.
    private static final int WARM = 500;
    private static final int MORE = 3000;
    private static final long LIMIT = 4L << 20;

    private FullCacheTest() {}

    public static void main(String[] args) {
        check("native", i -> galopgen.FullCacheParser.parseDocument(program(i)));
        check("antlr flavor", i -> new antlrflavor.FullCacheGalopParser(new CommonTokenStream(
                new antlrflavor.FullCacheGalopLexer(CharStreams.fromString(program(i))))).document());
        System.out.println("FullCacheTest: ok");
    }

    /**
     * program is the i-th program: a type whose fields, one per binary digit
     * of i, take arguments where the digit is 1, so no two programs have the
     * same tokens.
     */
    static String program(int i) {
        StringBuilder sb = new StringBuilder("type t {");
        for (int n = i; n > 0; n >>= 1) {
            sb.append(" f : g");
            if ((n & 1) != 0) {
                sb.append(" (a : 1)");
            }
        }
        return sb.append(" }").toString();
    }

    private static long retained() {
        Runtime rt = Runtime.getRuntime();
        System.gc();
        System.gc();
        return rt.totalMemory() - rt.freeMemory();
    }

    private static void check(String flavor, IntConsumer parse) {
        for (int i = 1; i <= WARM; i++) {
            parse.accept(i);
        }
        long before = retained();
        for (int i = WARM + 1; i <= WARM + MORE; i++) {
            parse.accept(i);
        }
        long grown = retained() - before;
        if (grown > LIMIT) {
            throw new AssertionError(flavor + ": " + MORE + " more programs grew the heap kept by " + (grown >> 10)
                    + " KB, want at most " + (LIMIT >> 10) + " KB");
        }
        System.out.println(flavor + ": " + MORE + " more programs grew the heap kept by " + (grown >> 10) + " KB");
    }
}
