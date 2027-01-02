package galopdiff;

import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.lang.reflect.Field;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.function.UnaryOperator;

import galopgen.OverflowParser;

/**
 * Checks that a stack overflow a program catches leaves galop's Java parser
 * right: what prediction stores for later parses must be complete before they
 * can see it.
 *
 * <p>It parses Overflow.g4's input at every stack depth at which the parse
 * overflows, each time with the parser's classes loaded anew, and then parses a
 * list of inputs with the same classes. They must get the answers they get
 * without an overflow before. It runs interpreted (-Xint), where a method's
 * frame has the same size every time.
 *
 * <p>Usage: OverflowTest starts|restarts, what the overflows must meet: the making
 * of start states, or, in a parser with very small prediction caches, caches that
 * started over during the parse.
 */
public final class OverflowTest {
    // WARM are inputs whose prediction never falls back. After them, making the
    // start states a fallback asks for is what takes INPUT the most stack.
    private static final String[] WARM = {"ab", "bca", "cba", "+ab"};
    private static final String INPUT = "baa";
    // AFTER begins with an input whose error makes a second state of those ANTLR
    // takes for one, and then one whose fallback asks for all start states.
    private static final String[] AFTER = {
        "babbc", "babb", "baa", "bbb", "b+bbbab*babb", "xxd",
    };
    // CLASSES are inputs whose parses load every class of the parser.
    private static final String[] CLASSES = {
        "babbc", "babb", "baa", "aaabbb", "bbccbbba", "+ccaaabbb", "b+bbbab*babb", "baabcbac", "bacbccba", "",
    };
    private static final int STACK = 1 << 18;

    private OverflowTest() {}

    /** Loader loads the generated classes anew. It reads each file once, as the test makes hundreds of loaders. */
    private static final class Loader extends ClassLoader {
        private static final Map<String, byte[]> FILES = new HashMap<>();

        Loader() {
            super(ClassLoader.getPlatformClassLoader());
        }

        @Override
        protected Class<?> findClass(String name) {
            byte[] code;
            synchronized (FILES) {
                code = FILES.computeIfAbsent(name, Loader::read);
            }
            return defineClass(name, code, 0, code.length);
        }

        private static byte[] read(String name) {
            try (InputStream in = OverflowTest.class.getResourceAsStream("/" + name.replace('.', '/') + ".class")) {
                return in.readAllBytes();
            } catch (IOException e) {
                throw new UncheckedIOException(e);
            }
        }
    }

    /**
     * Answers gives the parser's answer for an input: the tree of rule e0, or the error. Its Loader loads it with the
     * parser, which it calls without reflection, whose own first calls need more stack than the parse.
     */
    public static final class Answers implements UnaryOperator<String> {
        /**
         * Answers parses WARM, and CLASSES from a rule of its own, which loads the parser's classes: an overflow while
         * one is initialized would make it unusable.
         */
        public Answers() {
            List<String> answers = new ArrayList<>();
            for (String text : WARM) {
                answers.add(apply(text));
            }
            for (String text : CLASSES) {
                try {
                    answers.add(OverflowParser.parseW0(text).toString());
                } catch (OverflowParser.ParseError e) {
                    answers.add(e.toString());
                }
            }
            if (answers.contains("")) {
                throw new IllegalStateException("an empty answer: " + answers);
            }
        }

        @Override
        public String apply(String text) {
            try {
                return OverflowParser.parseE0(text).toString();
            } catch (RuntimeException e) {
                return e.toString();
            }
        }
    }

    /** fresh is galop's parser with its classes loaded anew and only WARM parsed. */
    private static UnaryOperator<String> fresh() {
        try {
            @SuppressWarnings("unchecked")
            UnaryOperator<String> parser = (UnaryOperator<String>) new Loader()
                    .loadClass(Answers.class.getName()).getConstructor().newInstance();
            return parser;
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    /** restarts is how often the parser's prediction caches have started over. */
    private static int restarts(UnaryOperator<String> parser) {
        try {
            Field f = parser.getClass().getClassLoader().loadClass(OverflowParser.class.getName())
                    .getDeclaredField("_resets");
            f.setAccessible(true);
            return f.getInt(null);
        } catch (ReflectiveOperationException e) {
            throw new IllegalStateException(e);
        }
    }

    private static List<String> answers(UnaryOperator<String> parser) {
        List<String> out = new ArrayList<>();
        for (String text : AFTER) {
            out.add(parser.apply(text));
        }
        return out;
    }

    /** at is the parser's answer for INPUT, asked for from depth calls down the stack. */
    private static String at(int depth, UnaryOperator<String> parser) {
        return depth == 0 ? parser.apply(INPUT) : at(depth - 1, parser);
    }

    /**
     * overflows is the parser's methods on the stack where the parse overflows a small one at depth, innermost
     * first, or null if it does not.
     */
    private static String overflows(int depth, UnaryOperator<String> parser) throws InterruptedException {
        String[] where = new String[1];
        Thread t = new Thread(null, () -> {
            try {
                if (at(depth, parser).isEmpty()) {
                    throw new IllegalStateException("an empty answer");
                }
            } catch (StackOverflowError e) {
                StringBuilder frames = new StringBuilder();
                for (StackTraceElement f : e.getStackTrace()) {
                    if (f.getMethodName().startsWith("_")) {
                        frames.append(' ').append(f.getMethodName());
                    }
                }
                where[0] = frames.toString();
            }
        }, "overflow", STACK);
        t.start();
        t.join();
        return where[0];
    }

    public static void main(String[] args) throws InterruptedException {
        List<String> want = answers(fresh());
        int low = 0;
        int high = STACK;
        while (high - low > 1) {
            int mid = (low + high) / 2;
            if (overflows(mid, fresh()) != null) {
                high = mid;
            } else {
                low = mid;
            }
        }
        // From where the parse just overflows to where the stack is used up
        // before the parser runs.
        List<String> problems = new ArrayList<>();
        int inside = 0;
        int starting = 0;
        int restarted = 0;
        int outside = 0;
        for (int depth = high; outside < 20; depth++) {
            UnaryOperator<String> parser = fresh();
            int restarts = restarts(parser);
            String where = overflows(depth, parser);
            if (where == null) {
                continue;
            }
            if (where.isEmpty()) {
                outside++;
                continue;
            }
            outside = 0;
            inside++;
            if (where.contains("_scanStarts")) {
                starting++;
            }
            if (restarts(parser) > restarts) {
                restarted++;
            }
            List<String> got = answers(parser);
            if (!got.equals(want)) {
                problems.add("depth " + depth + ", overflow in" + where.substring(0, Math.min(200, where.length()))
                        + ":\n  " + got + "\n  want " + want);
            }
        }
        int met = args[0].equals("starts") ? starting : restarted;
        if (!problems.isEmpty() || inside < 20 || met == 0) {
            System.err.println("OverflowTest: " + problems.size() + " problems, " + inside + " overflows in the parser, "
                    + starting + " of them making the start states, " + restarted + " after the caches started over");
            problems.stream().limit(5).forEach(System.err::println);
            System.exit(1);
        }
        System.out.println("OverflowTest: " + inside + " overflows in the parser, " + starting
                + " of them making the start states, " + restarted + " after the caches started over, ok");
    }
}
