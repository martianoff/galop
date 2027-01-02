package galopdiff;

import java.io.IOException;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.management.ManagementFactory;
import java.lang.reflect.Method;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import org.antlr.v4.runtime.BailErrorStrategy;
import org.antlr.v4.runtime.BaseErrorListener;
import org.antlr.v4.runtime.CharStream;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;
import org.antlr.v4.runtime.DefaultErrorStrategy;
import org.antlr.v4.runtime.Lexer;
import org.antlr.v4.runtime.Parser;
import org.antlr.v4.runtime.ParserRuleContext;
import org.antlr.v4.runtime.RecognitionException;
import org.antlr.v4.runtime.Recognizer;
import org.antlr.v4.runtime.Token;
import org.antlr.v4.runtime.TokenStream;
import org.antlr.v4.runtime.atn.PredictionMode;
import org.antlr.v4.runtime.misc.ParseCancellationException;
import org.antlr.v4.runtime.tree.ErrorNode;
import org.antlr.v4.runtime.tree.ParseTreeListener;
import org.antlr.v4.runtime.tree.TerminalNode;

/**
 * PerfGate is the Java performance gate: it measures galop's native Java
 * lexers and parsers against ANTLR's Java lexers and parsers and has
 * perfjudge judge the numbers
 * against differential/perf/java_baseline.json, with the rules of the other
 * gates (see docs/FUZZ_AND_PERF.md).
 *
 * <p>Usage: PerfGate --judge=&lt;perfjudge&gt; --baseline=&lt;file&gt;
 * [--json=&lt;file&gt;] [--update=&lt;path&gt;] [--enforce=true]
 * [--caches=&lt;name&gt;,...] [--rounds=N] &lt;workload&gt;..., each workload four arguments: &lt;name&gt;
 * &lt;ANTLR lexer class&gt; &lt;galop lexer class&gt; &lt;inputs&gt;, the
 * classes of a parsing workload a prefix and a rule instead
 * (antlrgen.FilterQuery#query: its Lexer and Parser classes), the
 * inputs "json:&lt;rloc&gt;" (a JSON array of strings), "join:&lt;bytes&gt;:&lt;n&gt;:&lt;rloc&gt;"
 * (n inputs of about that many bytes joined from them; see Inputs.join),
 * "nth:&lt;n&gt;:&lt;rloc&gt;" (every nth file of a corpus manifest) or
 * "mutants:&lt;n&gt;:&lt;inputs&gt;" (n inputs with syntax errors made from
 * those inputs; see mutants). A rule ending in "+listener" (document+listener)
 * parses with a parse listener on the parser (Counter), ANTLR's and the antlr
 * flavor's alike.
 *
 * <p>ANTLR's lexer runs at its fastest: its nextToken loop with no error
 * listener, its DFA cache shared by every lexer of the process as ANTLR
 * shares it. galop's runs lex; galop's antlr-flavor lexer, a subclass of
 * ANTLR's Lexer, runs as ANTLR's does, and must give ANTLR's lexer's tokens
 * on every input before it is timed. A parsing workload lexes and parses: ANTLR's
 * parser at its fastest (SLL prediction with BailErrorStrategy, then LL
 * where that fails), with no error listener and its DFAs shared as ANTLR
 * shares them, against galop's parse&lt;Rule&gt; over lex's tokens; ANTLR's
 * parser in its default LL mode is timed warm too, reported, not judged
 * ("antlr-ll-ms"). It keeps the inputs both parse without an error. A
 * parsing workload of mutants parses inputs with syntax errors, recovering:
 * ANTLR's parser at its fastest there, SLL prediction with its default error
 * strategy, which recovers and reports every error, against galop's
 * parse&lt;Rule&gt;WithRecovery with the lexer's errors merged in
 * (mergeErrors); it keeps the inputs both find a syntax error in.
 *
 * <p>A galop class "flavor:&lt;prefix&gt;#&lt;rule&gt;" is galop's antlr
 * flavor (prefix + Lexer and Parser: antlrflavor.FilterQueryGalop#query),
 * which runs as ANTLR's classes do, in place of them; its numbers are
 * "antlrflavor" where the native flavor's are "native".
 *
 * <ul>
 *   <li>Ratio "&lt;name&gt;/w1/warm/native-vs-antlr": galop's warm time over
 *       ANTLR's in the same round, the median over rounds, after a second of
 *       passes for the JIT; a sample lasts at least 50 ms. A workload whose
 *       ratio is worse than the baseline is timed again, and judged on the
 *       better of the two.
 *   <li>Ratio "&lt;name&gt;/w1/cold/native-vs-antlr": one pass in a fresh JVM
 *       (class loading, ANTLR's ATN deserialization and galop's table
 *       decoding, the interpreter and the JIT's first tiers included), galop
 *       over ANTLR: seven pairs of JVMs, ANTLR's then galop's, and the median
 *       of each pair's ratio. A workload whose cold ratio is worse than the
 *       baseline is timed again, and judged on the better of the two.
 *   <li>An antlr-flavor lexer's warm ratio is the median of the warm ratios
 *       of five fresh JVMs, each timing ANTLR's lexer and galop's in
 *       alternating rounds as above: how fast its scan runs depends on how
 *       the JIT compiles it, which differs from one JVM to the next.
 *   <li>Counter "native/&lt;name&gt;/bytes-per-pass": the bytes galop's lexer
 *       (or lexer and parser) allocates in one warm pass, the median of seven (the JVM's
 *       per-thread allocation counter). It does not depend on the machine's
 *       speed or load.
 *   <li>For the native parsing workloads --caches names (comma-separated),
 *       counters "native/&lt;name&gt;/sll-states", "sll-contexts",
 *       "full-context-states", "full-context-contexts",
 *       "full-context-resets" and "cache-resets": what the parser's prediction
 *       caches hold after one pass in a fresh JVM, and how often the
 *       full-context automata were emptied, and all caches replaced (see
 *       Caches).
 * </ul>
 */
public final class PerfGate {
  private PerfGate() {}

  private static final double SAMPLE_MS = 50;
  private static final int ALLOC_SAMPLES = 7;
  private static final int COLD_RUNS = 7;
  private static final int WARM_JVMS = 5;

  /**
   * Counter is the parse listener of a "+listener" rule: it counts the
   * rules entered and the tokens matched, and tracks the depth, as
   * graphql-java's limits listener does.
   */
  static final class Counter implements ParseTreeListener {
    int rules;
    int tokens;
    int depth;
    int maxDepth;

    @Override
    public void visitTerminal(TerminalNode node) {
      tokens++;
    }

    @Override
    public void visitErrorNode(ErrorNode node) {}

    @Override
    public void enterEveryRule(ParserRuleContext ctx) {
      rules++;
      depth++;
      maxDepth = Math.max(maxDepth, depth);
    }

    @Override
    public void exitEveryRule(ParserRuleContext ctx) {
      depth--;
    }
  }

  /** ruleOf is the rule of a workload's rule spec, without "+listener". */
  static String ruleOf(String rule) {
    return rule.endsWith("+listener") ? rule.substring(0, rule.length() - "+listener".length()) : rule;
  }

  /** Engine lexes one input; it returns the number of tokens, to keep the work live. */
  interface Engine {
    int run(String text) throws Throwable;
  }

  static Engine antlr(String className) throws ReflectiveOperationException {
    MethodHandle make = MethodHandles.publicLookup()
        .findConstructor(Class.forName(className), MethodType.methodType(void.class, CharStream.class))
        .asType(MethodType.methodType(Lexer.class, CharStream.class));
    return (text) -> {
      Lexer lexer = (Lexer) make.invokeExact((CharStream) CharStreams.fromString(text));
      lexer.removeErrorListeners();
      int n = 0;
      while (lexer.nextToken().getType() != Token.EOF) {
        n++;
      }
      return n;
    };
  }

  /**
   * antlrParse lexes and parses with ANTLR's classes prefix + Lexer and
   * Parser; it returns the tree's last token. With sll it parses as ANTLR
   * parses at its fastest, in two stages: SLL prediction with
   * BailErrorStrategy, and LL with the default error strategy where that
   * fails; without, in its default LL mode.
   */
  static Engine antlrParse(String prefix, String rule, boolean sll) throws ReflectiveOperationException {
    MethodHandle lexer = MethodHandles.publicLookup()
        .findConstructor(Class.forName(prefix + "Lexer"), MethodType.methodType(void.class, CharStream.class))
        .asType(MethodType.methodType(Lexer.class, CharStream.class));
    Class<?> pc = Class.forName(prefix + "Parser");
    MethodHandle parser = MethodHandles.publicLookup()
        .findConstructor(pc, MethodType.methodType(void.class, TokenStream.class))
        .asType(MethodType.methodType(Parser.class, TokenStream.class));
    MethodHandle parse = MethodHandles.publicLookup().unreflect(pc.getMethod(ruleOf(rule)))
        .asType(MethodType.methodType(ParserRuleContext.class, Parser.class));
    boolean listen = !ruleOf(rule).equals(rule);
    return (text) -> {
      Lexer l = (Lexer) lexer.invokeExact((CharStream) CharStreams.fromString(text));
      l.removeErrorListeners();
      CommonTokenStream tokens = new CommonTokenStream(l);
      Parser p = (Parser) parser.invokeExact((TokenStream) tokens);
      p.removeErrorListeners();
      if (listen) {
        p.addParseListener(new Counter());
      }
      ParserRuleContext tree;
      if (sll) {
        p.getInterpreter().setPredictionMode(PredictionMode.SLL);
        p.setErrorHandler(new BailErrorStrategy());
        try {
          tree = (ParserRuleContext) parse.invokeExact(p);
        } catch (ParseCancellationException e) {
          tokens.seek(0);
          p.reset();
          p.getInterpreter().setPredictionMode(PredictionMode.LL);
          p.setErrorHandler(new DefaultErrorStrategy());
          tree = (ParserRuleContext) parse.invokeExact(p);
        }
      } else {
        tree = (ParserRuleContext) parse.invokeExact(p);
      }
      return tree.getStop() == null ? 0 : tree.getStop().getTokenIndex();
    };
  }

  /** galopParse lexes and parses with galop's classes prefix + Lexer and Parser; it returns the tree's last token. */
  static Engine galopParse(String prefix, String rule) throws ReflectiveOperationException {
    Class<?> lc = Class.forName(prefix + "Lexer");
    Class<?> tokens = Class.forName(prefix + "Lexer$Tokens");
    Class<?> pc = Class.forName(prefix + "Parser");
    MethodHandle lex = MethodHandles.publicLookup()
        .findStatic(lc, "lex", MethodType.methodType(tokens, String.class));
    Method entry = pc.getMethod("parse" + Character.toUpperCase(rule.charAt(0)) + rule.substring(1), tokens);
    MethodHandle parse = MethodHandles.publicLookup().unreflect(entry)
        .asType(MethodType.methodType(Object.class, tokens));
    MethodHandle stop = MethodHandles.publicLookup()
        .findVirtual(Class.forName(prefix + "Parser$Node"), "stop", MethodType.methodType(int.class))
        .asType(MethodType.methodType(int.class, Object.class));
    MethodHandle run = MethodHandles.filterReturnValue(MethodHandles.filterReturnValue(lex, parse), stop);
    return (text) -> (int) run.invokeExact(text);
  }

  /**
   * antlrRecover lexes and parses with ANTLR's classes prefix + Lexer and
   * Parser in SLL mode with the default error strategy, which recovers from
   * syntax errors; it returns the number of syntax errors.
   */
  static Engine antlrRecover(String prefix, String rule) throws ReflectiveOperationException {
    MethodHandle lexer = MethodHandles.publicLookup()
        .findConstructor(Class.forName(prefix + "Lexer"), MethodType.methodType(void.class, CharStream.class))
        .asType(MethodType.methodType(Lexer.class, CharStream.class));
    Class<?> pc = Class.forName(prefix + "Parser");
    MethodHandle parser = MethodHandles.publicLookup()
        .findConstructor(pc, MethodType.methodType(void.class, TokenStream.class))
        .asType(MethodType.methodType(Parser.class, TokenStream.class));
    MethodHandle parse = MethodHandles.publicLookup().unreflect(pc.getMethod(ruleOf(rule)))
        .asType(MethodType.methodType(ParserRuleContext.class, Parser.class));
    return (text) -> {
      Lexer l = (Lexer) lexer.invokeExact((CharStream) CharStreams.fromString(text));
      l.removeErrorListeners();
      Parser p = (Parser) parser.invokeExact((TokenStream) new CommonTokenStream(l));
      p.removeErrorListeners();
      p.getInterpreter().setPredictionMode(PredictionMode.SLL);
      ParserRuleContext tree = (ParserRuleContext) parse.invokeExact(p);
      return p.getNumberOfSyntaxErrors() + (tree.getStop() == null ? 0 : 1);
    };
  }

  /**
   * galopRecover lexes and parses with galop's classes prefix + Lexer and
   * Parser, recovering (parse&lt;Rule&gt;WithRecovery), and merges the
   * lexer's errors in; it returns the number of errors.
   */
  static Engine galopRecover(String prefix, String rule) throws ReflectiveOperationException {
    Class<?> lc = Class.forName(prefix + "Lexer");
    Class<?> tokens = Class.forName(prefix + "Lexer$Tokens");
    Class<?> pc = Class.forName(prefix + "Parser");
    Class<?> recovered = Class.forName(prefix + "Parser$Recovered");
    MethodHandle lex = MethodHandles.publicLookup()
        .findStatic(lc, "lex", MethodType.methodType(tokens, String.class));
    Method entry = pc.getMethod("parse" + Character.toUpperCase(rule.charAt(0)) + rule.substring(1) + "WithRecovery", tokens);
    MethodHandle parse = MethodHandles.publicLookup().unreflect(entry);
    MethodHandle merge = MethodHandles.publicLookup().unreflect(pc.getMethod("mergeErrors", recovered));
    MethodHandle size = MethodHandles.publicLookup().findVirtual(List.class, "size", MethodType.methodType(int.class));
    MethodHandle run = MethodHandles.filterReturnValue(
        MethodHandles.filterReturnValue(MethodHandles.filterReturnValue(lex, parse), merge), size);
    return (text) -> (int) run.invokeExact(text);
  }

  /**
   * hasSyntaxErrors says whether ANTLR's parser prefix + Parser finds a
   * syntax error parsing text as rule, and galop's parser galopPrefix +
   * Parser too (unless galopPrefix is null).
   */
  static boolean hasSyntaxErrors(String prefix, String galopPrefix, String rule, String text) throws Throwable {
    Lexer l = (Lexer) Class.forName(prefix + "Lexer").getConstructor(CharStream.class).newInstance(CharStreams.fromString(text));
    l.removeErrorListeners();
    Parser p = (Parser) Class.forName(prefix + "Parser").getConstructor(TokenStream.class).newInstance(new CommonTokenStream(l));
    p.removeErrorListeners();
    p.getClass().getMethod(ruleOf(rule)).invoke(p);
    if (p.getNumberOfSyntaxErrors() == 0) {
      return false;
    }
    if (galopPrefix == null) {
      return true;
    }
    try {
      galopParse(galopPrefix, rule).run(text);
      return false;
    } catch (RuntimeException e) {
      return true;
    }
  }

  /**
   * parsesCleanly says whether ANTLR's parser prefix + Parser parses text as
   * rule without a syntax error, its lexer without a token recognition
   * error, and galop's parser galopPrefix + Parser too (unless galopPrefix
   * is null).
   */
  static boolean parsesCleanly(String prefix, String galopPrefix, String rule, String text) throws Throwable {
    int[] errors = {0};
    BaseErrorListener count = new BaseErrorListener() {
      @Override
      public void syntaxError(Recognizer<?, ?> r, Object symbol, int line, int column, String msg, RecognitionException e) {
        errors[0]++;
      }
    };
    Lexer l = (Lexer) Class.forName(prefix + "Lexer").getConstructor(CharStream.class).newInstance(CharStreams.fromString(text));
    l.removeErrorListeners();
    l.addErrorListener(count);
    Parser p = (Parser) Class.forName(prefix + "Parser").getConstructor(TokenStream.class).newInstance(new CommonTokenStream(l));
    p.removeErrorListeners();
    p.addErrorListener(count);
    p.getClass().getMethod(ruleOf(rule)).invoke(p);
    if (errors[0] > 0) {
      return false;
    }
    if (galopPrefix == null) {
      return true;
    }
    try {
      galopParse(galopPrefix, rule).run(text);
      return true;
    } catch (RuntimeException e) {
      return false;
    }
  }

  /**
   * engine is the engine of class spec: a lexer class, or prefix#rule for a
   * parser. A galop lexer class that extends ANTLR's Lexer, the antlr
   * flavor's, runs as ANTLR's.
   */
  static Engine engine(String kind, String spec) throws ReflectiveOperationException {
    int hash = spec.indexOf('#');
    if (hash < 0) {
      return kind.equals("antlr") || isLexer(spec) ? antlr(spec) : galop(spec);
    }
    String prefix = spec.substring(0, hash);
    String rule = spec.substring(hash + 1);
    switch (kind) {
      case "antlr":
        return antlrParse(prefix, rule, true);
      case "antlr-ll":
        return antlrParse(prefix, rule, false);
      case "antlr-recover":
        return antlrRecover(prefix, rule);
      case "native-recover":
        return galopRecover(prefix, rule);
      case "antlrflavor":
        // galop's antlr flavor stands in for ANTLR's classes, and runs as
        // they do.
        return antlrParse(prefix, rule, true);
      case "antlrflavor-recover":
        return antlrRecover(prefix, rule);
      default:
        return galopParse(prefix, rule);
    }
  }

  /** isLexer says whether spec names a subclass of ANTLR's Lexer. */
  static boolean isLexer(String spec) throws ReflectiveOperationException {
    return spec.indexOf('#') < 0 && Lexer.class.isAssignableFrom(Class.forName(spec));
  }

  /** tokens is the tokens ANTLR's Lexer subclass className makes of text: type, channel, start, stop. */
  static List<String> tokens(String className, String text) throws ReflectiveOperationException {
    Lexer lexer = (Lexer) Class.forName(className).getConstructor(CharStream.class).newInstance(CharStreams.fromString(text));
    lexer.removeErrorListeners();
    List<String> out = new ArrayList<>();
    for (Token t = lexer.nextToken(); ; t = lexer.nextToken()) {
      out.add(t.getType() + "/" + t.getChannel() + "/" + t.getStartIndex() + "/" + t.getStopIndex());
      if (t.getType() == Token.EOF) {
        return out;
      }
    }
  }

  static Engine galop(String className) throws ReflectiveOperationException {
    Class<?> c = Class.forName(className);
    Class<?> tokens = Class.forName(className + "$Tokens");
    MethodHandle lex = MethodHandles.publicLookup()
        .findStatic(c, "lex", MethodType.methodType(tokens, String.class))
        .asType(MethodType.methodType(Object.class, String.class));
    MethodHandle length = MethodHandles.publicLookup()
        .findVirtual(tokens, "length", MethodType.methodType(int.class))
        .asType(MethodType.methodType(int.class, Object.class));
    return (text) -> (int) length.invokeExact((Object) lex.invokeExact(text));
  }

  static int pass(Engine e, List<String> texts) throws Throwable {
    int n = 0;
    for (String t : texts) {
      n += e.run(t);
    }
    return n;
  }

  static double median(List<Double> xs) {
    double[] s = xs.stream().mapToDouble(Double::doubleValue).sorted().toArray();
    int m = s.length / 2;
    return s.length % 2 == 1 ? s[m] : (s[m - 1] + s[m]) / 2;
  }

  static int sink;

  /** warm times one pass of each engine, one sample per round, after a second of passes. */
  static Map<String, List<Double>> warm(Map<String, Engine> engines, List<String> texts, int rounds) throws Throwable {
    Map<String, Integer> reps = new LinkedHashMap<>();
    for (Map.Entry<String, Engine> e : engines.entrySet()) {
      long until = System.nanoTime() + 1_000_000_000L;
      int passes = 0;
      while (System.nanoTime() < until || passes < 3) {
        sink += pass(e.getValue(), texts);
        passes++;
      }
      long t0 = System.nanoTime();
      sink += pass(e.getValue(), texts);
      double ms = (System.nanoTime() - t0) / 1e6;
      reps.put(e.getKey(), (int) Math.max(1, Math.ceil(SAMPLE_MS / Math.max(ms, 1e-6))));
    }
    Map<String, List<Double>> out = new LinkedHashMap<>();
    for (String n : engines.keySet()) {
      out.put(n, new ArrayList<>());
    }
    for (int r = 0; r < rounds; r++) {
      for (Map.Entry<String, Engine> e : engines.entrySet()) {
        int k = reps.get(e.getKey());
        long t0 = System.nanoTime();
        for (int i = 0; i < k; i++) {
          sink += pass(e.getValue(), texts);
        }
        out.get(e.getKey()).add((System.nanoTime() - t0) / 1e6 / k);
      }
    }
    return out;
  }

  /** measureWarm adds galop's warm ratio, named for its flavor (native or antlrflavor), and the times. */
  static void measureWarm(String name, String label, Map<String, Engine> engines, List<String> texts, int rounds,
      Map<String, Double> ratios, Map<String, Double> info) throws Throwable {
    Map<String, List<Double>> t = warm(engines, texts, rounds);
    List<Double> rs = new ArrayList<>();
    for (int k = 0; k < rounds; k++) {
      rs.add(t.get(label).get(k) / t.get("antlr").get(k));
    }
    ratios.put(name + "/w1/warm/" + label + "-vs-antlr", median(rs));
    for (Map.Entry<String, List<Double>> e : t.entrySet()) {
      info.put(name + "/w1/warm/" + e.getKey() + "-ms", median(e.getValue()));
    }
  }

  /**
   * measureWarmJvms is measureWarm in WARM_JVMS fresh JVMs (see warmMain): the
   * ratio is the median of theirs, and the times are the medians of theirs.
   */
  static void measureWarmJvms(String name, String label, String antlrKind, String antlrClass, String galopKind,
      String galopClass, Path samples, int rounds, Map<String, Double> ratios, Map<String, Double> info)
      throws IOException, InterruptedException {
    List<Double> rs = new ArrayList<>();
    List<Double> antlrMs = new ArrayList<>();
    List<Double> galopMs = new ArrayList<>();
    for (int k = 0; k < WARM_JVMS; k++) {
      String[] out = child("--warm", antlrKind, antlrClass, galopKind, galopClass, Integer.toString(rounds),
          samples.toString()).split(" ");
      rs.add(Double.parseDouble(out[0]));
      antlrMs.add(Double.parseDouble(out[1]));
      galopMs.add(Double.parseDouble(out[2]));
    }
    ratios.put(name + "/w1/warm/" + label + "-vs-antlr", median(rs));
    info.put(name + "/w1/warm/antlr-ms", median(antlrMs));
    info.put(name + "/w1/warm/" + label + "-ms", median(galopMs));
  }

  /**
   * warmMain runs in a fresh JVM: it times ANTLR's engine and galop's warm on
   * the inputs (galop-sample's format), as measureWarm does, and prints the
   * ratio and the two times.
   */
  static void warmMain(String antlrKind, String antlrClass, String galopKind, String galopClass, int rounds,
      String inputs) throws Throwable {
    Map<String, Engine> engines = new LinkedHashMap<>();
    engines.put("antlr", engine(antlrKind, antlrClass));
    engines.put("galop", engine(galopKind, galopClass));
    Map<String, Double> ratios = new LinkedHashMap<>();
    Map<String, Double> info = new LinkedHashMap<>();
    measureWarm("w", "galop", engines, readSamples(Path.of(inputs)), rounds, ratios, info);
    System.out.println(ratios.get("w/w1/warm/galop-vs-antlr") + " " + info.get("w/w1/warm/antlr-ms") + " "
        + info.get("w/w1/warm/galop-ms"));
  }

  static long allocated(Engine e, List<String> texts) throws Throwable {
    com.sun.management.ThreadMXBean mx = (com.sun.management.ThreadMXBean) ManagementFactory.getThreadMXBean();
    long id = Thread.currentThread().getId();
    long before = mx.getThreadAllocatedBytes(id);
    sink += pass(e, texts);
    return mx.getThreadAllocatedBytes(id) - before;
  }

  /** cold is the milliseconds one pass takes in a fresh JVM: see coldMain. */
  static double cold(String engine, String className, Path inputs) throws IOException, InterruptedException {
    return Double.parseDouble(child("--cold", engine, className, inputs.toString()));
  }

  /** child runs PerfGate's main with args in a fresh JVM and returns what it prints. */
  static String child(String... args) throws IOException, InterruptedException {
    String java = Path.of(System.getProperty("java.home"), "bin", "java").toString();
    List<String> cmd = new ArrayList<>(Arrays.asList(java, "-Xms1g", "-Xmx1g", "-cp",
        System.getProperty("java.class.path"), PerfGate.class.getName()));
    cmd.addAll(Arrays.asList(args));
    Process p = new ProcessBuilder(cmd).redirectError(ProcessBuilder.Redirect.INHERIT).start();
    String out = new String(p.getInputStream().readAllBytes(), StandardCharsets.UTF_8).trim();
    if (p.waitFor() != 0) {
      throw new IllegalStateException("the " + args[0] + " run of " + String.join(" ", args) + " failed");
    }
    return out;
  }

  /**
   * coldMain runs in a fresh JVM: it reads the inputs (galop-sample's format),
   * then times the first pass of one engine, its classes' loading included,
   * and prints the milliseconds.
   */
  static void coldMain(String engine, String className, String inputs) throws Throwable {
    List<String> texts = readSamples(Path.of(inputs));
    long t0 = System.nanoTime();
    Engine e = engine(engine, className);
    sink += pass(e, texts);
    System.out.println((System.nanoTime() - t0) / 1e6);
  }

  /**
   * cachesMain runs in a fresh JVM: it parses the inputs once with galop's
   * native parser className (prefix#rule), and prints what its prediction
   * caches hold, a name and a number a line.
   */
  static void cachesMain(String className, String inputs) throws Throwable {
    sink += pass(engine("native", className), readSamples(Path.of(inputs)));
    Caches c = Caches.of(Class.forName(className.substring(0, className.indexOf('#')) + "Parser"));
    System.out.println("sll-states " + c.sllStates);
    System.out.println("sll-contexts " + c.sllContexts);
    System.out.println("full-context-states " + c.fullStates);
    System.out.println("full-context-contexts " + c.fullContexts);
    System.out.println("full-context-resets " + c.fullResets);
    System.out.println("cache-resets " + c.resets);
  }

  /** readSamples reads the inputs writeSamples wrote. */
  static List<String> readSamples(Path inputs) throws IOException {
    List<String> texts = new ArrayList<>();
    byte[] data = Files.readAllBytes(inputs);
    int i = 0;
    while (i < data.length) {
      int j = i;
      while (data[j] != '\n') {
        j++;
      }
      int n = Integer.parseInt(new String(data, i, j - i, StandardCharsets.US_ASCII));
      texts.add(new String(data, j + 1, n, StandardCharsets.UTF_8));
      i = j + 1 + n + 1;
    }
    return texts;
  }

  static Path writeSamples(List<String> texts) throws IOException {
    Path f = Files.createTempFile("perfgate-java-", ".txt");
    f.toFile().deleteOnExit();
    StringBuilder b = new StringBuilder();
    for (String t : texts) {
      b.append(t.getBytes(StandardCharsets.UTF_8).length).append('\n').append(t).append('\n');
    }
    Files.write(f, b.toString().getBytes(StandardCharsets.UTF_8));
    return f;
  }

  /**
   * mutants is count inputs made from texts, in turn, each with one to three
   * edits at places a fixed seed picks: a punctuation character or a space
   * inserted, a character removed, or two swapped. Most have a syntax error.
   * They are the TypeScript gate's mutants (differential/typescript/engines.mjs).
   */
  static List<String> mutants(List<String> texts, int count) {
    int[] seed = {1};
    java.util.function.IntUnaryOperator next = (n) -> {
      // xorshift32
      seed[0] ^= seed[0] << 13;
      seed[0] ^= seed[0] >>> 17;
      seed[0] ^= seed[0] << 5;
      return (int) (Integer.toUnsignedLong(seed[0]) % n);
    };
    int[] alphabet = "(){}[];,.=+:\" \n".codePoints().toArray();
    List<String> out = new ArrayList<>();
    for (int k = 0; k < count; k++) {
      List<Integer> s = new ArrayList<>();
      texts.get(k % texts.size()).codePoints().forEach(s::add);
      for (int n = 1 + next.applyAsInt(3); n > 0; n--) {
        int i = next.applyAsInt(s.size() + 1);
        switch (next.applyAsInt(3)) {
          case 0:
            s.add(i, alphabet[next.applyAsInt(alphabet.length)]);
            break;
          case 1:
            if (i < s.size()) {
              s.remove(i);
            }
            break;
          default:
            if (i + 1 < s.size()) {
              s.set(i, s.set(i + 1, s.get(i)));
            }
        }
      }
      StringBuilder b = new StringBuilder();
      s.forEach(b::appendCodePoint);
      out.add(b.toString());
    }
    return out;
  }

  static List<String> inputsOf(String spec) {
    String[] parts = spec.split(":", 2);
    switch (parts[0]) {
      case "mutants": {
        String[] rest = parts[1].split(":", 2);
        return mutants(inputsOf(rest[1]), Integer.parseInt(rest[0]));
      }
      case "json":
        return Inputs.json(parts[1]);
      case "join": {
        String[] rest = parts[1].split(":", 3);
        return Inputs.join(Inputs.json(rest[2]), Integer.parseInt(rest[0]), Integer.parseInt(rest[1]));
      }
      case "nth": {
        String[] rest = parts[1].split(":", 2);
        int every = Integer.parseInt(rest[0]);
        List<String[]> files = Inputs.manifest(rest[1]);
        List<String> out = new ArrayList<>();
        for (int i = 0; i < files.size(); i += every) {
          out.add(files.get(i)[1]);
        }
        return out;
      }
      default:
        throw new IllegalArgumentException("unknown inputs " + spec);
    }
  }

  static String json(Map<String, ? extends Number> m) {
    List<String> keys = new ArrayList<>(m.keySet());
    keys.sort(null);
    StringBuilder b = new StringBuilder("{");
    for (int i = 0; i < keys.size(); i++) {
      Number v = m.get(keys.get(i));
      b.append(i == 0 ? "\n    " : ",\n    ").append('"').append(keys.get(i)).append("\": ")
          .append(v instanceof Double ? String.format(Locale.ROOT, "%.4f", v.doubleValue()) : v.toString());
    }
    return b.append(keys.isEmpty() ? "}" : "\n  }").toString();
  }

  public static void main(String[] args) throws Throwable {
    if (args.length > 0 && args[0].equals("--cold")) {
      coldMain(args[1], args[2], args[3]);
      return;
    }
    if (args.length > 0 && args[0].equals("--caches")) {
      cachesMain(args[1], args[2]);
      return;
    }
    if (args.length > 0 && args[0].equals("--warm")) {
      warmMain(args[1], args[2], args[3], args[4], Integer.parseInt(args[5]), args[6]);
      return;
    }
    Map<String, String> flags = new LinkedHashMap<>();
    List<String> workloads = new ArrayList<>();
    for (String a : args) {
      if (a.startsWith("--") && a.contains("=")) {
        flags.put(a.substring(2, a.indexOf('=')), a.substring(a.indexOf('=') + 1));
      } else {
        workloads.add(a);
      }
    }
    int rounds = Integer.parseInt(flags.getOrDefault("rounds", "7"));
    List<String> caches = Arrays.asList(flags.getOrDefault("caches", "").split(","));
    String baseline = Inputs.text(flags.get("baseline"));
    Map<String, Long> counters = new LinkedHashMap<>();
    Map<String, Double> ratios = new LinkedHashMap<>();
    Map<String, Double> info = new LinkedHashMap<>();

    for (int i = 0; i + 4 <= workloads.size(); i += 4) {
      String name = workloads.get(i);
      String antlrClass = workloads.get(i + 1);
      String galopClass = workloads.get(i + 2);
      // A galop class "flavor:<prefix>#rule" is the antlr flavor's lexer and
      // parser, prefix + Lexer and Parser; a lexer class that extends ANTLR's
      // Lexer is the antlr flavor's lexer.
      boolean flavorParser = galopClass.startsWith("flavor:");
      galopClass = galopClass.substring(galopClass.indexOf(':') + 1);
      boolean flavorLexer = isLexer(galopClass);
      String label = flavorParser || flavorLexer ? "antlrflavor" : "native";
      List<String> texts = inputsOf(workloads.get(i + 3));
      boolean recovering = workloads.get(i + 3).startsWith("mutants:");
      // A parsing workload keeps the inputs both parse without an error, or,
      // recovering, those both find a syntax error in.
      if (antlrClass.contains("#")) {
        String rule = antlrClass.substring(antlrClass.indexOf('#') + 1);
        String antlrPrefix = antlrClass.substring(0, antlrClass.indexOf('#'));
        String galopPrefix = label.equals("native") ? galopClass.substring(0, galopClass.indexOf('#')) : null;
        List<String> kept = new ArrayList<>();
        for (String t : texts) {
          if (recovering ? hasSyntaxErrors(antlrPrefix, galopPrefix, rule, t) : parsesCleanly(antlrPrefix, galopPrefix, rule, t)) {
            kept.add(t);
          }
        }
        texts = kept;
      }
      // An antlr-flavor lexer must make ANTLR's lexer's tokens.
      if (flavorLexer) {
        for (String t : texts) {
          if (!tokens(galopClass, t).equals(tokens(antlrClass, t))) {
            throw new IllegalStateException(galopClass + " and " + antlrClass + " lex differently: " + t);
          }
        }
      }
      String antlrKind = recovering ? "antlr-recover" : "antlr";
      String galopKind = recovering ? label + "-recover" : label;
      Map<String, Engine> engines = new LinkedHashMap<>();
      engines.put("antlr", engine(antlrKind, antlrClass));
      engines.put(label, engine(galopKind, galopClass));
      if (antlrClass.contains("#") && !recovering) {
        // ANTLR's parser as it runs by default, for the record.
        engines.put("antlr-ll", engine("antlr-ll", antlrClass));
      }
      counters.put(label + "/" + name + "/files", (long) texts.size());

      // The cold runs first, while this JVM is idle.
      Path samples = writeSamples(texts);
      String coldKey = name + "/w1/cold/" + label + "-vs-antlr";
      measureCold(name, label, antlrKind, antlrClass, galopKind, galopClass, samples, ratios, info);
      if (ratios.get(coldKey) > baselineRatio(baseline, coldKey)) {
        Map<String, Double> again = new LinkedHashMap<>();
        measureCold(name, label, antlrKind, antlrClass, galopKind, galopClass, samples, again, new LinkedHashMap<>());
        ratios.put(coldKey, Math.min(ratios.get(coldKey), again.get(coldKey)));
        info.put(name + "/cold-timed-again", 1.0);
      }

      if (flavorLexer) {
        measureWarmJvms(name, label, antlrKind, antlrClass, galopKind, galopClass, samples, rounds, ratios, info);
      } else {
        measureWarm(name, label, engines, texts, rounds, ratios, info);
      }
      String key = name + "/w1/warm/" + label + "-vs-antlr";
      double base = baselineRatio(baseline, key);
      if (ratios.get(key) > base) {
        Map<String, Double> again = new LinkedHashMap<>();
        if (flavorLexer) {
          measureWarmJvms(name, label, antlrKind, antlrClass, galopKind, galopClass, samples, rounds, again,
              new LinkedHashMap<>());
        } else {
          measureWarm(name, label, engines, texts, rounds, again, new LinkedHashMap<>());
        }
        ratios.put(key, Math.min(ratios.get(key), again.get(key)));
        info.put(name + "/timed-again", 1.0);
      }

      List<Double> bytes = new ArrayList<>();
      for (int k = 0; k < ALLOC_SAMPLES; k++) {
        bytes.add((double) allocated(engines.get(label), texts));
      }
      counters.put(label + "/" + name + "/bytes-per-pass", Math.round(median(bytes)));
      if (caches.contains(name)) {
        for (String line : child("--caches", galopClass, samples.toString()).split("\\R")) {
          String[] f = line.split(" ");
          counters.put(label + "/" + name + "/" + f[0], Long.parseLong(f[1]));
        }
      }
    }

    String report = "{\n  \"counters\": " + json(counters) + ",\n  \"ratios\": " + json(ratios)
        + ",\n  \"info\": " + json(info) + "\n}\n";
    Path out = flags.containsKey("json") ? Path.of(flags.get("json")) : Files.createTempFile("perfgate-java-", ".json");
    Files.write(out, report.getBytes(StandardCharsets.UTF_8));
    String note = "measured by the Java perfgate on " + System.getProperty("os.name") + ", "
        + System.getProperty("java.vm.name") + " " + System.getProperty("java.version");
    List<String> cmd = new ArrayList<>(Arrays.asList(Inputs.path(flags.get("judge")), "-report=" + out,
        "-baseline=" + Inputs.path(flags.get("baseline")), "-title=galop Java performance gate", "-note=" + note,
        "-enforce=" + flags.getOrDefault("enforce", "false")));
    if (flags.containsKey("update")) {
      cmd.add("-update=" + flags.get("update"));
    }
    Process judge = new ProcessBuilder(cmd).inheritIO().start();
    System.exit(judge.waitFor());
  }

  /**
   * measureCold times COLD_RUNS pairs of fresh JVMs, ANTLR's then galop's,
   * and puts the median over the pairs of each pair's ratio in ratios: a
   * slow stretch of a shared machine slows both JVMs of a pair alike.
   */
  static void measureCold(String name, String label, String antlrKind, String antlrClass, String galopKind,
      String galopClass, Path samples, Map<String, Double> ratios, Map<String, Double> info)
      throws IOException, InterruptedException {
    List<Double> antlrCold = new ArrayList<>();
    List<Double> galopCold = new ArrayList<>();
    List<Double> pairs = new ArrayList<>();
    for (int k = 0; k < COLD_RUNS; k++) {
      antlrCold.add(cold(antlrKind, antlrClass, samples));
      galopCold.add(cold(galopKind, galopClass, samples));
      pairs.add(galopCold.get(k) / antlrCold.get(k));
    }
    ratios.put(name + "/w1/cold/" + label + "-vs-antlr", median(pairs));
    info.put(name + "/w1/cold/antlr-ms", median(antlrCold));
    info.put(name + "/w1/cold/" + label + "-ms", median(galopCold));
  }

  /** baselineRatio is ratio key's value in the baseline's JSON, or infinity. */
  static double baselineRatio(String baseline, String key) {
    int at = baseline.indexOf("\"" + key + "\"");
    if (at < 0) {
      return Double.POSITIVE_INFINITY;
    }
    int colon = baseline.indexOf(':', at);
    int end = colon + 1;
    while (end < baseline.length() && "0123456789.eE+- ".indexOf(baseline.charAt(end)) >= 0) {
      end++;
    }
    return Double.parseDouble(baseline.substring(colon + 1, end).trim());
  }
}
