package galopdiff;

import java.io.IOException;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.management.ManagementFactory;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import org.antlr.v4.runtime.CharStream;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.Lexer;
import org.antlr.v4.runtime.Token;

/**
 * PerfGate is the Java performance gate: it measures galop's native Java
 * lexers against ANTLR's Java lexers and has perfjudge judge the numbers
 * against differential/perf/java_baseline.json, with the rules of the other
 * gates (see docs/FUZZ_AND_PERF.md).
 *
 * <p>Usage: PerfGate --judge=&lt;perfjudge&gt; --baseline=&lt;file&gt;
 * [--json=&lt;file&gt;] [--update=&lt;path&gt;] [--enforce=true]
 * [--rounds=N] &lt;workload&gt;..., each workload four arguments: &lt;name&gt;
 * &lt;ANTLR lexer class&gt; &lt;galop lexer class&gt; &lt;inputs&gt;, the
 * inputs "json:&lt;rloc&gt;" (a JSON array of strings), "join:&lt;bytes&gt;:&lt;n&gt;:&lt;rloc&gt;"
 * (n inputs of about that many bytes joined from them; see Inputs.join) or
 * "nth:&lt;n&gt;:&lt;rloc&gt;" (every nth file of a corpus manifest).
 *
 * <p>ANTLR's lexer runs at its fastest: its nextToken loop with no error
 * listener, its DFA cache shared by every lexer of the process as ANTLR
 * shares it. galop's runs lex.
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
 *       over ANTLR, the medians of seven JVMs each.
 *   <li>Counter "native/&lt;name&gt;/bytes-per-pass": the bytes galop's lexer
 *       allocates in one warm pass, the median of seven (the JVM's
 *       per-thread allocation counter). It does not depend on the machine's
 *       speed or load.
 * </ul>
 */
public final class PerfGate {
  private PerfGate() {}

  private static final double SAMPLE_MS = 50;
  private static final int ALLOC_SAMPLES = 7;
  private static final int COLD_RUNS = 7;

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

  static void measureWarm(String name, Map<String, Engine> engines, List<String> texts, int rounds,
      Map<String, Double> ratios, Map<String, Double> info) throws Throwable {
    Map<String, List<Double>> t = warm(engines, texts, rounds);
    List<Double> rs = new ArrayList<>();
    for (int k = 0; k < rounds; k++) {
      rs.add(t.get("native").get(k) / t.get("antlr").get(k));
    }
    ratios.put(name + "/w1/warm/native-vs-antlr", median(rs));
    for (Map.Entry<String, List<Double>> e : t.entrySet()) {
      info.put(name + "/w1/warm/" + e.getKey() + "-ms", median(e.getValue()));
    }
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
    String java = Path.of(System.getProperty("java.home"), "bin", "java").toString();
    Process p = new ProcessBuilder(java, "-Xms1g", "-Xmx1g", "-cp", System.getProperty("java.class.path"),
        PerfGate.class.getName(), "--cold", engine, className, inputs.toString())
        .redirectError(ProcessBuilder.Redirect.INHERIT)
        .start();
    String out = new String(p.getInputStream().readAllBytes(), StandardCharsets.UTF_8).trim();
    if (p.waitFor() != 0) {
      throw new IllegalStateException("the cold run of " + className + " failed");
    }
    return Double.parseDouble(out);
  }

  /**
   * coldMain runs in a fresh JVM: it reads the inputs (galop-sample's format),
   * then times the first pass of one engine, its classes' loading included,
   * and prints the milliseconds.
   */
  static void coldMain(String engine, String className, String inputs) throws Throwable {
    List<String> texts = new ArrayList<>();
    byte[] data = Files.readAllBytes(Path.of(inputs));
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
    long t0 = System.nanoTime();
    Engine e = engine.equals("antlr") ? antlr(className) : galop(className);
    sink += pass(e, texts);
    System.out.println((System.nanoTime() - t0) / 1e6);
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

  static List<String> inputsOf(String spec) {
    String[] parts = spec.split(":", 2);
    switch (parts[0]) {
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
    String baseline = Inputs.text(flags.get("baseline"));
    Map<String, Long> counters = new LinkedHashMap<>();
    Map<String, Double> ratios = new LinkedHashMap<>();
    Map<String, Double> info = new LinkedHashMap<>();

    for (int i = 0; i + 4 <= workloads.size(); i += 4) {
      String name = workloads.get(i);
      String antlrClass = workloads.get(i + 1);
      String galopClass = workloads.get(i + 2);
      List<String> texts = inputsOf(workloads.get(i + 3));
      Map<String, Engine> engines = new LinkedHashMap<>();
      engines.put("antlr", antlr(antlrClass));
      engines.put("native", galop(galopClass));
      counters.put("native/" + name + "/files", (long) texts.size());

      // The cold runs first, while this JVM is idle.
      Path samples = writeSamples(texts);
      List<Double> antlrCold = new ArrayList<>();
      List<Double> galopCold = new ArrayList<>();
      for (int k = 0; k < COLD_RUNS; k++) {
        antlrCold.add(cold("antlr", antlrClass, samples));
        galopCold.add(cold("native", galopClass, samples));
      }
      ratios.put(name + "/w1/cold/native-vs-antlr", median(galopCold) / median(antlrCold));
      info.put(name + "/w1/cold/antlr-ms", median(antlrCold));
      info.put(name + "/w1/cold/native-ms", median(galopCold));

      measureWarm(name, engines, texts, rounds, ratios, info);
      String key = name + "/w1/warm/native-vs-antlr";
      double base = baselineRatio(baseline, key);
      if (ratios.get(key) > base) {
        Map<String, Double> again = new LinkedHashMap<>();
        measureWarm(name, engines, texts, rounds, again, new LinkedHashMap<>());
        ratios.put(key, Math.min(ratios.get(key), again.get(key)));
        info.put(name + "/timed-again", 1.0);
      }

      List<Double> bytes = new ArrayList<>();
      for (int k = 0; k < ALLOC_SAMPLES; k++) {
        bytes.add((double) allocated(engines.get("native"), texts));
      }
      counters.put("native/" + name + "/bytes-per-pass", Math.round(median(bytes)));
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
