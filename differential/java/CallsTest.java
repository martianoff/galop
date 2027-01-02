package galopdiff;

import antlrflavor.CallsGalopParser;
import antlrflavor.CallsLexer;
import antlrflavor.CallsParser;
import java.lang.reflect.Field;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.TreeSet;

import org.antlr.v4.runtime.ANTLRErrorStrategy;
import org.antlr.v4.runtime.BailErrorStrategy;
import org.antlr.v4.runtime.BaseErrorListener;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;
import org.antlr.v4.runtime.DefaultErrorStrategy;
import org.antlr.v4.runtime.Parser;
import org.antlr.v4.runtime.ParserRuleContext;
import org.antlr.v4.runtime.RecognitionException;
import org.antlr.v4.runtime.Recognizer;
import org.antlr.v4.runtime.misc.ParseCancellationException;

/**
 * Checks a program's second and later calls of rule methods on one parser.
 *
 * <p>ANTLR's error strategy goes on in the state the call before left it in,
 * until a token matches, the parser is reset or it gets another strategy.
 * galop's antlr flavor must report the same errors and build the same trees as
 * ANTLR's parser, for all inputs of up to 6 tokens (5 where something happens
 * between the calls) of //differential/calls:Calls.g4, but for the inputs of
 * {@link #KNOWN}.
 */
public final class CallsTest {
    /**
     * KNOWN are the inputs that differ, by scenario. ANTLR's Java strategy
     * remembers a context that a call without errors noted, and takes what it
     * expects from it in a later call; galop's parse without errors does not
     * track it (see docs/DESIGN.md). In the first scenario only the exception's
     * state differs, in the second the message.
     */
    private static final Map<String, Set<String>> KNOWN = Map.of(
            "nothing", Set.of("aacca(", "aacca)", "aac)a(", "aac)a)"),
            "list", Set.of("bcca(", "bcca)", "bc)a(", "bc)a)", "()ca(", "()ca)", "())a(", "())a)"));

    private CallsTest() {}

    private static CommonTokenStream tokens(String text) {
        return new CommonTokenStream(new CallsLexer(CharStreams.fromString(text)));
    }

    /** rule calls stat, or list, of ANTLR's parser or galop's. */
    private static ParserRuleContext rule(Parser p, boolean list) {
        if (p instanceof CallsGalopParser) {
            CallsGalopParser galop = (CallsGalopParser) p;
            return list ? galop.list() : galop.stat();
        }
        CallsParser antlr = (CallsParser) p;
        return list ? antlr.list() : antlr.stat();
    }

    /**
     * run is what three rule calls give, with scenario after each. For "list"
     * the second is list, else all are stat.
     */
    private static List<String> run(Parser p, String scenario, String text) {
        List<String> heard = new ArrayList<>();
        p.removeErrorListeners();
        p.addErrorListener(new BaseErrorListener() {
            @Override
            public void syntaxError(Recognizer<?, ?> r, Object token, int line, int column, String msg, RecognitionException e) {
                heard.add(line + ":" + column + " " + msg + (e == null ? "" : " @" + e.getOffendingState()));
            }
        });
        if (scenario.equals("bail")) {
            p.setErrorHandler(new BailErrorStrategy());
        }
        ANTLRErrorStrategy[] strategies = {p.getErrorHandler(), new DefaultErrorStrategy()};
        for (int i = 0; i < 3; i++) {
            try {
                heard.add(rule(p, scenario.equals("list") && i == 1).toStringTree(p));
            } catch (ParseCancellationException e) {
                heard.add("cancelled");
            }
            switch (scenario) {
                case "reset":
                    p.reset();
                    break;
                case "new stream":
                    p.setTokenStream(tokens(text));
                    break;
                case "new strategy":
                    p.setErrorHandler(new DefaultErrorStrategy());
                    break;
                case "two strategies in turn":
                    p.setErrorHandler(strategies[(i + 1) % 2]);
                    break;
                default:
                    break;
            }
        }
        heard.add(p.getNumberOfSyntaxErrors() + " errors");
        return heard;
    }

    private static List<String> inputs(int tokens) {
        List<String> out = new ArrayList<>(List.of(""));
        for (int n = 0, from = 0; n < tokens; n++) {
            int to = out.size();
            for (int i = from; i < to; i++) {
                for (String t : Arrays.asList("a", "b", "c", "(", ")")) {
                    out.add(out.get(i) + t);
                }
            }
            from = to;
        }
        return out;
    }

    /**
     * newStrategies sets a new error strategy for each of 10,000 calls on one
     * parser. The errors and trees must be ANTLR's, and once the garbage
     * collector ran the parser must keep nothing for the strategies, or the
     * trees they refer to, that the program no longer has.
     */
    private static boolean newStrategies() throws ReflectiveOperationException, InterruptedException {
        Parser antlr = new CallsParser(tokens("aaccbb"));
        Parser galop = new CallsGalopParser(tokens("aaccbb"));
        for (int i = 0; i < 10000; i++) {
            List<String> want = call(antlr, i);
            List<String> got = call(galop, i);
            if (!got.equals(want)) {
                System.err.println("new strategies, call " + i + ":\n got " + got + "\nwant " + want);
                return false;
            }
        }
        Field field = CallsGalopParser.class.getDeclaredField("_keptOthers");
        field.setAccessible(true);
        Map<?, ?> kept = (Map<?, ?>) field.get(galop);
        if (kept == null) {
            System.err.println("new strategies: no state was kept; does the input still fail?");
            return false;
        }
        for (int i = 0; i < 100 && !kept.isEmpty(); i++) {
            System.gc();
            Thread.sleep(20);
        }
        if (!kept.isEmpty()) {
            System.err.println("new strategies: the parser still keeps the state of " + kept.size());
        }
        return kept.isEmpty();
    }

    /** call is what one call of stat gives, with a new strategy. */
    private static List<String> call(Parser p, int i) {
        List<String> heard = new ArrayList<>();
        p.removeErrorListeners();
        p.addErrorListener(new BaseErrorListener() {
            @Override
            public void syntaxError(Recognizer<?, ?> r, Object token, int line, int column, String msg, RecognitionException e) {
                heard.add(line + ":" + column + " " + msg + (e == null ? "" : " @" + e.getOffendingState()));
            }
        });
        p.setErrorHandler(i % 2 == 0 ? new DefaultErrorStrategy() : new BailErrorStrategy());
        try {
            heard.add(rule(p, false).toStringTree(p));
        } catch (ParseCancellationException e) {
            heard.add("cancelled");
        }
        return heard;
    }

    public static void main(String[] args) throws ReflectiveOperationException, InterruptedException {
        Map<String, Set<String>> differ = new LinkedHashMap<>();
        boolean ok = newStrategies();
        for (String scenario : Arrays.asList(
                "nothing", "list", "reset", "new stream", "new strategy", "two strategies in turn", "bail")) {
            Set<String> known = KNOWN.getOrDefault(scenario, Set.of());
            Set<String> found = new TreeSet<>();
            for (String text : inputs(scenario.equals("nothing") ? 6 : 5)) {
                List<String> want = run(new CallsParser(tokens(text)), scenario, text);
                List<String> got = run(new CallsGalopParser(tokens(text)), scenario, text);
                if (!got.equals(want)) {
                    found.add(text);
                    if (!known.contains(text) && found.size() <= 5) {
                        System.err.println(scenario + ", \"" + text + "\":\n got " + got + "\nwant " + want);
                    }
                }
            }
            differ.put(scenario, found);
            if (!found.equals(known)) {
                ok = false;
                System.err.println("CallsTest: " + scenario + ": " + found.size() + " inputs differ, " + known.size() + " known");
            }
        }
        if (!ok) {
            System.exit(1);
        }
        System.out.println("CallsTest: ok");
    }
}
