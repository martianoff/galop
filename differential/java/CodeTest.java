package galopdiff;

import java.lang.reflect.Field;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Random;
import java.util.Set;
import java.util.TreeMap;
import java.util.regex.Pattern;
import org.antlr.v4.runtime.BaseErrorListener;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;
import org.antlr.v4.runtime.Lexer;
import org.antlr.v4.runtime.Parser;
import org.antlr.v4.runtime.RecognitionException;
import org.antlr.v4.runtime.Recognizer;
import org.antlr.v4.runtime.atn.ATN;
import org.antlr.v4.runtime.atn.ParserATNSimulator;
import org.antlr.v4.runtime.atn.PredictionContextCache;
import org.antlr.v4.runtime.dfa.DFA;

/**
 * CodeTest checks galop's native Java parser of a grammar with code in its
 * parser rules against the parser ANTLR's tool generates for the same
 * grammar, on ANTLR's Java runtime.
 *
 * <p>Usage: CodeTest &lt;ANTLR prefix&gt; &lt;galop prefix&gt; &lt;start
 * rule&gt; samples:&lt;rloc&gt; [&lt;mutants&gt;]
 *
 * <p>The classes are the prefix and Lexer, and the prefix and Parser
 * (antlrgen.CodeLexer, galopgen.CodeParser). Both parsers have a field
 * trace, a list the grammar's actions record what they see in. The inputs
 * are the programs, the sentences of a galop-sample file, and &lt;mutants&gt;
 * (default 3000) mutants of them: a program with one token removed,
 * duplicated, swapped with the next one, or with the text of another token
 * of the programs put before it. The entry rule takes no arguments.
 *
 * <p>For each input, galop's parser (new &lt;Grammar&gt;Parser(tokens)
 * .parse&lt;Start&gt;WithRecovery()) must give what ANTLR's gives:
 *
 * <ul>
 *   <li>the trace, everything the actions recorded, in order;
 *   <li>the tree of contexts (galop's parser's result): each context's
 *       class, start and stop tokens, invoking state, exception, attributes
 *       and labels, and children;
 *   <li>every error, lexical or syntactic, those the code reports
 *       (notifyErrorListeners) and failed predicates included (merged with
 *       the lexer's errors, see mergeErrors);
 * </ul>
 *
 * and where ANTLR reports a syntax error, galop's parse&lt;Start&gt; must
 * throw ParseError with ANTLR's first error, once the trace holds what
 * ANTLR's held when it reported it.
 *
 * <p>ANTLR's parser is run as in a fresh process, with empty DFAs, so that
 * its errors do not depend on the inputs before (galop's do not), and also
 * with the DFAs it kept, whose trace and tree must be the same.
 *
 * <p>It exits 1 on any mismatch, or when no input is valid.
 */
public final class CodeTest {
  private final Class<?> antlrLexer;
  private final Class<?> antlrParser;
  private final Class<?> galopParser;
  private final Method lex;
  private final Method mergeErrors;
  private final Class<?> parseError;
  private final String start;
  private final String entry;

  CodeTest(String antlrPrefix, String galopPrefix, String start) throws ReflectiveOperationException {
    antlrLexer = Class.forName(antlrPrefix + "Lexer");
    antlrParser = Class.forName(antlrPrefix + "Parser");
    galopParser = Class.forName(galopPrefix + "Parser");
    lex = Class.forName(galopPrefix + "Lexer").getMethod("lex", String.class);
    Class<?> recovered = Class.forName(galopPrefix + "Parser$Recovered");
    mergeErrors = galopParser.getMethod("mergeErrors", recovered);
    parseError = Class.forName(galopPrefix + "Parser$ParseError");
    this.start = start;
    entry = "parse" + Character.toUpperCase(start.charAt(0)) + start.substring(1);
  }

  /**
   * Recorder records every error, the lexer's and the parser's, in order,
   * with how long the trace was when the parser's first error was reported.
   */
  static final class Recorder extends BaseErrorListener {
    final List<String> trace;
    final List<String> errors = new ArrayList<>();
    String first;
    int firstTrace;

    Recorder(List<String> trace) {
      this.trace = trace;
    }

    @Override
    public void syntaxError(Recognizer<?, ?> r, Object symbol, int line, int column, String msg, RecognitionException e) {
      String err = line + ":" + column + " " + msg;
      if (first == null && r instanceof Parser) {
        first = err;
        firstTrace = trace.size();
      }
      errors.add(err);
    }
  }

  /** Run is a parse's trace, tree of contexts and errors. */
  static final class Run {
    List<String> trace;
    String tree;
    List<String> errors = new ArrayList<>();
    String first;
    int firstTrace;
  }

  @SuppressWarnings("unchecked")
  private static List<String> traceOf(Object parser) throws ReflectiveOperationException {
    return (List<String>) parser.getClass().getField("trace").get(parser);
  }

  /** antlrRun parses text with ANTLR's parser: with empty DFAs (fresh) or the ones it kept. */
  Run antlrRun(String text, boolean fresh) throws ReflectiveOperationException {
    Lexer lexer = (Lexer) antlrLexer.getConstructor(org.antlr.v4.runtime.CharStream.class)
        .newInstance(CharStreams.fromString(text));
    Parser p = (Parser) antlrParser.getConstructor(org.antlr.v4.runtime.TokenStream.class)
        .newInstance(new CommonTokenStream(lexer));
    if (fresh) {
      ATN atn = p.getATN();
      DFA[] dfas = new DFA[atn.getNumberOfDecisions()];
      for (int i = 0; i < dfas.length; i++) {
        dfas[i] = new DFA(atn.getDecisionState(i), i);
      }
      p.setInterpreter(new ParserATNSimulator(p, atn, dfas, new PredictionContextCache()));
    }
    List<String> trace = traceOf(p);
    Recorder recorder = new Recorder(trace);
    lexer.removeErrorListeners();
    lexer.addErrorListener(recorder);
    p.removeErrorListeners();
    p.addErrorListener(recorder);
    Run out = new Run();
    try {
      out.tree = dump(antlrParser.getMethod(start).invoke(p));
    } catch (InvocationTargetException e) {
      out.tree = "thrown " + e.getCause();
    }
    out.trace = new ArrayList<>(trace);
    out.errors = recorder.errors;
    out.first = recorder.first;
    out.firstTrace = recorder.firstTrace;
    return out;
  }

  /** galopRun parses text with galop's parser, recovering from errors. */
  Run galopRun(String text) throws ReflectiveOperationException {
    Object tokens = lex.invoke(null, text);
    Object p = galopParser.getConstructor(tokens.getClass()).newInstance(tokens);
    Run out = new Run();
    try {
      Object recovered = galopParser.getMethod(entry + "WithRecovery").invoke(p);
      out.tree = dump(galopParser.getField("result").get(p));
      for (Object e : (List<?>) mergeErrors.invoke(null, recovered)) {
        out.errors.add(errorOf(e));
      }
    } catch (InvocationTargetException e) {
      out.tree = "thrown " + e.getCause();
    }
    out.trace = new ArrayList<>(traceOf(p));
    return out;
  }

  /**
   * galopFirst parses text with galop's parse&lt;Start&gt;, which stops at the
   * first syntax error: it gives the error (null for none) and the trace
   * then.
   */
  Run galopFirst(String text) throws ReflectiveOperationException {
    Object tokens = lex.invoke(null, text);
    Object p = galopParser.getConstructor(tokens.getClass()).newInstance(tokens);
    Run out = new Run();
    try {
      galopParser.getMethod(entry).invoke(p);
    } catch (InvocationTargetException e) {
      out.first = parseError.isInstance(e.getCause()) ? errorOf(e.getCause()) : "thrown " + e.getCause();
    }
    out.trace = new ArrayList<>(traceOf(p));
    return out;
  }

  private static String errorOf(Object e) throws ReflectiveOperationException {
    Class<?> c = e.getClass();
    return c.getField("line").get(e) + ":" + c.getField("column").get(e) + " " + c.getField("msg").get(e);
  }

  // The fields every context has, which dump writes in its own way or not.
  private static final Set<String> COMMON = new LinkedHashSet<>(
      Arrays.asList("children", "start", "stop", "exception", "parent", "invokingState"));

  // UNNAMED are the fields ANTLR's contexts declare for a set or wildcard
  // with a list label (`ops+=('*'|'/')`), which code cannot name: _tset<n>,
  // where n is the set's index among the grammar's tokens, holding what was
  // matched before it is appended, and s<type> for each literal of the set,
  // never set. galop's contexts do not have them (see docs/DESIGN.md,
  // "Running it (Java)").
  private static final Pattern UNNAMED = Pattern.compile("(_tset|s)[0-9]+");

  private static boolean has(Object o, String method) {
    try {
      o.getClass().getMethod(method);
      return true;
    } catch (NoSuchMethodException e) {
      return false;
    }
  }

  private static Object call(Object o, String method) throws ReflectiveOperationException {
    Method m = o.getClass().getMethod(method);
    m.setAccessible(true);
    return m.invoke(o);
  }

  private static Object field(Object o, String name) throws ReflectiveOperationException {
    return o.getClass().getField(name).get(o);
  }

  private static boolean isToken(Object o) {
    return has(o, "getTokenIndex") && !has(o, "getSymbol");
  }

  private static boolean isContext(Object o) {
    try {
      return o.getClass().getField("invokingState") != null;
    } catch (NoSuchFieldException e) {
      return false;
    }
  }

  private static String token(Object t) throws ReflectiveOperationException {
    return t == null ? "null" : "#" + call(t, "getTokenIndex");
  }

  /** value writes an attribute or label's value: a token as its index and text, a context as its class and start. */
  private static String value(Object v) throws ReflectiveOperationException {
    if (v == null) {
      return "null";
    }
    if (v instanceof List) {
      List<String> parts = new ArrayList<>();
      for (Object o : (List<?>) v) {
        parts.add(value(o));
      }
      return "[" + String.join(",", parts) + "]";
    }
    if (isToken(v)) {
      return "#" + call(v, "getTokenIndex") + Debug.quote((String) call(v, "getText"));
    }
    if (isContext(v)) {
      Object s = field(v, "start");
      return v.getClass().getSimpleName() + "@" + (s == null ? "-" : call(s, "getTokenIndex"));
    }
    return v instanceof String ? Debug.quote((String) v) : String.valueOf(v);
  }

  /**
   * dump writes the tree under t: each context's class, start and stop,
   * invoking state, exception, other fields (attributes and labels, sorted)
   * and children; each terminal's token and whether it is an error node.
   */
  static String dump(Object t) throws ReflectiveOperationException {
    if (t == null) {
      return "null";
    }
    if (has(t, "getSymbol")) {
      Object sym = call(t, "getSymbol");
      String kind = t.getClass().getSimpleName().startsWith("ErrorNode") ? "e" : "t";
      return kind + "#" + call(sym, "getTokenIndex") + Debug.quote((String) call(sym, "getText"));
    }
    TreeMap<String, String> fields = new TreeMap<>();
    for (Field f : t.getClass().getFields()) {
      if (Modifier.isStatic(f.getModifiers()) || COMMON.contains(f.getName()) || UNNAMED.matcher(f.getName()).matches()) {
        continue;
      }
      fields.put(f.getName(), value(f.get(t)));
    }
    StringBuilder b = new StringBuilder(t.getClass().getSimpleName());
    b.append('<').append(token(field(t, "start"))).append(',').append(token(field(t, "stop")));
    b.append(" inv=").append(field(t, "invokingState"));
    Object e = field(t, "exception");
    if (e != null) {
      Object off = call(e, "getOffendingToken");
      b.append(" !").append(e.getClass().getSimpleName()).append(off == null ? "" : token(off));
    }
    fields.forEach((k, v) -> b.append(' ').append(k).append('=').append(v));
    b.append(">(");
    List<?> kids = (List<?>) field(t, "children");
    if (kids != null) {
      for (int i = 0; i < kids.size(); i++) {
        b.append(i > 0 ? " " : "").append(dump(kids.get(i)));
      }
    }
    return b.append(')').toString();
  }

  /** around is a's text around where it first differs from b. */
  static String around(String a, String b) {
    int k = 0;
    while (k < a.length() && k < b.length() && a.charAt(k) == b.charAt(k)) {
      k++;
    }
    return (k > 200 ? "..." : "") + a.substring(Math.max(0, k - 200), Math.min(a.length(), k + 200));
  }

  /**
   * mutants are n programs, each with one token removed, duplicated, swapped
   * with the next one, or with a token of words put before it.
   */
  List<String> mutants(List<String> programs, List<String> words, int n) throws ReflectiveOperationException {
    Random rnd = new Random(1);
    List<String> out = new ArrayList<>();
    while (out.size() < n) {
      String s = programs.get(rnd.nextInt(programs.size()));
      Object ts = lex.invoke(null, s);
      int[] starts = (int[]) field(ts, "starts");
      int[] ends = (int[]) field(ts, "ends");
      int count = starts.length - 1;
      if (count < 1) {
        continue;
      }
      int i = rnd.nextInt(count);
      int a = starts[i];
      int b = ends[i];
      switch (rnd.nextInt(4)) {
        case 0:
          out.add(s.substring(0, a) + s.substring(b));
          break;
        case 1:
          out.add(s.substring(0, b) + " " + s.substring(a, b) + s.substring(b));
          break;
        case 2:
          if (i + 1 < count) {
            int c = starts[i + 1];
            int d = ends[i + 1];
            out.add(s.substring(0, a) + s.substring(c, d) + s.substring(b, c) + s.substring(a, b) + s.substring(d));
          }
          break;
        default:
          out.add(s.substring(0, a) + words.get(rnd.nextInt(words.size())) + " " + s.substring(a));
      }
    }
    return out;
  }

  public static void main(String[] args) throws Exception {
    CodeTest t = new CodeTest(args[0], args[1], args[2]);
    if (!args[3].startsWith("samples:")) {
      throw new IllegalArgumentException("unknown programs " + args[3]);
    }
    List<String> programs = Inputs.samples(args[3].substring("samples:".length()));
    int count = args.length > 4 ? Integer.parseInt(args[4]) : 3000;
    Set<String> words = new LinkedHashSet<>();
    for (String s : programs) {
      Object ts = t.lex.invoke(null, s);
      int[] starts = (int[]) field(ts, "starts");
      int[] ends = (int[]) field(ts, "ends");
      for (int i = 0; i + 1 < starts.length; i++) {
        words.add(s.substring(starts[i], ends[i]));
      }
    }
    List<String[]> inputs = new ArrayList<>();
    for (int i = 0; i < programs.size(); i++) {
      inputs.add(new String[] {"program " + (i + 1), programs.get(i)});
    }
    List<String> mutants = t.mutants(programs, new ArrayList<>(words), count);
    for (int i = 0; i < mutants.size(); i++) {
      inputs.add(new String[] {"mutant " + i, mutants.get(i)});
    }

    List<String> problems = new ArrayList<>();
    int valid = 0;
    int invalid = 0;
    int traced = 0;
    for (String[] in : inputs) {
      String brief = in[0] + " " + Debug.quote(Debug.cut(in[1], 80));
      String text = in[1];
      Run want = t.antlrRun(text, true);
      Run kept = t.antlrRun(text, false);
      if (!kept.trace.equals(want.trace) || !kept.tree.equals(want.tree)) {
        problems.add(brief + ": ANTLR's parser differs with the DFAs it kept (trace " + Debug.cut(kept.trace.toString(), 300) + ")");
        continue;
      }
      traced += want.trace.size();
      if (want.errors.isEmpty()) {
        valid++;
      } else {
        invalid++;
      }
      Run got = t.galopRun(text);
      if (!got.trace.equals(want.trace)) {
        problems.add(brief + ": different traces:\n  ANTLR " + want.trace + "\n  galop " + got.trace);
      } else if (!got.tree.equals(want.tree)) {
        problems.add(brief + ": different trees:\n  ANTLR " + around(want.tree, got.tree) + "\n  galop " + around(got.tree, want.tree));
      } else if (!got.errors.equals(want.errors)) {
        problems.add(brief + ": different errors:\n  ANTLR " + want.errors + "\n  galop " + got.errors);
      }
      Run first = t.galopFirst(text);
      List<String> wantTrace = want.first == null ? want.trace : want.trace.subList(0, want.firstTrace);
      if (first.first == null ? want.first != null : !first.first.equals(want.first)) {
        problems.add(brief + ": different first errors:\n  ANTLR " + want.first + "\n  galop " + first.first);
      } else if (!first.trace.equals(wantTrace)) {
        problems.add(brief + ": different traces up to the first error:\n  ANTLR " + wantTrace + "\n  galop " + first.trace);
      }
    }
    System.out.printf("%d inputs (%d without errors, %d with), %d trace lines, %d problems%n",
        inputs.size(), valid, invalid, traced, problems.size());
    for (String p : problems.subList(0, Math.min(10, problems.size()))) {
      System.out.println(p);
    }
    if (problems.size() > 10) {
      System.out.println("... " + problems.size() + " in all");
    }
    System.exit(problems.isEmpty() && valid > 0 ? 0 : 1);
  }
}
