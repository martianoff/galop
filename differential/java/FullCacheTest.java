package galopdiff;

import java.lang.reflect.Field;
import java.util.IdentityHashMap;
import java.util.Map;
import java.util.function.IntConsumer;

import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;

/**
 * Parses thousands of distinct FullCache.g4 programs (see the grammar) with
 * galop's native and antlr-flavor Java parsers, each a block full-context
 * prediction reads to its end, and checks that the heap the process keeps
 * does not grow with them: the full-context cache keeps a state per set of
 * configurations, which the blocks share, not per token sequence read. Then it
 * parses the programs of the grammar's shape, a large working set, again and
 * again, and checks that the cache settles: it neither starts over nor
 * computes a state once it has seen them.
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
        settles("native", galopgen.FullCacheParser.class,
                i -> galopgen.FullCacheParser.parseDocument(shape(i)));
        settles("antlr flavor", antlrflavor.FullCacheGalopParser.class,
                i -> new antlrflavor.FullCacheGalopParser(new CommonTokenStream(
                        new antlrflavor.FullCacheGalopLexer(CharStreams.fromString(shape(i))))).document());
        System.out.println("FullCacheTest: ok");
    }

    // GROUPS call stacks times BOXES depths of boxes are the shapes' working
    // set: over 2^19 configurations, the bound galop 1.0.1's cache had.
    private static final int GROUPS = 100;
    private static final int BOXES = 60;

    /** shape is a shape with BOXES boxes, one in the other, in i groups. */
    static String shape(int i) {
        return "[ ".repeat(i) + "shape s" + " < A 1".repeat(BOXES) + " >".repeat(BOXES) + " ]".repeat(i) + " shape e";
    }

    /** cached is the value of field name of the parser's prediction caches. */
    private static Object cached(Class<?> parser, String name) {
        try {
            Field caches = parser.getDeclaredField("_caches");
            caches.setAccessible(true);
            Object all = caches.get(null);
            Field f = all.getClass().getDeclaredField(name);
            f.setAccessible(true);
            return f.get(all);
        } catch (ReflectiveOperationException e) {
            throw new AssertionError(e);
        }
    }

    /**
     * settles parses the shapes three times: a call stack's automaton is
     * built the second time it is predicted. A fourth pass must find every
     * state it needs, so the cache then holds the very states it held before.
     */
    private static void settles(String flavor, Class<?> parser, IntConsumer parse) {
        Map<Object, Object> before = null;
        for (int pass = 1; pass <= 4; pass++) {
            if (pass == 4) {
                before = new IdentityHashMap<>();
                for (Object st : ((Map<?, ?>) cached(parser, "fullStates")).values()) {
                    before.put(st, st);
                }
            }
            for (int i = 1; i <= GROUPS; i++) {
                parse.accept(i);
            }
        }
        int configs = (Integer) cached(parser, "fullConfigs");
        int added = 0;
        Map<?, ?> after = (Map<?, ?>) cached(parser, "fullStates");
        for (Object st : after.values()) {
            if (!before.containsKey(st)) {
                added++;
            }
        }
        System.out.println(flavor + ": the shapes keep " + after.size() + " full-context states with " + configs
                + " configurations");
        if (added != 0 || after.size() != before.size()) {
            throw new AssertionError(flavor + ": a fourth pass over the shapes computed " + added
                    + " full-context states again and left " + after.size() + " of " + before.size());
        }
        if (configs <= 1 << 19) {
            throw new AssertionError(flavor + ": the shapes keep " + configs + " configurations, want over 2^19");
        }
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
