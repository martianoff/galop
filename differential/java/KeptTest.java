package galopdiff;

import java.lang.ref.WeakReference;
import java.lang.reflect.Field;
import java.util.ArrayList;
import java.util.List;
import java.util.Objects;

import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;
import org.antlr.v4.runtime.ParserRuleContext;

/**
 * Checks that nothing a program keeps of a parse holds on to prediction caches
 * that were replaced (see _Caches), in galop's native Java parser of Nested.g4, a
 * grammar with code, whose every parse is a walk, which uses the same caches to
 * its end, and in the antlr flavor's of Fallback.g4. Their caches start over every
 * few contexts (see SMALL_CACHES), and the test keeps every parser, tree, error
 * and exception, of valid and invalid input.
 *
 * <p>Usage: KeptTest &lt;rloc&gt;, the rules and inputs for Fallback.g4.
 */
public final class KeptTest {
  private static final int PROGRAMS = 40;

  /** kept is what the program keeps, and made the caches there were before each parse. */
  private static final List<Object> kept = new ArrayList<>();
  private static final List<WeakReference<Object>> made = new ArrayList<>();
  private static int exceptions;

  private KeptTest() {}

  public static void main(String[] args) throws Exception {
    Field caches = caches(galopgen.NestedParser.class);
    for (int n = 1; n <= PROGRAMS; n++) {
      // Valid, and without the last token.
      for (String end : new String[] {"x else x", "x else"}) {
        String text = "if ".repeat(n) + end;
        // plain twice: the second full-context prediction of a kind is cached.
        for (int i = 0; i < 3; i++) {
          made.add(new WeakReference<>(caches.get(null)));
          nested(text, i < 2);
        }
      }
    }
    check("native", caches);

    caches = caches(antlrflavor.FallbackGalopParser.class);
    for (String line : Inputs.text(args[0]).split("\n")) {
      if (!line.isEmpty() && !line.startsWith("#")) {
        String[] row = line.split("\t", -1);
        made.add(new WeakReference<>(caches.get(null)));
        fallback(row[0], row[1]);
      }
    }
    check("antlr flavor", caches);
  }

  private static void nested(String text, boolean plain) {
    galopgen.NestedParser p = new galopgen.NestedParser(galopgen.NestedLexer.lex(text));
    kept.add(plain ? p.parsePlainWithRecovery() : p.parseProgWithRecovery());
    kept.add(p.result);
    kept.add(p);
    keepExceptions(p.result);
  }

  private static void keepExceptions(galopgen.NestedParser.ParserRuleContext ctx) {
    if (ctx.exception != null) {
      kept.add(ctx.exception);
      exceptions++;
    }
    for (int i = 0; i < ctx.getChildCount(); i++) {
      if (ctx.getChild(i) instanceof galopgen.NestedParser.ParserRuleContext) {
        keepExceptions((galopgen.NestedParser.ParserRuleContext) ctx.getChild(i));
      }
    }
  }

  private static void fallback(String rule, String text) throws ReflectiveOperationException {
    antlrflavor.FallbackGalopParser p = new antlrflavor.FallbackGalopParser(
        new CommonTokenStream(new antlrflavor.FallbackGalopLexer(CharStreams.fromString(text))));
    p.removeErrorListeners();
    ParserRuleContext tree = (ParserRuleContext) p.getClass().getMethod(rule).invoke(p);
    kept.add(tree);
    kept.add(p);
    keepExceptions(tree);
  }

  private static void keepExceptions(ParserRuleContext ctx) {
    if (ctx.exception != null) {
      kept.add(ctx.exception);
      exceptions++;
    }
    for (int i = 0; i < ctx.getChildCount(); i++) {
      if (ctx.getChild(i) instanceof ParserRuleContext) {
        keepExceptions((ParserRuleContext) ctx.getChild(i));
      }
    }
  }

  /** check is that of the caches made only the current ones are alive, and forgets what was kept. */
  private static void check(String what, Field caches) throws Exception {
    Object now = caches.get(null);
    int replaced = 0;
    for (int i = 0; i < 50; i++) {
      System.gc();
      Thread.sleep(20);
      replaced = (int) made.stream().map(WeakReference::get).filter(Objects::nonNull).filter(c -> c != now)
          .distinct().count();
      if (replaced == 0) {
        break;
      }
    }
    System.out.println("KeptTest: " + what + ": " + made.size() + " parses, " + kept.size() + " objects kept, "
        + exceptions + " of them exceptions, which hold " + replaced + " replaced caches");
    if (replaced > 0) {
      throw new AssertionError(what + ": what the program keeps holds " + replaced + " caches that were replaced");
    }
    if (made.get(0).get() != null || exceptions == 0) {
      throw new AssertionError(what + ": no caches were replaced, or no exceptions kept");
    }
    made.clear();
    kept.clear();
    exceptions = 0;
  }

  /** caches is the static field of a parser, or of a class nested in it, with its current caches. */
  private static Field caches(Class<?> parser) throws NoSuchFieldException {
    Field f = parser.getDeclaredField("_caches");
    f.setAccessible(true);
    return f;
  }
}
