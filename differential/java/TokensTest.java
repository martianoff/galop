package galopdiff;

import java.lang.reflect.Field;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.EmptyStackException;
import java.util.List;
import org.antlr.v4.runtime.BaseErrorListener;
import org.antlr.v4.runtime.CharStream;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.Lexer;
import org.antlr.v4.runtime.RecognitionException;
import org.antlr.v4.runtime.Recognizer;
import org.antlr.v4.runtime.Token;
import org.antlr.v4.runtime.atn.LexerATNSimulator;

/**
 * TokensTest checks galop's native Java lexer and its antlr flavor's lexer
 * against ANTLR's Java lexer for the same grammar, on ANTLR's Java runtime.
 *
 * <p>Usage: TokensTest &lt;ANTLR lexer class&gt; &lt;galop lexer class&gt;
 * &lt;galop antlr-flavor lexer class&gt;
 * [inputs:&lt;rloc&gt; | samples:&lt;rloc&gt; | json:&lt;rloc&gt; | manifest:&lt;rloc&gt;]...
 *
 * <p>The inputs are files of escaped lines (inputs:), galop-sample sentences
 * (samples:), JSON arrays of strings (json:) and the files of corpus
 * manifests (manifest:); with the lines, sentences and strings come mutants
 * of them (code points inserted, inputs cut short), the sentences joined in
 * pairs and into one, and a few edge cases.
 * For each input both lexers must give the same tokens (type, channel, text,
 * line, column, through EOF), the same token recognition errors, and each
 * error after the same number of default-channel tokens; a lexer that pops
 * more modes than it pushed must fail on both. The token constants of ANTLR's
 * lexer must be the galop class's too.
 *
 * <p>The antlr flavor's lexer must also give each token's start and stop
 * index, and must declare ANTLR's constants under ANTLR's names, and the same
 * vocabulary, token, rule, channel and mode names and grammar file name. One
 * instance of it lexes every input, reset with setInputStream, as one of
 * ANTLR's lexer does. With its interpreter replaced by CrLines, it must give
 * ANTLR's tokens, lines and columns too, on each input and on the input with
 * its line feeds turned into carriage returns. Read through the streams of
 * Streams, which change what LA returns or getText gives, it must give
 * ANTLR's tokens for every input but the files and the joined ones.
 *
 * <p>It exits 1 on any mismatch.
 */
public final class TokensTest {
  private TokensTest() {}

  /** antlrTokens are ANTLR's lexer's tokens of text, as galopTokens shows galop's. */
  static String antlrTokens(Class<?> lexerClass, String text) throws ReflectiveOperationException {
    return lexerTokens(newLexer(lexerClass, ""), text, false);
  }

  /** newLexer is a lexer of class lexerClass over text. */
  static Lexer newLexer(Class<?> lexerClass, String text) throws ReflectiveOperationException {
    return (Lexer) lexerClass.getConstructor(org.antlr.v4.runtime.CharStream.class)
        .newInstance(CharStreams.fromString(text));
  }

  /**
   * lexerTokens are the tokens lexer gives for text, its input set to text,
   * with each token's start and stop index when indices is set.
   */
  static String lexerTokens(Lexer lexer, String text, boolean indices) {
    return lexerTokens(lexer, CharStreams.fromString(text), indices);
  }

  /** lexerTokens are the tokens lexer gives for input, as for a text. */
  static String lexerTokens(Lexer lexer, CharStream input, boolean indices) {
    lexer.setInputStream(input);
    lexer.removeErrorListeners();
    StringBuilder tokens = new StringBuilder();
    StringBuilder errors = new StringBuilder();
    int[] defaults = {0};
    lexer.addErrorListener(new BaseErrorListener() {
      @Override
      public void syntaxError(Recognizer<?, ?> r, Object symbol, int line, int column, String msg, RecognitionException e) {
        errors.append(line).append(':').append(column).append(' ').append(msg).append(" @").append(defaults[0]).append('\n');
      }
    });
    try {
      for (;;) {
        Token t = lexer.nextToken();
        token(tokens, t.getType(), t.getChannel(), t.getText(), t.getLine(), t.getCharPositionInLine());
        if (indices) {
          tokens.setLength(tokens.length() - 1);
          tokens.append(" [").append(t.getStartIndex()).append(", ").append(t.getStopIndex()).append("]\n");
        }
        if (t.getChannel() == Token.DEFAULT_CHANNEL) {
          defaults[0]++;
        }
        if (t.getType() == Token.EOF) {
          return tokens + "errors:\n" + errors;
        }
      }
    } catch (EmptyStackException e) {
      return "popMode with no saved mode";
    }
  }

  /**
   * CrLines is an interpreter that also counts a carriage return not
   * followed by a line feed as a line break, as some projects put in their
   * lexers with setInterpreter: ANTLR's lexer counts lines through its
   * consume.
   */
  static final class CrLines extends LexerATNSimulator {
    CrLines(Lexer lexer) {
      super(lexer, lexer.getATN(), lexer.getInterpreter().decisionToDFA, lexer.getInterpreter().getSharedContextCache());
    }

    @Override
    public void consume(CharStream input) {
      int c = input.LA(1);
      if (c == '\n' || (c == '\r' && input.LA(2) != '\n')) {
        setLine(getLine() + 1);
        setCharPositionInLine(0);
      } else {
        setCharPositionInLine(getCharPositionInLine() + 1);
      }
      input.consume();
    }
  }

  /** crLexer is a lexer of class lexerClass with a CrLines interpreter. */
  static Lexer crLexer(Class<?> lexerClass) throws ReflectiveOperationException {
    Lexer lexer = newLexer(lexerClass, "");
    lexer.setInterpreter(new CrLines(lexer));
    return lexer;
  }

  static void token(StringBuilder b, int type, int channel, String text, int line, int column) {
    b.append(type).append(' ').append(channel).append(' ').append(Debug.quote(text)).append(' ')
        .append(line).append(':').append(column).append('\n');
  }

  /** galopTokens are galop's tokens of text: each token, then the errors. */
  static String galopTokens(Method lex, String text) throws ReflectiveOperationException {
    Object ts;
    try {
      ts = lex.invoke(null, text);
    } catch (InvocationTargetException e) {
      if (e.getCause().getClass().getSimpleName().equals("LexerModeError")) {
        return "popMode with no saved mode";
      }
      throw e;
    }
    Class<?> c = ts.getClass();
    int[] types = (int[]) c.getField("types").get(ts);
    int[] lines = (int[]) c.getField("lines").get(ts);
    int[] columns = (int[]) c.getField("columns").get(ts);
    List<?> hidden = (List<?>) c.getField("hidden").get(ts);
    List<?> errors = (List<?>) c.getField("errors").get(ts);
    int[] errorAt = (int[]) c.getField("errorAt").get(ts);
    Method textOf = c.getMethod("text", int.class);
    StringBuilder b = new StringBuilder();
    int h = 0;
    for (int i = 0; i < types.length; i++) {
      for (; h < hidden.size() && intField(hidden.get(h), "next") == i; h++) {
        Object t = hidden.get(h);
        token(b, intField(t, "type"), intField(t, "channel"),
            text.substring(intField(t, "start"), intField(t, "end")), intField(t, "line"), intField(t, "column"));
      }
      token(b, types[i], 0, (String) textOf.invoke(ts, i), lines[i], columns[i]);
    }
    b.append("errors:\n");
    for (int i = 0; i < errors.size(); i++) {
      Object e = errors.get(i);
      b.append(intField(e, "line")).append(':').append(intField(e, "column")).append(' ')
          .append(e.getClass().getField("msg").get(e)).append(" @").append(errorAt[i]).append('\n');
    }
    return b.toString();
  }

  static int intField(Object o, String name) throws ReflectiveOperationException {
    return o.getClass().getField(name).getInt(o);
  }

  /** constantProblems lists ANTLR's token, channel and mode constants galop's class lacks. */
  static List<String> constantProblems(Class<?> antlr, Class<?> galop) throws ReflectiveOperationException {
    List<String> skip = Arrays.asList("DEFAULT_MODE", "MORE", "SKIP", "DEFAULT_TOKEN_CHANNEL", "HIDDEN",
        "MIN_CHAR_VALUE", "MAX_CHAR_VALUE", "EOF");
    List<String> out = new ArrayList<>();
    for (Field f : antlr.getDeclaredFields()) {
      int m = f.getModifiers();
      if (!Modifier.isStatic(m) || !Modifier.isPublic(m) || f.getType() != int.class || skip.contains(f.getName())
          || f.getName().startsWith("_")) {
        continue;
      }
      int want = f.getInt(null);
      boolean found = false;
      for (String name : new String[] {f.getName(), f.getName() + "_"}) {
        try {
          if (galop.getField(name).getInt(null) == want) {
            found = true;
          }
        } catch (NoSuchFieldException e) {
          // try the next name
        }
      }
      if (!found) {
        out.add("constant " + f.getName() + ": ANTLR " + want + ", galop has no such constant");
      }
    }
    return out;
  }

  /**
   * declarationProblems lists what the antlr flavor's lexer declares
   * differently from ANTLR's: a constant, or a name the lexer gives.
   */
  static List<String> declarationProblems(Class<?> antlr, Class<?> galop) throws ReflectiveOperationException {
    List<String> out = new ArrayList<>();
    for (Field f : antlr.getDeclaredFields()) {
      int m = f.getModifiers();
      if (!Modifier.isStatic(m) || !Modifier.isPublic(m) || f.getType() != int.class) {
        continue;
      }
      try {
        Field g = galop.getField(f.getName());
        if (g.getInt(null) != f.getInt(null)) {
          out.add("constant " + f.getName() + ": ANTLR " + f.getInt(null) + ", galop " + g.getInt(null));
        }
      } catch (NoSuchFieldException e) {
        out.add("constant " + f.getName() + ": galop's antlr-flavor lexer has no such constant");
      }
    }
    Lexer a = newLexer(antlr, "");
    Lexer g = newLexer(galop, "");
    compare(out, "ruleNames", Arrays.asList(a.getRuleNames()), Arrays.asList(g.getRuleNames()));
    compare(out, "channelNames", Arrays.asList(a.getChannelNames()), Arrays.asList(g.getChannelNames()));
    compare(out, "modeNames", Arrays.asList(a.getModeNames()), Arrays.asList(g.getModeNames()));
    compare(out, "grammarFileName", a.getGrammarFileName(), g.getGrammarFileName());
    compare(out, "maxTokenType", a.getVocabulary().getMaxTokenType(), g.getVocabulary().getMaxTokenType());
    for (int t = 0; t <= a.getVocabulary().getMaxTokenType() + 1; t++) {
      compare(out, "literal name " + t, a.getVocabulary().getLiteralName(t), g.getVocabulary().getLiteralName(t));
      compare(out, "symbolic name " + t, a.getVocabulary().getSymbolicName(t), g.getVocabulary().getSymbolicName(t));
      compare(out, "display name " + t, a.getVocabulary().getDisplayName(t), g.getVocabulary().getDisplayName(t));
    }
    @SuppressWarnings("deprecation")
    List<String> want = Arrays.asList(a.getTokenNames());
    @SuppressWarnings("deprecation")
    List<String> got = Arrays.asList(g.getTokenNames());
    compare(out, "tokenNames", want, got);
    return out;
  }

  static void compare(List<String> out, String what, Object want, Object got) {
    if (want == null ? got != null : !want.equals(got)) {
      out.add(what + ": ANTLR " + want + ", galop " + got);
    }
  }

  public static void main(String[] args) throws Exception {
    Class<?> antlr = Class.forName(args[0]);
    Class<?> galop = Class.forName(args[1]);
    Class<?> galopAntlr = Class.forName(args[2]);
    Method lex = galop.getMethod("lex", String.class);
    List<String> problems = constantProblems(antlr, galop);
    problems.addAll(declarationProblems(antlr, galopAntlr));

    List<String[]> inputs = new ArrayList<>();
    List<String> sentences = new ArrayList<>();
    List<String[]> files = new ArrayList<>();
    for (int i = 3; i < args.length; i++) {
      String a = args[i];
      String rloc = a.substring(a.indexOf(':') + 1);
      if (a.startsWith("inputs:")) {
        sentences.addAll(Inputs.lines(rloc));
      } else if (a.startsWith("samples:")) {
        sentences.addAll(Inputs.samples(rloc));
      } else if (a.startsWith("json:")) {
        sentences.addAll(Inputs.json(rloc));
      } else if (a.startsWith("manifest:")) {
        files.addAll(Inputs.manifest(rloc));
      } else {
        throw new IllegalArgumentException("unknown inputs " + a);
      }
    }
    for (int i = 0; i < sentences.size(); i++) {
      inputs.add(new String[] {"input " + i, sentences.get(i)});
    }
    List<String> mutants = Inputs.mutants(sentences);
    for (int i = 0; i < mutants.size(); i++) {
      inputs.add(new String[] {"mutant " + i, mutants.get(i)});
    }
    for (int i = 0; i + 1 < sentences.size(); i += 2) {
      inputs.add(new String[] {"pair " + i / 2, sentences.get(i) + "\n" + sentences.get(i + 1)});
    }
    int single = inputs.size();
    inputs.add(new String[] {"joined", String.join("\n", sentences)});
    inputs.add(new String[] {"empty", ""});
    inputs.add(new String[] {"newline", "\n"});
    for (String c : new String[] {"\"", "'", "/", "\\", "{", "@", "$", "\u0000", "é", "😀", "\ud83d"}) {
      inputs.add(new String[] {"one code point " + Debug.quote(c), c});
    }
    inputs.addAll(files);

    int mismatches = 0;
    int flavorMismatches = 0;
    Lexer antlrLexer = newLexer(antlr, "");
    Lexer flavorLexer = newLexer(galopAntlr, "");
    Lexer antlrCr = crLexer(antlr);
    Lexer flavorCr = crLexer(galopAntlr);
    int crMismatches = 0;
    int streamMismatches = 0;
    int seen = 0;
    for (String[] in : inputs) {
      String want = antlrTokens(antlr, in[1]);
      String got = galopTokens(lex, in[1]);
      if (!want.equals(got)) {
        mismatches++;
        if (mismatches <= 5) {
          problems.add(in[0] + " " + Debug.quote(Debug.cut(in[1], 80)) + ":\n" + Debug.diff(want, got));
        }
      }
      String wantIndexed = lexerTokens(antlrLexer, in[1], true);
      String gotIndexed = lexerTokens(flavorLexer, in[1], true);
      if (!wantIndexed.equals(gotIndexed)) {
        flavorMismatches++;
        if (flavorMismatches <= 5) {
          problems.add("antlr flavor: " + in[0] + " " + Debug.quote(Debug.cut(in[1], 80)) + ":\n"
              + Debug.diff(wantIndexed, gotIndexed));
        }
      }
      int i = seen++;
      if (i < single) {
        for (String name : Streams.namesFor(i, single)) {
          String wantOther = lexerTokens(antlrLexer, Streams.STREAMS.get(name).apply(in[1]), true);
          String gotOther = lexerTokens(flavorLexer, Streams.STREAMS.get(name).apply(in[1]), true);
          if (!wantOther.equals(gotOther)) {
            streamMismatches++;
            if (streamMismatches <= 5) {
              problems.add("antlr flavor through " + name + ": " + in[0] + " " + Debug.quote(Debug.cut(in[1], 80)) + ":\n"
                  + Debug.diff(wantOther, gotOther));
            }
          }
        }
      }
      for (String text : new String[] {in[1], in[1].replace('\n', '\r')}) {
        String wantCr = lexerTokens(antlrCr, text, true);
        String gotCr = lexerTokens(flavorCr, text, true);
        if (!wantCr.equals(gotCr)) {
          crMismatches++;
          if (crMismatches <= 5) {
            problems.add("antlr flavor with CrLines: " + in[0] + " " + Debug.quote(Debug.cut(text, 80)) + ":\n"
                + Debug.diff(wantCr, gotCr));
          }
        }
      }
    }
    System.out.println(inputs.size() + " inputs, " + mismatches + " mismatches, " + flavorMismatches
        + " in the antlr flavor, " + crMismatches + " with CrLines, " + streamMismatches + " through other streams");
    if (streamMismatches > 5) {
      problems.add("... " + streamMismatches + " inputs differ in all in the antlr flavor through other streams");
    }
    if (crMismatches > 5) {
      problems.add("... " + crMismatches + " inputs differ in all in the antlr flavor with CrLines");
    }
    if (mismatches > 5) {
      problems.add("... " + mismatches + " inputs differ in all");
    }
    if (flavorMismatches > 5) {
      problems.add("... " + flavorMismatches + " inputs differ in all in the antlr flavor");
    }
    for (String p : problems) {
      System.out.println(p);
    }
    System.exit(problems.isEmpty() ? 0 : 1);
  }
}
