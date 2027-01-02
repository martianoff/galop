package galopdiff;

import java.util.List;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;

/**
 * Checks that the prediction caches of galop's Java parser keep only contexts
 * their states hold. Building a state makes many more: on Chain.g4's input (see
 * //differential/chain/input), 3.6 million for the 0.5 million to keep.
 *
 * <p>Usage: ContextsTest json:&lt;rloc&gt;, the inputs. Each input's tree must be
 * ANTLR's, and after the inputs, and after each of them cut short, which has a
 * syntax error, every context kept must be one a state reaches.
 */
public final class ContextsTest {
  private ContextsTest() {}

  public static void main(String[] args) throws Exception {
    List<String> inputs = PerfGate.inputsOf(args[0]);
    for (String text : inputs) {
      antlrgen.ChainParser antlr = new antlrgen.ChainParser(
          new CommonTokenStream(new antlrgen.ChainLexer(CharStreams.fromString(text))));
      String want = antlr.prog().toStringTree(antlr);
      String got = galopgen.ChainParser.parseProg(text).toString();
      if (!got.equals(want)) {
        throw new AssertionError("the tree of " + text + " is not ANTLR's:\n" + got + "\nwant\n" + want);
      }
    }
    check("after the inputs");
    for (String text : inputs) {
      galopgen.ChainParser.parseProgWithRecovery(text.substring(0, text.length() / 2));
    }
    check("after inputs with errors");
  }

  private static void check(String when) {
    Caches c = Caches.of(galopgen.ChainParser.class);
    System.out.println("ContextsTest: " + when + ": " + c.sllStates + " SLL states with " + c.sllContexts
        + " contexts, " + c.fullStates + " full-context states with " + c.fullContexts);
    if (c.sllContexts != c.sllHeld || c.fullContexts != c.fullHeld) {
      throw new AssertionError(when + ", the states hold " + c.sllHeld + " of " + c.sllContexts
          + " SLL contexts and " + c.fullHeld + " of " + c.fullContexts + " full-context ones");
    }
    if (c.sllStates < 1000 || c.fullStates < 100) {
      throw new AssertionError("too few states to tell");
    }
  }
}
