package galopdiff;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import org.antlr.v4.runtime.BaseErrorListener;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;
import org.antlr.v4.runtime.RecognitionException;
import org.antlr.v4.runtime.Recognizer;

/**
 * Checks that a parse of //differential/endless:Endless.g4, which has rules no
 * input ends, ends where ANTLR's overflows its stack: with the syntax errors up
 * to there, one that names the rule, and the tree built so far.
 */
public final class EndlessTest {
    // The inputs, with the tree and then the errors, the same in every target.
    private static final String[][] CASES = {
        {"", "s", "line 1:0 mismatched input '<EOF>' expecting {'k', 'm', 'x'}"},
        {"x", "(s (a (b x) (a b (a (b <EOF>)))))", "line 1:1 mismatched input '<EOF>' expecting 'x'", "line 1:1 parse stopped: rule a can never end, it calls itself again without reading a token"},
        {"x x", "(s (a (b x) (a (b x) (a b (a (b <EOF>))))))", "line 1:3 mismatched input '<EOF>' expecting 'x'", "line 1:3 parse stopped: rule a can never end, it calls itself again without reading a token"},
        {"x y", "(s (a (b x) (a (b y) (a b (a (b <EOF>))))))", "line 1:2 mismatched input 'y' expecting 'x'", "line 1:3 parse stopped: rule a can never end, it calls itself again without reading a token"},
        {"y", "(s y)", "line 1:0 mismatched input 'y' expecting {'k', 'm', 'x'}"},
        {"k", "(s k (t u) <EOF>)", "line 1:1 mismatched input '<EOF>' expecting 'y'"},
        {"k y", "(s k (t (u y (t u))) <EOF>)", "line 1:3 mismatched input '<EOF>' expecting 'y'"},
        {"k y y x", "(s k (t (u y (t (u y (t (t u) x))))) <EOF>)", "line 1:6 mismatched input 'x' expecting 'y'"},
        {"k x", "(s k (t (t u) x) <EOF>)", "line 1:2 mismatched input 'x' expecting 'y'"},
        {"m", "(s m (l b (l (b <EOF>))))", "line 1:1 mismatched input '<EOF>' expecting 'x'", "line 1:1 parse stopped: rule l can never end, it calls itself again without reading a token"},
        {"m x", "(s m (l (b x) (l b (l (b <EOF>)))))", "line 1:3 mismatched input '<EOF>' expecting 'x'", "line 1:3 parse stopped: rule l can never end, it calls itself again without reading a token"},
        {"m x y", "(s m (l (b x) (l b (l (b y) (l (b <EOF>))))))", "line 1:4 mismatched input 'y' expecting 'x'", "line 1:5 parse stopped: rule l can never end, it calls itself again without reading a token"},
        {"m y x y", "(s m (l (b y x) (l b (l (b y) (l (b <EOF>))))))", "line 1:2 extraneous input 'y' expecting 'x'", "line 1:6 mismatched input 'y' expecting 'x'", "line 1:7 parse stopped: rule l can never end, it calls itself again without reading a token"},
    };

    private EndlessTest() {}

    public static void main(String[] args) {
        for (String[] c : CASES) {
            check("the native flavor", c, nativeFlavor(c[0]));
            check("the antlr flavor", c, antlrFlavor(c[0]));
        }
        System.out.println("EndlessTest: ok");
    }

    private static List<String> nativeFlavor(String src) {
        galopgen.EndlessParser.Recovered<?> r = galopgen.EndlessParser.parseSWithRecovery(src);
        List<String> out = new ArrayList<>(List.of(r.root.toStringTree()));
        for (galopgen.EndlessParser.ParseError e : r.errors) {
            out.add("line " + e.line + ":" + e.column + " " + e.msg);
        }
        return out;
    }

    private static List<String> antlrFlavor(String src) {
        antlrflavor.EndlessGalopParser p = new antlrflavor.EndlessGalopParser(
                new CommonTokenStream(new antlrflavor.EndlessLexer(CharStreams.fromString(src))));
        List<String> errors = new ArrayList<>();
        p.removeErrorListeners();
        p.addErrorListener(new BaseErrorListener() {
            @Override
            public void syntaxError(Recognizer<?, ?> r, Object symbol, int line, int column, String msg,
                    RecognitionException e) {
                errors.add("line " + line + ":" + column + " " + msg);
            }
        });
        List<String> out = new ArrayList<>(List.of(p.s().toStringTree(p)));
        out.addAll(errors);
        return out;
    }

    private static void check(String who, String[] c, List<String> got) {
        List<String> want = Arrays.asList(c).subList(1, c.length);
        if (!got.equals(want)) {
            throw new AssertionError(who + " of \"" + c[0] + "\" gives " + got + ", want " + want);
        }
    }
}
