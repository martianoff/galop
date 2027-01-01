package galopdiff;

import java.io.IOException;
import java.io.UncheckedIOException;
import java.lang.reflect.Field;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.net.URL;
import java.net.URLClassLoader;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.Deque;
import java.util.HashSet;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.Random;
import java.util.Set;
import javax.tools.JavaCompiler;
import javax.tools.ToolProvider;
import org.antlr.v4.runtime.BaseErrorListener;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;
import org.antlr.v4.runtime.Lexer;
import org.antlr.v4.runtime.Parser;
import org.antlr.v4.runtime.ParserRuleContext;
import org.antlr.v4.runtime.RecognitionException;
import org.antlr.v4.runtime.Recognizer;
import org.antlr.v4.runtime.Token;
import org.antlr.v4.runtime.atn.ATN;
import org.antlr.v4.runtime.atn.ParserATNSimulator;
import org.antlr.v4.runtime.atn.PredictionContextCache;
import org.antlr.v4.runtime.dfa.DFA;
import org.antlr.v4.runtime.tree.ErrorNode;
import org.antlr.v4.runtime.tree.ParseTree;
import org.antlr.v4.runtime.tree.ParseTreeListener;
import org.antlr.v4.runtime.tree.ParseTreeWalker;
import org.antlr.v4.runtime.tree.TerminalNode;

/**
 * ParserTest checks galop's native Java lexer and parser against ANTLR's Java
 * lexer and parser for the same grammar, on ANTLR's Java runtime.
 *
 * <p>Usage: ParserTest &lt;ANTLR prefix&gt; &lt;galop prefix&gt; &lt;start
 * rule&gt; [samples:&lt;rloc&gt; | manifest:&lt;rloc&gt; | none-valid]...
 *
 * <p>The classes are the prefix and Lexer, and the prefix and Parser
 * (antlrgen.CalcLexer, galopgen.CalcParser). The inputs are galop-sample's
 * sentences, mutants of them (a token's text removed, duplicated or swapped
 * with the next one's), the sentences joined in pairs, and the files of
 * corpus manifests. ANTLR must accept one at least; with none-valid, for a start
 * rule ANTLR accepts nothing from, it must accept none of at least 50.
 *
 * <p>For each input:
 *
 * <ul>
 *   <li>galop's lex must give ANTLR's lexer's tokens and errors (see
 *       TokensTest);
 *   <li>where ANTLR's parser reports no error, galop's parse&lt;Start&gt;
 *       must give the same tree (ANTLR's toStringTree), and galop's typed API
 *       must give what ANTLR's generated contexts give (see apiProblems);
 *   <li>where ANTLR reports a syntax error (parsing again with empty DFAs,
 *       as in a fresh process: galop reports what ANTLR reports there),
 *       parse&lt;Start&gt; must throw ParseError with ANTLR's first error;
 *   <li>parse&lt;Start&gt;WithRecovery must give the tree ANTLR builds
 *       (where ANTLR reports any error, lexical or syntactic, the tree its
 *       error recovery builds in a fresh process) and, merged with the
 *       lexer's errors (mergeErrors), every error ANTLR reports, in order,
 *       and the typed API of the tree must give what ANTLR's contexts give,
 *       error nodes included.
 * </ul>
 *
 * <p>It exits 1 on any mismatch, or when no input is valid.
 */
public final class ParserTest {
  private final Class<?> antlrLexer;
  private final Class<?> antlrParser;
  private final Method lex;
  private final Method parse;
  private final Method recover;
  private final Method mergeErrors;
  private final Class<?> galopParser;
  private final Class<?> node;
  private final Class<?> terminal;
  private final Class<?> parseError;
  private final String start;
  private final List<?> altNames;
  private final List<?> ruleNames;
  // The recorders of galop's walk and visits (see recorders), or null where
  // galop's class has no listener or visitor.
  private Class<?> listenerRecorder;
  private Class<?> visitorRecorder;
  private Method walk;
  private int apiNodes;

  private ParserTest(String antlr, String galop, String start) throws ReflectiveOperationException {
    antlrLexer = Class.forName(antlr + "Lexer");
    antlrParser = Class.forName(antlr + "Parser");
    galopParser = Class.forName(galop + "Parser");
    lex = Class.forName(galop + "Lexer").getMethod("lex", String.class);
    node = Class.forName(galop + "Parser$Node");
    terminal = Class.forName(galop + "Parser$Terminal");
    parseError = Class.forName(galop + "Parser$ParseError");
    Class<?> tokens = Class.forName(galop + "Lexer$Tokens");
    String entry = "parse" + Character.toUpperCase(start.charAt(0)) + start.substring(1);
    parse = galopParser.getMethod(entry, tokens);
    recover = galopParser.getMethod(entry + "WithRecovery", tokens);
    mergeErrors = galopParser.getMethod("mergeErrors", Class.forName(galop + "Parser$Recovered"));
    this.start = start;
    altNames = (List<?>) galopParser.getField("ALT_NAMES").get(null);
    ruleNames = (List<?>) galopParser.getField("RULE_NAMES").get(null);
  }

  /** Counter counts a parser's syntax errors and keeps the first. */
  static final class Counter extends BaseErrorListener {
    int errors;
    String first;

    @Override
    public void syntaxError(Recognizer<?, ?> r, Object symbol, int line, int column, String msg, RecognitionException e) {
      if (first == null) {
        first = line + ":" + column + " " + msg;
      }
      errors++;
    }
  }

  /** Recorder records every error, the lexer's and the parser's, in order. */
  static final class Recorder extends BaseErrorListener {
    final List<String> errors = new ArrayList<>();

    @Override
    public void syntaxError(Recognizer<?, ?> r, Object symbol, int line, int column, String msg, RecognitionException e) {
      errors.add(line + ":" + column + " " + msg);
    }
  }

  /** AntlrParse is ANTLR's parse of an input. */
  static final class AntlrParse {
    ParserRuleContext tree;
    String text;
    Counter counter = new Counter();
    Recorder recorder = new Recorder();
  }

  /** antlrParse parses text with ANTLR; fresh gives the parser empty DFAs, as in a fresh process. */
  // checkRecovered adds to problems where the recovering parse of text
  // differs from ref, ANTLR's parse with its default error strategy: in the
  // tree, the errors (merged with the lexer's) or the typed API.
  void checkRecovered(String brief, String text, AntlrParse ref, List<String> problems)
      throws ReflectiveOperationException {
    Object recovered = recover.invoke(null, lex.invoke(null, text));
    Object rroot = recovered.getClass().getField("root").get(recovered);
    String rtree = (String) node.getMethod("toStringTree").invoke(rroot);
    List<String> rerrors = new ArrayList<>();
    for (Object e : (List<?>) mergeErrors.invoke(null, recovered)) {
      Class<?> c = e.getClass();
      rerrors.add(c.getField("line").get(e) + ":" + c.getField("column").get(e) + " " + c.getField("msg").get(e));
    }
    if (!rtree.equals(ref.text)) {
      problems.add(brief + ": different recovered trees:\n  ANTLR " + ref.text + "\n  galop " + rtree);
    } else if (!rerrors.equals(ref.recorder.errors)) {
      problems.add(brief + ": different errors:\n  ANTLR " + ref.recorder.errors + "\n  galop " + rerrors);
    } else {
      String p = apiProblems(ref.tree, rroot);
      if (p != null) {
        problems.add(brief + ": the typed API of the recovered tree differs: " + p);
      }
    }
  }

  AntlrParse antlrParse(String text, boolean fresh) throws ReflectiveOperationException {
    AntlrParse out = new AntlrParse();
    Lexer lexer = (Lexer) antlrLexer.getConstructor(org.antlr.v4.runtime.CharStream.class)
        .newInstance(CharStreams.fromString(text));
    lexer.removeErrorListeners();
    lexer.addErrorListener(out.recorder);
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
    p.removeErrorListeners();
    p.addErrorListener(out.counter);
    p.addErrorListener(out.recorder);
    Method m;
    try {
      m = antlrParser.getMethod(start);
    } catch (NoSuchMethodException e) {
      // ANTLR escapes a rule named like a reserved word.
      m = antlrParser.getMethod(start + "_");
    }
    out.tree = (ParserRuleContext) m.invoke(p);
    out.text = out.tree.toStringTree(p);
    return out;
  }

  // The typed API. ANTLR's Java target names a getter of a rule or token
  // x(), with x(i) the i-th where it may occur more than once, as galop
  // does; a label is a field x (galop: a getter x()); a context class
  // XContext (galop: XNode).

  /** pairs lists each of ANTLR's contexts in tree with galop's node at the same place, in preorder. */
  List<Object[]> pairs(ParserRuleContext tree, Object root) throws ReflectiveOperationException {
    List<Object[]> out = new ArrayList<>();
    Deque<Object[]> stack = new ArrayDeque<>();
    stack.push(new Object[] {tree, root});
    Method children = node.getMethod("children");
    while (!stack.isEmpty()) {
      Object[] p = stack.pop();
      out.add(p);
      List<?> kids = (List<?>) children.invoke(p[1]);
      for (int i = kids.size() - 1; i >= 0; i--) {
        if (node.isInstance(kids.get(i))) {
          stack.push(new Object[] {((ParserRuleContext) p[0]).getChild(i), kids.get(i)});
        }
      }
    }
    return out;
  }

  static int index(Object galopNode) throws ReflectiveOperationException {
    return galopNode.getClass().getField("index").getInt(galopNode);
  }

  /**
   * same says whether ANTLR's value a (a context, terminal node, token, null
   * or a list of them) is galop's b; nodes maps each context to galop's node
   * index.
   */
  boolean same(Object a, Object b, Map<ParserRuleContext, Integer> nodes) throws ReflectiveOperationException {
    if (a instanceof List) {
      if (!(b instanceof List) || ((List<?>) a).size() != ((List<?>) b).size()) {
        return false;
      }
      for (int i = 0; i < ((List<?>) a).size(); i++) {
        if (!same(((List<?>) a).get(i), ((List<?>) b).get(i), nodes)) {
          return false;
        }
      }
      return true;
    }
    if (a == null) {
      return b == null;
    }
    if (a instanceof ParserRuleContext) {
      return node.isInstance(b) && nodes.get(a) != null && nodes.get(a) == index(b);
    }
    if (!terminal.isInstance(b)) {
      return false;
    }
    if (a instanceof TerminalNode && (a instanceof ErrorNode) != terminal.getField("isError").getBoolean(b)) {
      return false;
    }
    Token t = a instanceof TerminalNode ? ((TerminalNode) a).getSymbol() : (Token) a;
    return t.getType() == (int) terminal.getMethod("type").invoke(b)
        && t.getText().equals(terminal.getMethod("getText").invoke(b))
        && t.getLine() == (int) terminal.getMethod("line").invoke(b)
        && t.getCharPositionInLine() == (int) terminal.getMethod("column").invoke(b);
  }

  /** describe writes ANTLR's or galop's value v (see same), for a message. */
  String describe(Object v) throws ReflectiveOperationException {
    if (v instanceof List) {
      List<String> parts = new ArrayList<>();
      for (Object x : (List<?>) v) {
        parts.add(describe(x));
      }
      return "[" + String.join(", ", parts) + "]";
    }
    if (v == null) {
      return "null";
    }
    if (node.isInstance(v)) {
      return v.getClass().getSimpleName() + "@" + node.getMethod("start").invoke(v);
    }
    if (terminal.isInstance(v)) {
      return Debug.quote((String) terminal.getMethod("getText").invoke(v)) + "@" + terminal.getMethod("line").invoke(v)
          + ":" + terminal.getMethod("column").invoke(v);
    }
    if (v instanceof ParserRuleContext) {
      return v.getClass().getSimpleName() + "@" + ((ParserRuleContext) v).getStart().getTokenIndex();
    }
    Token t = v instanceof TerminalNode ? ((TerminalNode) v).getSymbol() : (Token) v;
    return Debug.quote(t.getText());
  }

  private static final Set<String> SKIP = new HashSet<>(Arrays.asList("enterRule", "exitRule", "accept", "getRuleIndex", "copyFrom"));

  /** escaped is the name of galop's getter for ANTLR's getter or label field name. */
  String escaped(String name) {
    for (Method m : node.getMethods()) {
      if (m.getName().equals(name)) {
        return name + "_";
      }
    }
    for (Field f : node.getFields()) {
      if (f.getName().equals(name)) {
        return name + "_";
      }
    }
    return name;
  }

  /** hasMethods says whether ANTLR's context class for ctx has listener and visitor methods. */
  boolean hasMethods(ParserRuleContext ctx) {
    String rule = (String) ruleNames.get(ctx.getRuleIndex());
    return ((List<?>) altNames.get(ctx.getRuleIndex())).isEmpty()
        || !ctx.getClass().getSimpleName().equals(Character.toUpperCase(rule.charAt(0)) + rule.substring(1) + "Context");
  }

  static String kind(Object ctx) {
    String n = ctx.getClass().getSimpleName();
    return n.substring(0, n.length() - "Context".length());
  }

  /**
   * apiProblems compares galop's typed API on root, the root of a tree equal
   * to ANTLR's tree, with ANTLR's generated contexts: for each node its class
   * (XContext and XNode), each of ANTLR's getters and label fields; then the
   * events of a walk and the visits of a visitor. It gives the first
   * difference, or null.
   */
  String apiProblems(ParserRuleContext tree, Object root) throws ReflectiveOperationException {
    List<Object[]> ps = pairs(tree, root);
    apiNodes += ps.size();
    Map<ParserRuleContext, Integer> nodes = new IdentityHashMap<>();
    for (Object[] p : ps) {
      nodes.put((ParserRuleContext) p[0], index(p[1]));
    }
    for (Object[] p : ps) {
      ParserRuleContext ctx = (ParserRuleContext) p[0];
      Object n = p[1];
      String where = n.getClass().getSimpleName() + " at token " + node.getMethod("start").invoke(n) + ": ";
      if (!n.getClass().getSimpleName().equals(kind(ctx) + "Node")) {
        return where + "ANTLR's context is a " + ctx.getClass().getSimpleName();
      }
      for (Class<?> c = ctx.getClass(); c != ParserRuleContext.class; c = c.getSuperclass()) {
        for (Method m : c.getDeclaredMethods()) {
          int mod = m.getModifiers();
          if (!Modifier.isPublic(mod) || Modifier.isStatic(mod) || m.isSynthetic() || SKIP.contains(m.getName())) {
            continue;
          }
          String g = escaped(m.getName());
          Method gm;
          try {
            gm = n.getClass().getMethod(g, m.getParameterTypes());
          } catch (NoSuchMethodException e) {
            return where + "no getter " + g + " for ANTLR's " + m.getName();
          }
          if (m.getParameterCount() == 0) {
            Object want = m.invoke(ctx);
            Object got = gm.invoke(n);
            if (!same(want, got, nodes)) {
              return where + g + "() is " + describe(got) + ", ANTLR's " + m.getName() + "() " + describe(want);
            }
            continue;
          }
          for (int i = -1; i <= ctx.getChildCount(); i++) {
            Object want = m.invoke(ctx, i);
            Object got = gm.invoke(n, i);
            if (!same(want, got, nodes)) {
              return where + g + "(" + i + ") is " + describe(got) + ", ANTLR's " + describe(want);
            }
          }
        }
      }
      // galop's label getters, by the LABEL_ constants of the node's rule,
      // against ANTLR's label fields.
      String prefix = "LABEL_" + ruleNames.get(ctx.getRuleIndex()) + "_";
      for (Field f : galopParser.getFields()) {
        if (!f.getName().startsWith(prefix)) {
          continue;
        }
        String label = f.getName().substring(prefix.length());
        String g = escaped(label);
        Method gm = null;
        try {
          gm = n.getClass().getMethod(g);
        } catch (NoSuchMethodException e) {
          // the label is another alternative's
        }
        Field af = null;
        try {
          af = ctx.getClass().getField(label);
        } catch (NoSuchFieldException e) {
          // the label is another alternative's
        }
        if ((gm == null) != (af == null)) {
          return where + (gm == null ? "no getter " + g + " for ANTLR's label " + label : "a getter " + g + " for no label of ANTLR's");
        }
        if (gm == null) {
          continue;
        }
        Object want = af.get(ctx);
        Object got = gm.invoke(n);
        if (!same(want, got, nodes)) {
          return where + g + "() is " + describe(got) + ", ANTLR's " + label + " " + describe(want);
        }
      }
    }
    if (listenerRecorder != null) {
      List<String> want = antlrEvents(tree);
      Object rec = listenerRecorder.getConstructor().newInstance();
      walk.invoke(null, rec, root);
      Object got = listenerRecorder.getField("out").get(rec);
      if (!want.equals(got)) {
        return "the walk's events differ:\n  ANTLR " + Debug.cut(want.toString(), 400) + "\n  galop " + Debug.cut(got.toString(), 400);
      }
    }
    if (visitorRecorder != null) {
      List<String> want = antlrVisits(tree);
      Object rec = visitorRecorder.getConstructor().newInstance();
      Object got = visitorRecorder.getMethod("visit", node).invoke(rec, root);
      if (!want.equals(got)) {
        return "the visits differ:\n  ANTLR " + Debug.cut(want.toString(), 400) + "\n  galop " + Debug.cut(String.valueOf(got), 400);
      }
    }
    return null;
  }

  /** antlrEvents is what galop's walk must tell a listener for ANTLR's tree. */
  List<String> antlrEvents(ParserRuleContext tree) {
    List<String> out = new ArrayList<>();
    ParseTreeWalker.DEFAULT.walk(new ParseTreeListener() {
      @Override
      public void enterEveryRule(ParserRuleContext ctx) {
        out.add("enterEveryRule");
        if (hasMethods(ctx)) {
          out.add("enter" + kind(ctx));
        }
      }

      @Override
      public void exitEveryRule(ParserRuleContext ctx) {
        if (hasMethods(ctx)) {
          out.add("exit" + kind(ctx));
        }
        out.add("exitEveryRule");
      }

      @Override
      public void visitTerminal(TerminalNode t) {
        out.add("t " + t.getText());
      }

      @Override
      public void visitErrorNode(ErrorNode t) {
        out.add("e " + t.getText());
      }
    }, tree);
    return out;
  }

  /** antlrVisits is what galop's visitor must visit for ANTLR's tree, in order. */
  List<String> antlrVisits(ParserRuleContext tree) {
    List<String> out = new ArrayList<>();
    Deque<ParseTree> stack = new ArrayDeque<>();
    stack.push(tree);
    while (!stack.isEmpty()) {
      ParseTree t = stack.pop();
      if (t instanceof ParserRuleContext) {
        if (hasMethods((ParserRuleContext) t)) {
          out.add("visit" + kind(t));
        }
        for (int i = t.getChildCount() - 1; i >= 0; i--) {
          stack.push(t.getChild(i));
        }
      } else {
        out.add((t instanceof ErrorNode ? "e " : "t ") + t.getText());
      }
    }
    return out;
  }

  /**
   * recorders compiles, with the JDK's compiler, a subclass of galop's
   * listener that records each call, and one of its visitor whose methods
   * return their names and their children's results, for apiProblems.
   */
  void recorders(String apiName) throws IOException, ReflectiveOperationException {
    Class<?> listener = nested(apiName + "Listener");
    Class<?> visitor = nested(apiName + "Visitor");
    if (listener == null && visitor == null) {
      return;
    }
    String nodeName = node.getCanonicalName();
    String termName = terminal.getCanonicalName();
    Path dir = Files.createTempDirectory("galoprec");
    List<String> files = new ArrayList<>();
    if (listener != null) {
      StringBuilder b = new StringBuilder("package galoprec;\nimport java.util.*;\n");
      b.append("public class ListenerRec extends ").append(listener.getCanonicalName()).append(" {\n");
      b.append("  public final List<String> out = new ArrayList<>();\n");
      b.append("  @Override public void enterEveryRule(").append(nodeName).append(" n) { out.add(\"enterEveryRule\"); }\n");
      b.append("  @Override public void exitEveryRule(").append(nodeName).append(" n) { out.add(\"exitEveryRule\"); }\n");
      b.append("  @Override public void visitTerminal(").append(termName).append(" t) { out.add(\"t \" + t.getText()); }\n");
      b.append("  @Override public void visitErrorNode(").append(termName).append(" t) { out.add(\"e \" + t.getText()); }\n");
      for (Method m : listener.getDeclaredMethods()) {
        if (m.getName().matches("(enter|exit)[A-Z].*") && !m.getName().endsWith("EveryRule")) {
          b.append("  @Override public void ").append(m.getName()).append("(")
              .append(m.getParameterTypes()[0].getCanonicalName()).append(" n) { out.add(\"").append(m.getName()).append("\"); }\n");
        }
      }
      files.add(write(dir, "ListenerRec", b.append("}\n").toString()));
    }
    if (visitor != null) {
      StringBuilder b = new StringBuilder("package galoprec;\nimport java.util.*;\n");
      b.append("public class VisitorRec extends ").append(visitor.getCanonicalName()).append("<List<String>> {\n");
      b.append("  @Override protected List<String> defaultResult() { return new ArrayList<>(); }\n");
      b.append("  @Override protected List<String> aggregateResult(List<String> a, List<String> n) {")
          .append(" List<String> r = new ArrayList<>(a); r.addAll(n); return r; }\n");
      b.append("  @Override public List<String> visitTerminal(").append(termName)
          .append(" t) { List<String> r = new ArrayList<>(); r.add(\"t \" + t.getText()); return r; }\n");
      b.append("  @Override public List<String> visitErrorNode(").append(termName)
          .append(" t) { List<String> r = new ArrayList<>(); r.add(\"e \" + t.getText()); return r; }\n");
      for (Method m : visitor.getDeclaredMethods()) {
        if (m.getName().matches("visit[A-Z].*") && !m.getName().equals("visitChildren") && !m.getName().equals("visitTerminal")
            && !m.getName().equals("visitErrorNode")) {
          b.append("  @Override public List<String> ").append(m.getName()).append("(")
              .append(m.getParameterTypes()[0].getCanonicalName()).append(" n) { List<String> r = new ArrayList<>(); r.add(\"")
              .append(m.getName()).append("\"); r.addAll(visitChildren(n)); return r; }\n");
        }
      }
      files.add(write(dir, "VisitorRec", b.append("}\n").toString()));
    }
    JavaCompiler javac = ToolProvider.getSystemJavaCompiler();
    List<String> args = new ArrayList<>(Arrays.asList("-classpath", System.getProperty("java.class.path"), "-d", dir.toString()));
    args.addAll(files);
    if (javac.run(null, null, null, args.toArray(new String[0])) != 0) {
      throw new IllegalStateException("the recorders do not compile");
    }
    URLClassLoader loader = new URLClassLoader(new URL[] {dir.toUri().toURL()}, ParserTest.class.getClassLoader());
    if (listener != null) {
      listenerRecorder = loader.loadClass("galoprec.ListenerRec");
      walk = galopParser.getMethod("walk", listener, node);
    }
    if (visitor != null) {
      visitorRecorder = loader.loadClass("galoprec.VisitorRec");
    }
  }

  private Class<?> nested(String name) {
    for (Class<?> c : galopParser.getClasses()) {
      if (c.getSimpleName().equals(name)) {
        return c;
      }
    }
    return null;
  }

  private static String write(Path dir, String name, String source) {
    try {
      Path f = dir.resolve(name + ".java");
      Files.write(f, source.getBytes(StandardCharsets.UTF_8));
      return f.toString();
    } catch (IOException e) {
      throw new UncheckedIOException(e);
    }
  }

  /**
   * mutants are each sentence with one token's text removed, duplicated or
   * swapped with the next one's, so that many of them are not in the
   * language.
   */
  List<String> mutants(List<String> sentences) throws ReflectiveOperationException {
    Random rnd = new Random(1);
    List<String> out = new ArrayList<>();
    for (String s : sentences) {
      Object ts = lex.invoke(null, s);
      int[] starts = (int[]) ts.getClass().getField("starts").get(ts);
      int[] ends = (int[]) ts.getClass().getField("ends").get(ts);
      int n = starts.length - 1;
      if (n < 1) {
        continue;
      }
      int i = rnd.nextInt(n);
      int a = starts[i];
      int b = ends[i];
      out.add(s.substring(0, a) + s.substring(b));
      out.add(s.substring(0, b) + " " + s.substring(a, b) + s.substring(b));
      if (i + 1 < n) {
        int c = starts[i + 1];
        int d = ends[i + 1];
        out.add(s.substring(0, a) + s.substring(c, d) + s.substring(b, c) + s.substring(a, b) + s.substring(d));
      }
    }
    return out;
  }

  public static void main(String[] args) throws Exception {
    ParserTest t = new ParserTest(args[0], args[1], args[2]);
    List<String> sentences = new ArrayList<>();
    List<String[]> files = new ArrayList<>();
    boolean noneValid = false;
    for (int i = 3; i < args.length; i++) {
      String a = args[i];
      String rloc = a.substring(a.indexOf(':') + 1);
      if (a.startsWith("samples:")) {
        sentences.addAll(Inputs.samples(rloc));
      } else if (a.startsWith("manifest:")) {
        files.addAll(Inputs.manifest(rloc));
      } else if (a.equals("none-valid")) {
        noneValid = true;
      } else {
        throw new IllegalArgumentException("unknown inputs " + a);
      }
    }
    List<String[]> inputs = new ArrayList<>();
    for (int i = 0; i < sentences.size(); i++) {
      inputs.add(new String[] {"sample " + i, sentences.get(i)});
    }
    List<String> mutants = t.mutants(sentences);
    for (int i = 0; i < mutants.size(); i++) {
      inputs.add(new String[] {"mutant " + i, mutants.get(i)});
    }
    for (int i = 0; i + 1 < sentences.size(); i += 2) {
      inputs.add(new String[] {"pair " + i / 2, sentences.get(i) + "\n" + sentences.get(i + 1)});
    }
    inputs.addAll(files);

    Parser probe = (Parser) t.antlrParser.getConstructor(org.antlr.v4.runtime.TokenStream.class).newInstance((Object) null);
    t.recorders(probe.getGrammarFileName().replaceAll("\\.g4$", ""));

    List<String> problems = new ArrayList<>();
    long antlrNanos = 0;
    long galopNanos = 0;
    int valid = 0;
    for (String[] in : inputs) {
      String name = in[0];
      String text = in[1];
      String brief = name + " " + Debug.quote(Debug.cut(text, 80));
      String wantTokens = TokensTest.antlrTokens(t.antlrLexer, text);
      String gotTokens = TokensTest.galopTokens(t.lex, text);
      if (!wantTokens.equals(gotTokens)) {
        problems.add(brief + ": different tokens:\n" + Debug.diff(wantTokens, gotTokens));
        continue;
      }
      long t0 = System.nanoTime();
      AntlrParse want = t.antlrParse(text, false);
      long t1 = System.nanoTime();
      Object root = null;
      String got = null;
      Object error = null;
      try {
        root = t.parse.invoke(null, t.lex.invoke(null, text));
        got = (String) t.node.getMethod("toStringTree").invoke(root);
      } catch (InvocationTargetException e) {
        if (!t.parseError.isInstance(e.getCause())) {
          throw e;
        }
        error = e.getCause();
      }
      antlrNanos += t1 - t0;
      galopNanos += System.nanoTime() - t1;
      String galop = error == null ? got : ((Throwable) error).getMessage();
      if (want.recorder.errors.isEmpty()) {
        valid++;
        if (!want.text.equals(got)) {
          problems.add(brief + ":\n  ANTLR " + want.text + "\n  galop " + galop);
        } else {
          String p = t.apiProblems(want.tree, root);
          if (p != null) {
            problems.add(brief + ": the typed API differs: " + p);
          }
        }
        t.checkRecovered(brief, text, want, problems);
        continue;
      }
      AntlrParse fresh = t.antlrParse(text, true);
      if (fresh.counter.errors == 0) {
        if (!fresh.text.equals(got)) {
          problems.add(brief + ":\n  ANTLR " + fresh.text + "\n  galop " + galop);
        }
      } else if (error == null) {
        problems.add(brief + ": ANTLR reports " + fresh.counter.errors + " syntax errors, galop none:\n  galop " + got);
      } else {
        Class<?> c = error.getClass();
        String first = c.getField("line").get(error) + ":" + c.getField("column").get(error) + " " + c.getField("msg").get(error);
        if (!first.equals(fresh.counter.first)) {
          problems.add(brief + ": different first errors:\n  ANTLR " + fresh.counter.first + "\n  galop " + first);
        }
      }
      t.checkRecovered(brief, text, fresh, problems);
    }
    System.out.printf("%d inputs (%d valid), %d problems; ANTLR %.2fs, galop %.2fs; the typed API compared on %d nodes%n",
        inputs.size(), valid, problems.size(), antlrNanos / 1e9, galopNanos / 1e9, t.apiNodes);
    for (String p : problems.subList(0, Math.min(10, problems.size()))) {
      System.out.println(p);
    }
    if (problems.size() > 10) {
      System.out.println("... " + problems.size() + " in all");
    }
    boolean enough = noneValid ? valid == 0 && inputs.size() >= 50 : valid > 0;
    System.exit(problems.isEmpty() && enough ? 0 : 1);
  }
}
