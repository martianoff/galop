package galopdiff;

import java.lang.reflect.Field;
import java.lang.reflect.Method;
import java.util.Collection;
import java.util.function.Consumer;

import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;
import org.antlr.v4.runtime.atn.PredictionMode;

/**
 * Checks the work a parse of nested Prefix.g4 input takes, in both flavors.
 * Its entry rule, stat, does not end with EOF. A parse in LL mode runs a
 * full-context prediction at every level of a nested expression but the
 * innermost, each over all the levels inside it; a parse that reads the whole
 * input keeps its SLL pass and runs none (see "Entry rules that do not end
 * with EOF" in docs/DESIGN.md). Full-context prediction notes each decision
 * and call stack it meets in _FULL_SEEN, so the test counts work, not time.
 *
 * <p>It also pins what galop does with again, an entry rule that can call
 * itself: it parses it in LL mode alone. On AGAIN, ANTLR's LL parse gives one
 * tree in a fresh process and another once its DFA is warm, which is also its
 * SLL parse's; galop gives the latter, in a fresh process too. A change that
 * gives such entries an SLL pass has to change this test on purpose.
 */
public final class PrefixTest {
    private static final String AGAIN = "OPEN OPEN LEAF LEAF LEAF";

    private PrefixTest() {}

    public static void main(String[] args) throws ReflectiveOperationException {
        check("native", galopgen.PrefixParser.class, text -> galopgen.PrefixParser.parseStat(text));
        check("antlr flavor", antlrflavor.PrefixGalopParser.class, text -> new antlrflavor.PrefixGalopParser(
                new CommonTokenStream(new antlrflavor.PrefixGalopLexer(CharStreams.fromString(text)))).stat());
        selfCalling();
        System.out.println("PrefixTest: ok");
    }

    private static antlrflavor.PrefixParser antlr(PredictionMode mode) {
        antlrflavor.PrefixParser p = new antlrflavor.PrefixParser(
                new CommonTokenStream(new antlrflavor.PrefixLexer(CharStreams.fromString(AGAIN))));
        p.getInterpreter().setPredictionMode(mode);
        return p;
    }

    private static void selfCalling() throws ReflectiveOperationException {
        antlrflavor.PrefixParser p = antlr(PredictionMode.LL);
        p.getInterpreter().clearDFA();
        String cold = p.again().toStringTree(p);
        String warm = antlr(PredictionMode.LL).again().toStringTree(p);
        String sll = antlr(PredictionMode.SLL).again().toStringTree(p);
        if (cold.equals(warm) || !warm.equals(sll)) {
            throw new AssertionError("ANTLR's trees: cold " + cold + ", warm " + warm + ", SLL " + sll
                    + "; want the last two equal, and not the first");
        }
        clear(galopgen.PrefixParser.class);
        clear(antlrflavor.PrefixGalopParser.class);
        same("native", warm, galopgen.PrefixParser.parseAgain(AGAIN).toStringTree());
        antlrflavor.PrefixGalopParser g = new antlrflavor.PrefixGalopParser(
                new CommonTokenStream(new antlrflavor.PrefixGalopLexer(CharStreams.fromString(AGAIN))));
        same("antlr flavor", warm, g.again().toStringTree(g));
        for (Class<?> parser : new Class<?>[] {galopgen.PrefixParser.class, antlrflavor.PrefixGalopParser.class}) {
            if (seen(parser).isEmpty()) {
                throw new AssertionError(parser + ": again ran no full-context prediction, want an LL parse");
            }
        }
    }

    private static void same(String flavor, String want, String got) {
        if (!want.equals(got)) {
            throw new AssertionError(flavor + ": " + got + ", want " + want);
        }
    }

    private static String nested(int depth) {
        return "CASE ".repeat(depth) + "1" + " END".repeat(depth);
    }

    private static Collection<?> seen(Class<?> parser) throws ReflectiveOperationException {
        Field field = parser.getDeclaredField("_FULL_SEEN");
        field.setAccessible(true);
        return (Collection<?>) field.get(null);
    }

    private static void clear(Class<?> parser) throws ReflectiveOperationException {
        Method clear = parser.getDeclaredMethod("_fullClear");
        clear.setAccessible(true);
        clear.invoke(null);
    }

    private static void check(String flavor, Class<?> parser, Consumer<String> parse)
            throws ReflectiveOperationException {
        Collection<?> seen = seen(parser);
        for (int depth : new int[] {10, 50, 100}) {
            clear(parser);
            parse.accept(nested(depth));
            if (!seen.isEmpty()) {
                throw new AssertionError(flavor + ", depth " + depth + ": " + seen.size()
                        + " full-context predictions, want none");
            }
            // What follows the statement makes the parse run again in LL mode.
            parse.accept(nested(depth) + " END");
            if (seen.size() < depth - 1) {
                throw new AssertionError(flavor + ", depth " + depth + ", with more input: " + seen.size()
                        + " full-context predictions, want at least " + (depth - 1));
            }
        }
    }
}
