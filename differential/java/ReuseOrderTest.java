package galopdiff;

import java.lang.reflect.Field;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.Collections;
import java.util.List;
import java.util.Random;
import java.util.concurrent.ConcurrentLinkedQueue;
import java.util.concurrent.CountDownLatch;

import org.antlr.v4.runtime.BaseErrorListener;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;
import org.antlr.v4.runtime.ParserRuleContext;
import org.antlr.v4.runtime.RecognitionException;
import org.antlr.v4.runtime.Recognizer;

/**
 * Checks that what galop's Java parsers make of an input does not depend on
 * what the process parsed before, or parses at the same time.
 *
 * <p>Usage: ReuseOrderTest &lt;answers&gt; &lt;package&gt;..., where the file
 * (its runfiles location) lists rules, inputs and ANTLR's answers in a fresh process
 * (//differential/reuse:fallback_answers.txt), and each package holds galop's
 * native parser: the one galop generates in the first, and in the others with
 * other bounds on a fallback's check and on what a parse remembers for a walk,
 * as they decide only how an answer is found. All flavors parse the inputs in
 * one process, in the file's order, where pairs that once went wrong come
 * first, and then in random orders, one after the other and in several threads.
 * Each answer must be ANTLR's every time.
 */
public final class ReuseOrderTest {
    private static final int ORDERS = 6;
    private static final int THREADS = 16;

    private static final List<String[]> rows = new ArrayList<>();
    private static final ConcurrentLinkedQueue<String> failures = new ConcurrentLinkedQueue<>();

    /** Parse is a parser's answer: the tree, or "error". */
    private interface Parse {
        String apply(String rule, String text) throws ReflectiveOperationException;
    }

    private ReuseOrderTest() {}

    public static void main(String[] args) throws InterruptedException, ReflectiveOperationException {
        for (String line : Inputs.text(args[0]).split("\n")) {
            if (!line.isEmpty() && !line.startsWith("#")) {
                rows.add(line.split("\t", -1));
            }
        }
        int wrapped = 0;
        for (int i = 1; i < args.length; i++) {
            String pkg = args[i];
            // The threads come first, while nothing is cached.
            threads(pkg + " native", native_(pkg));
            check(pkg + " native", native_(pkg), i == 1 ? ORDERS : 2);
            check(pkg + " recovering", recovering(pkg), i == 1 ? ORDERS : 1);
            // In a process that runs for long, the number of the states ever made
            // passes the largest int, and later 0.
            for (int from : new int[] {Integer.MAX_VALUE - 100, -100}) {
                wrapped += number(pkg, from, () -> {
                    order(pkg + " native, states from " + from, native_(pkg), 1);
                    order(pkg + " recovering, states from " + from, recovering(pkg), 2);
                }) ? 1 : 0;
            }
        }
        // The parsers whose caches start over go on making states.
        if (wrapped < 6) {
            failures.add("the states' numbers wrapped only " + wrapped + " times");
        }
        threads("antlr flavor", ReuseOrderTest::flavor);
        check("antlr flavor", ReuseOrderTest::flavor, ORDERS);
        if (!failures.isEmpty()) {
            failures.forEach(System.err::println);
            System.exit(1);
        }
        System.out.println("ReuseOrderTest: " + rows.size() + " answers in " + ORDERS + " orders, ok");
    }

    /** number runs run with pkg's states numbered on after from, and says whether that changed their sign. */
    private static boolean number(String pkg, int from, Runnable run) throws ReflectiveOperationException {
        Field count = Class.forName(pkg + ".FallbackParser").getDeclaredField("_stateCount");
        count.setAccessible(true);
        count.setInt(null, from);
        run.run();
        return count.getInt(null) < 0 != from < 0;
    }

    /** check parses the rows in orders 0 to orders - 1. */
    private static void check(String what, Parse parse, int orders) {
        for (int seed = 0; seed < orders; seed++) {
            order(what + ", order " + seed, parse, seed);
        }
    }

    /** threads parses the rows in several threads at once, each in an order of its own. */
    private static void threads(String what, Parse parse) throws InterruptedException {
        List<Thread> all = new ArrayList<>();
        CountDownLatch ready = new CountDownLatch(THREADS);
        for (int i = 0; i < THREADS; i++) {
            int seed = 100 + i;
            Thread t = new Thread(() -> {
                ready.countDown();
                try {
                    ready.await();
                } catch (InterruptedException e) {
                    throw new IllegalStateException(e);
                }
                order(what + ", in threads, order " + seed, parse, seed);
            });
            all.add(t);
            t.start();
        }
        for (Thread t : all) {
            t.join();
        }
    }

    /** order parses the rows in the random order of seed, or as they are for 0. */
    private static void order(String what, Parse parse, int seed) {
        List<String[]> shuffled = new ArrayList<>(rows);
        if (seed > 0) {
            Collections.shuffle(shuffled, new Random(seed));
        }
        List<String> wrong = new ArrayList<>();
        for (String[] row : shuffled) {
            String got;
            try {
                got = parse.apply(row[0], row[1]);
            } catch (InvocationTargetException e) {
                got = String.valueOf(e.getCause());
            } catch (ReflectiveOperationException | RuntimeException e) {
                got = e.toString();
            }
            if (!got.equals(row[2])) {
                wrong.add("\n  " + row[0] + " " + row[1] + ": " + got + ", want " + row[2]);
            }
        }
        if (!wrong.isEmpty()) {
            failures.add(what + ": " + wrong.size() + " of " + rows.size() + " answers differ:"
                    + String.join("", wrong.subList(0, Math.min(5, wrong.size()))));
        }
    }

    private static Method entry(String pkg, String rule, String suffix) throws ReflectiveOperationException {
        return Class.forName(pkg + ".FallbackParser").getMethod(
                "parse" + Character.toUpperCase(rule.charAt(0)) + rule.substring(1) + suffix, String.class);
    }

    private static Parse native_(String pkg) {
        return (rule, text) -> {
            try {
                return entry(pkg, rule, "").invoke(null, text).toString();
            } catch (InvocationTargetException e) {
                Throwable cause = e.getCause();
                // An error of galop's own is no answer.
                if (cause.getClass().getSimpleName().equals("ParseError") && !cause.getMessage().contains("galop:")) {
                    return "error";
                }
                throw e;
            }
        };
    }

    private static Parse recovering(String pkg) {
        return (rule, text) -> {
            Object recovered = entry(pkg, rule, "WithRecovery").invoke(null, text);
            Class<?> c = recovered.getClass();
            List<?> errors = (List<?>) c.getField("errors").get(recovered);
            return errors.isEmpty() ? c.getField("root").get(recovered).toString() : "error";
        };
    }

    private static String flavor(String rule, String text) throws ReflectiveOperationException {
        antlrflavor.FallbackGalopParser p = new antlrflavor.FallbackGalopParser(
                new CommonTokenStream(new antlrflavor.FallbackLexer(CharStreams.fromString(text))));
        int[] errors = new int[1];
        p.removeErrorListeners();
        p.addErrorListener(new BaseErrorListener() {
            @Override
            public void syntaxError(Recognizer<?, ?> recognizer, Object symbol, int line, int column, String msg,
                    RecognitionException e) {
                errors[0]++;
            }
        });
        ParserRuleContext tree = (ParserRuleContext) p.getClass().getMethod(rule).invoke(p);
        return errors[0] > 0 ? "error" : tree.toStringTree(p);
    }
}
