package galopdiff;

import java.lang.ref.WeakReference;
import java.lang.reflect.Field;
import java.util.List;

/**
 * Checks the bound of the prediction caches of galop's Java parser (_Caches), with
 * a copy of Chain.g4's parser whose caches may keep LIMIT contexts, where the
 * inputs need several times as many.
 *
 * <p>Usage: BoundTest json:&lt;rloc&gt;, the inputs. The trees and errors must be
 * those of the parser as galop writes it, whose caches do not start over on them.
 * After a parse the caches must be within the bound but for what one prediction
 * adds. A large input with a syntax error near its end goes past the bound, as
 * the parse that recovers from it uses the same caches to its end; nothing may
 * keep those after it.
 */
public final class BoundTest {
  private static final int LIMIT = 50_000;
  // MORE is what a prediction may add to full caches.
  private static final int MORE = 25_000;

  private BoundTest() {}

  public static void main(String[] args) throws Exception {
    List<String> inputs = PerfGate.inputsOf(args[0]);
    int most = 0;
    for (int pass = 0; pass < 2; pass++) {
      for (String text : inputs) {
        same(text);
        most = Math.max(most, kept(Caches.of(chainbounded.ChainParser.class)));
      }
    }
    int resets = Caches.of(chainbounded.ChainParser.class).resets;
    System.out.println("BoundTest: " + resets + " restarts, at most " + most + " contexts after a parse");
    if (resets < 10 || most > LIMIT + MORE) {
      throw new AssertionError("want at least 10 restarts, and at most " + (LIMIT + MORE) + " contexts");
    }
    if (Caches.of(galopgen.ChainParser.class).resets != 0) {
      throw new AssertionError("the parser as it is started over too");
    }

    // One large input that lacks its last token, and another without.
    String large = String.join("\n", inputs);
    large = large.substring(0, large.lastIndexOf(';'));
    WeakReference<Object> before = new WeakReference<>(caches());
    same(large);
    int after = kept(Caches.of(chainbounded.ChainParser.class));
    for (int i = 0; i < 50 && before.get() != null; i++) {
      System.gc();
      Thread.sleep(20);
    }
    System.out.println("BoundTest: " + after + " contexts after a large input with an error, "
        + (Caches.of(chainbounded.ChainParser.class).resets - resets) + " restarts");
    if (after > LIMIT + MORE) {
      throw new AssertionError("the parse's own caches stayed");
    }
    if (before.get() != null) {
      throw new AssertionError("something keeps caches that were replaced");
    }
  }

  private static int kept(Caches c) {
    return c.sllContexts + c.fullContexts;
  }

  private static Object caches() throws ReflectiveOperationException {
    Field f = chainbounded.ChainParser.class.getDeclaredField("_caches");
    f.setAccessible(true);
    return f.get(null);
  }

  private static void same(String text) {
    galopgen.ChainParser.Recovered<?> want = galopgen.ChainParser.parseProgWithRecovery(text);
    chainbounded.ChainParser.Recovered<?> got = chainbounded.ChainParser.parseProgWithRecovery(text);
    if (!got.root.toString().equals(want.root.toString())
        || !errors(got.errors).equals(errors(want.errors))) {
      throw new AssertionError("with a bound, another tree or other errors for an input of " + text.length()
          + " characters: " + errors(got.errors) + ", want " + errors(want.errors));
    }
  }

  /** errors is the errors without the parser's package. */
  private static String errors(List<?> errors) {
    return errors.toString().replaceAll("\\b\\w+\\.ChainParser", "ChainParser");
  }
}
