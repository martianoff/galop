package galopdiff;

import java.lang.reflect.Field;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Random;
import org.antlr.v4.runtime.BaseErrorListener;
import org.antlr.v4.runtime.CharStream;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.Lexer;
import org.antlr.v4.runtime.RecognitionException;
import org.antlr.v4.runtime.Recognizer;
import org.antlr.v4.runtime.Token;

/**
 * ActionsTest checks galop's antlr flavor Java lexer of a lexer grammar with
 * code, or a superclass, against ANTLR's Java lexer of it.
 *
 * <p>Usage: ActionsTest &lt;ANTLR lexer class&gt; &lt;galop lexer class&gt;
 * &lt;inputs rloc&gt; &lt;alphabet&gt;
 *
 * <p>The inputs are a file of inputs, one a line, with backslash escapes,
 * and mutants of each: code points of an alphabet inserted, code points
 * removed or swapped. The alphabet is named: actions for JavaActions.g4, seek
 * for JavaSeek.g4. For each input galop's lexer must give ANTLR's tokens
 * (type, channel, start, stop, text, line, column, through EOF) and token
 * recognition errors, in the same order, and what the lexer records: the log
 * its actions write, and what its superclass saw (JavaActionsBase's seen and
 * skips); where ANTLR's lexer throws, galop's must throw the same after the
 * same records.
 *
 * <p>It exits 1 on any mismatch.
 */
public final class ActionsTest {
  private ActionsTest() {}

  /** ALPHABETS are the code points the mutants insert, by grammar. */
  private static final Map<String, String> ALPHABETS = Map.of(
      "actions", "#<>/[]{}()\"!~%^*+@.$=az09A \né😀",
      "seek", "0123..456789..<>ab \n");

  /** RECORDS are the lexer's fields lex reports, where the class has them. */
  private static final String[] RECORDS = {"log", "seen", "skips"};

  /** lex is what a lexer of class cls does on text, as a string. */
  static String lex(Class<?> cls, String text) throws ReflectiveOperationException {
    Lexer lexer = (Lexer) cls.getConstructor(CharStream.class).newInstance(CharStreams.fromString(text));
    lexer.removeErrorListeners();
    StringBuilder out = new StringBuilder();
    lexer.addErrorListener(new BaseErrorListener() {
      @Override
      public void syntaxError(Recognizer<?, ?> r, Object symbol, int line, int column, String msg, RecognitionException e) {
        out.append("error ").append(line).append(':').append(column).append(' ').append(msg).append('\n');
      }
    });
    try {
      for (;;) {
        Token t = lexer.nextToken();
        out.append(t.getType()).append(' ').append(t.getChannel()).append(" [").append(t.getStartIndex()).append(", ")
            .append(t.getStopIndex()).append("] <").append(t.getText()).append("> ").append(t.getLine()).append(':')
            .append(t.getCharPositionInLine()).append('\n');
        if (t.getType() == Token.EOF) {
          break;
        }
      }
    } catch (RuntimeException e) {
      out.append("thrown ").append(e.getClass().getName()).append('\n');
    }
    for (String name : RECORDS) {
      Field f = field(cls, name);
      if (f != null) {
        out.append(name).append(' ').append(f.get(lexer)).append('\n');
      }
    }
    return out.toString();
  }

  /** field is the public field name of cls, or null. */
  static Field field(Class<?> cls, String name) {
    try {
      return cls.getField(name);
    } catch (NoSuchFieldException e) {
      return null;
    }
  }

  /** mutants are the lines and, for 40 rounds, a mutant of each. */
  static List<String> mutants(List<String> lines, String alphabet) {
    int[] alpha = alphabet.codePoints().toArray();
    Random rnd = new Random(1);
    List<String> out = new ArrayList<>(lines);
    for (int k = 0; k < 40; k++) {
      for (String s : lines) {
        List<Integer> cs = new ArrayList<>();
        s.codePoints().forEach(cs::add);
        for (int m = 1 + rnd.nextInt(3); m > 0; m--) {
          int i = rnd.nextInt(cs.size() + 1);
          switch (rnd.nextInt(3)) {
            case 0:
              cs.add(i, alpha[rnd.nextInt(alpha.length)]);
              break;
            case 1:
              if (i < cs.size()) {
                cs.remove(i);
              }
              break;
            default:
              if (i + 1 < cs.size()) {
                cs.add(i, cs.remove(i + 1));
              }
          }
        }
        StringBuilder b = new StringBuilder();
        for (int c : cs) {
          b.appendCodePoint(c);
        }
        out.add(b.toString());
      }
    }
    return out;
  }

  public static void main(String[] args) throws Exception {
    Class<?> antlr = Class.forName(args[0]);
    Class<?> galop = Class.forName(args[1]);
    List<String> inputs = mutants(Inputs.lines(args[2]), ALPHABETS.get(args[3]));
    int failures = 0;
    int inserted = 0;
    for (String text : inputs) {
      String want = lex(antlr, text);
      String got = lex(galop, text);
      if (!got.equals(want)) {
        failures++;
        if (failures <= 10) {
          System.out.printf("%s:%n galop:%n%s ANTLR:%n%s", Debug.quote(text), got, want);
        }
      }
      if (want.contains("] <;> ")) {
        inserted++;
      }
    }
    // With JavaActionsBase, which inserts a ";" before each "\n", enough
    // inputs must have one.
    if (field(antlr, "seen") != null && inserted < inputs.size() / 20) {
      failures++;
      System.out.printf("of %d inputs, only %d have a token the superclass inserted%n", inputs.size(), inserted);
    }
    System.out.printf("%d inputs, %d failures%n", inputs.size(), failures);
    System.exit(failures > 0 ? 1 : 0);
  }
}
