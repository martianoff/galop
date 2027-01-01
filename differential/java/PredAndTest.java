package galopdiff;

import java.lang.reflect.InvocationTargetException;
import java.net.URL;
import java.net.URLClassLoader;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;

/**
 * Checks the order in which galop's Java parser of PredAnd.g4 evaluates
 * conjunctions of predicates.
 *
 * <p>Usage: PredAndTest &lt;programs&gt; (a runfiles location). ANTLR's Java
 * runtime orders an OR of conjunctions by an object's identity hash code, so
 * its trace is compared only by which predicates it has. galop's order must not
 * depend on what the process parsed before: each program's trace must be the
 * one it gives with classes loaded anew, whatever came before it, also a parse
 * that a predicate ended with an exception.
 */
public final class PredAndTest {
    private PredAndTest() {}

    /** Galop is galop's parser in a class loader of its own, with nothing cached. */
    private static final class Galop {
        private final Class<?> parser;
        private final Class<?> lexer;

        Galop() throws ReflectiveOperationException {
            URL[] jar = {galopgen.PredAndParser.class.getProtectionDomain().getCodeSource().getLocation()};
            ClassLoader loader = new URLClassLoader(jar, ClassLoader.getPlatformClassLoader());
            parser = loader.loadClass("galopgen.PredAndParser");
            lexer = loader.loadClass("galopgen.PredAndLexer");
        }

        List<?> trace(String text) throws ReflectiveOperationException {
            return trace(text, -1);
        }

        /** trace, with a predicate that throws after failAt others, which ends the parse. */
        List<?> trace(String text, int failAt) throws ReflectiveOperationException {
            Object tokens = lexer.getMethod("lex", String.class).invoke(null, text);
            Object p = parser.getConstructor(tokens.getClass()).newInstance(tokens);
            parser.getField("failAt").setInt(p, failAt);
            parser.getMethod("parseProgWithRecovery").invoke(p);
            return new ArrayList<>((List<?>) parser.getField("trace").get(p));
        }
    }

    private static List<String> antlr(String text) {
        antlrgen.PredAndParser p = new antlrgen.PredAndParser(
                new CommonTokenStream(new antlrgen.PredAndLexer(CharStreams.fromString(text))));
        p.removeErrorListeners();
        p.getInterpreter().clearDFA();
        p.prog();
        return p.trace;
    }

    private static List<String> sorted(List<?> trace) {
        List<String> out = new ArrayList<>();
        trace.forEach(x -> out.add(x.toString()));
        Collections.sort(out);
        return out;
    }

    private static void permutations(List<String> left, List<String> order, List<List<String>> out) {
        if (left.isEmpty()) {
            out.add(List.copyOf(order));
        }
        for (String x : left) {
            List<String> rest = new ArrayList<>(left);
            rest.remove(x);
            order.add(x);
            permutations(rest, order, out);
            order.remove(order.size() - 1);
        }
    }

    public static void main(String[] args) throws ReflectiveOperationException {
        List<String> programs = new ArrayList<>();
        for (String line : Inputs.text(args[0]).split("\n")) {
            if (!line.isEmpty() && !line.startsWith("//")) {
                programs.add(line);
            }
        }
        List<String> problems = new ArrayList<>();
        Map<String, List<?>> alone = new LinkedHashMap<>();
        for (String text : programs) {
            List<?> trace = new Galop().trace(text);
            alone.put(text, trace);
            if (!sorted(trace).equals(sorted(antlr(text)))) {
                problems.add(text + ": " + trace + ", ANTLR evaluates " + antlr(text));
            }
        }
        List<List<String>> orders = new ArrayList<>();
        permutations(programs.subList(0, 4), new ArrayList<>(), orders);
        for (List<String> order : orders) {
            Galop galop = new Galop();
            List<String> all = new ArrayList<>(order);
            all.addAll(programs);
            for (String text : all) {
                List<?> trace = galop.trace(text);
                if (!trace.equals(alone.get(text))) {
                    problems.add(text + ", after " + order + ": " + trace + ", alone " + alone.get(text));
                }
            }
        }
        for (String first : programs) {
            long predicates = alone.get(first).stream().filter(x -> !x.equals("end")).count();
            for (int k = 0; k < predicates; k++) {
                Galop galop = new Galop();
                try {
                    problems.add(first + ": predicate " + k + " did not throw: " + galop.trace(first, k));
                } catch (InvocationTargetException e) {
                    if (!(e.getCause() instanceof IllegalStateException)) {
                        throw e;
                    }
                }
                for (String text : programs) {
                    List<?> trace = galop.trace(text);
                    if (!trace.equals(alone.get(text))) {
                        problems.add(text + ", after predicate " + k + " of " + first + " threw: " + trace + ", alone "
                                + alone.get(text));
                    }
                }
            }
        }
        if (alone.values().stream().distinct().count() < 4 || !problems.isEmpty()) {
            System.err.println("PredAndTest: " + problems.size() + " problems");
            problems.stream().limit(10).forEach(System.err::println);
            System.exit(1);
        }
        System.out.println("PredAndTest: " + programs.size() + " programs, " + orders.size() + " orders, ok");
    }
}
