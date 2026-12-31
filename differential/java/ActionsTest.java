package galopdiff;

import java.lang.reflect.Field;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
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
 * ActionsTest checks galop's Java lexer of a lexer grammar with code, or a
 * superclass, against ANTLR's Java lexer of it: the antlr flavor's, or the
 * native flavor's, which ActionsTest tells by its not being an ANTLR Lexer.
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
 * same records. The antlr flavor's lexer must do so also with its
 * interpreter replaced by TokensTest.CrLines, on each input and on the input
 * with its line feeds turned into carriage returns, and read through the
 * streams of Streams, which change what LA returns or getText gives.
 *
 * <p>A native lexer gives its tokens as TokensTest.galopTokens shows them,
 * which ANTLR's lexer's are shown as for it (TokensTest.lexerTokens): each
 * token's type, channel, text, line and column, hidden ones among the
 * others, then the errors; it stops with a LexerModeError where ANTLR's
 * lexer throws EmptyStackException. A native lexer's records are those of
 * the lexer object tokenize lexes with.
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

  /**
   * lex is what a lexer of class cls does on text, as a string; with
   * crLines, with its interpreter replaced by TokensTest.CrLines.
   */
  static String lex(Class<?> cls, String text, boolean crLines) throws ReflectiveOperationException {
    return lex(cls, CharStreams.fromString(text), crLines);
  }

  /** lex is what a lexer of class cls does on input, as for a text. */
  static String lex(Class<?> cls, CharStream input, boolean crLines) throws ReflectiveOperationException {
    Lexer lexer = (Lexer) cls.getConstructor(CharStream.class).newInstance(input);
    if (crLines) {
      lexer.setInterpreter(new TokensTest.CrLines(lexer));
    }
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
    return out.append(records(cls, lexer)).toString();
  }

  /**
   * nativeLex is what native lexer class cls does on text, as a string: its
   * tokens, then its records.
   */
  static String nativeLex(Class<?> cls, String text) throws ReflectiveOperationException {
    Object lexer = cls.getConstructor().newInstance();
    StringBuilder out = new StringBuilder();
    try {
      Object ts = cls.getMethod("tokenize", String.class).invoke(lexer, text);
      out.append(nativeTokens(ts));
    } catch (InvocationTargetException e) {
      if (!e.getCause().getClass().getSimpleName().equals("LexerModeError")) {
        throw e;
      }
      out.append("popMode with no saved mode");
    }
    return out.append('\n').append(records(cls, lexer)).toString();
  }

  /** antlrNativeLex is what ANTLR's lexer of class cls does on text, as nativeLex shows it. */
  static String antlrNativeLex(Class<?> cls, String text) throws ReflectiveOperationException {
    Lexer lexer = TokensTest.newLexer(cls, "");
    return TokensTest.lexerTokens(lexer, text, false) + "\n" + records(cls, lexer);
  }

  /** nativeTokens are the tokens ts of a native lexer, as TokensTest.galopTokens shows them. */
  static String nativeTokens(Object ts) throws ReflectiveOperationException {
    Class<?> c = ts.getClass();
    int[] types = (int[]) c.getField("types").get(ts);
    int[] lines = (int[]) c.getField("lines").get(ts);
    int[] columns = (int[]) c.getField("columns").get(ts);
    List<?> hidden = (List<?>) c.getField("hidden").get(ts);
    List<?> errors = (List<?>) c.getField("errors").get(ts);
    int[] errorAt = (int[]) c.getField("errorAt").get(ts);
    Method text = c.getMethod("text", int.class);
    Method hiddenText = c.getMethod("hiddenText", int.class);
    StringBuilder b = new StringBuilder();
    int h = 0;
    for (int i = 0; i < types.length; i++) {
      for (; h < hidden.size() && TokensTest.intField(hidden.get(h), "next") == i; h++) {
        Object t = hidden.get(h);
        TokensTest.token(b, TokensTest.intField(t, "type"), TokensTest.intField(t, "channel"),
            (String) hiddenText.invoke(ts, h), TokensTest.intField(t, "line"), TokensTest.intField(t, "column"));
      }
      TokensTest.token(b, types[i], 0, (String) text.invoke(ts, i), lines[i], columns[i]);
    }
    b.append("errors:\n");
    for (int i = 0; i < errors.size(); i++) {
      Object e = errors.get(i);
      b.append(TokensTest.intField(e, "line")).append(':').append(TokensTest.intField(e, "column")).append(' ')
          .append(e.getClass().getField("msg").get(e)).append(" @").append(errorAt[i]).append('\n');
    }
    return b.toString();
  }

  /** records are the RECORDS of lexer, of class cls, where it has them. */
  static String records(Class<?> cls, Object lexer) throws ReflectiveOperationException {
    StringBuilder out = new StringBuilder();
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
    boolean nativeFlavor = !Lexer.class.isAssignableFrom(galop);
    List<String> inputs = mutants(Inputs.lines(args[2]), ALPHABETS.get(args[3]));
    int failures = 0;
    int inserted = 0;
    int seen = 0;
    for (String text : inputs) {
      int i = seen++;
      String want = nativeFlavor ? antlrNativeLex(antlr, text) : lex(antlr, text, false);
      String got = nativeFlavor ? nativeLex(galop, text) : lex(galop, text, false);
      if (!got.equals(want)) {
        failures++;
        if (failures <= 10) {
          System.out.printf("%s:%n galop:%n%s ANTLR:%n%s", Debug.quote(text), got, want);
        }
      }
      // The antlr flavor's lexer with its interpreter replaced counts lines
      // through the replacement, as ANTLR's does.
      if (!nativeFlavor) {
        for (String t : new String[] {text, text.replace('\n', '\r')}) {
          String wantCr = lex(antlr, t, true);
          String gotCr = lex(galop, t, true);
          if (!gotCr.equals(wantCr)) {
            failures++;
            if (failures <= 10) {
              System.out.printf("%s, with CrLines:%n galop:%n%s ANTLR:%n%s", Debug.quote(t), gotCr, wantCr);
            }
          }
        }
        for (String name : Streams.namesFor(i, inputs.size())) {
          String wantOther = lex(antlr, Streams.STREAMS.get(name).apply(text), false);
          String gotOther = lex(galop, Streams.STREAMS.get(name).apply(text), false);
          if (!gotOther.equals(wantOther)) {
            failures++;
            if (failures <= 10) {
              System.out.printf("%s, through %s:%n galop:%n%s ANTLR:%n%s", Debug.quote(text), name, gotOther, wantOther);
            }
          }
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
