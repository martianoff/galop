package galopdiff;

import java.lang.reflect.Field;
import java.lang.reflect.InvocationHandler;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.lang.reflect.Modifier;
import java.lang.reflect.Proxy;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Random;
import java.util.TreeMap;
import java.util.function.Supplier;
import java.util.regex.Pattern;
import org.antlr.v4.runtime.BailErrorStrategy;
import org.antlr.v4.runtime.BaseErrorListener;
import org.antlr.v4.runtime.CharStream;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;
import org.antlr.v4.runtime.Lexer;
import org.antlr.v4.runtime.NoViableAltException;
import org.antlr.v4.runtime.Parser;
import org.antlr.v4.runtime.ParserRuleContext;
import org.antlr.v4.runtime.RecognitionException;
import org.antlr.v4.runtime.Recognizer;
import org.antlr.v4.runtime.Token;
import org.antlr.v4.runtime.TokenStream;
import org.antlr.v4.runtime.atn.ATN;
import org.antlr.v4.runtime.atn.ParserATNSimulator;
import org.antlr.v4.runtime.atn.PredictionContextCache;
import org.antlr.v4.runtime.dfa.DFA;
import org.antlr.v4.runtime.misc.IntervalSet;
import org.antlr.v4.runtime.misc.ParseCancellationException;
import org.antlr.v4.runtime.tree.ErrorNode;
import org.antlr.v4.runtime.tree.ParseTree;
import org.antlr.v4.runtime.tree.ParseTreeListener;
import org.antlr.v4.runtime.tree.ParseTreeWalker;
import org.antlr.v4.runtime.tree.RuleNode;
import org.antlr.v4.runtime.tree.TerminalNode;

/**
 * AntlrParserTest checks galop's antlr-flavor Java lexer and parser against
 * the ones ANTLR's Java target generates, on ANTLR's Java runtime, as
 * differential/typescript/antlr_parser_test.mjs does for TypeScript.
 *
 * <p>Usage: AntlrParserTest &lt;package&gt; &lt;base&gt; &lt;api&gt;
 * &lt;start rule&gt; samples:&lt;rlocation&gt; [manifest:&lt;rlocation&gt;]
 *
 * <p>The package holds ANTLR's lexer and parser (&lt;base&gt;Lexer,
 * &lt;base&gt;Parser), its listener and visitor (&lt;api&gt;Listener,
 * &lt;api&gt;Visitor), and galop's antlr flavor (&lt;base&gt;GalopLexer,
 * &lt;base&gt;GalopParser). The inputs are the galop-sample sentences,
 * mutants of them (a token's text removed, duplicated or swapped with the
 * next one's), the sentences joined in pairs, and the corpus files.
 *
 * <p>ANTLR's parser reads ANTLR's lexer's tokens and galop's galop's lexer's,
 * each with a parse listener and error listeners on the lexer and the
 * parser. The two must give the same:
 *
 * <ul>
 *   <li>parse listener events (enterEveryRule, exitEveryRule, visitTerminal,
 *       visitErrorNode), with the lexer's and the parser's errors among them,
 *       in order: each error's position, message, exception, offending token,
 *       and the parser's state and expected tokens (getExpectedTokens);
 *   <li>tree: every context's class, start and stop tokens, invoking state,
 *       exception, public fields (labels among them), and children, tokens
 *       and error tokens alike (made-up ones included); and its
 *       toStringTree;
 *   <li>events of ANTLR's ParseTreeWalker walking the tree with the
 *       grammar's listener, and the visits of the grammar's visitor;
 *   <li>token stream position after the parse, the parser's state, and its
 *       number of syntax errors.
 * </ul>
 *
 * <p>The same holds without a parse listener, where galop builds the
 * contexts as it parses when the parse has no errors. With BailErrorStrategy,
 * both must throw the same, after the same errors, with the same exception
 * set on the contexts. Where ANTLR reports an error, ANTLR parses again as in
 * a fresh process (see ParserTest.java), which is what galop parses as.
 * galop's parse&lt;Start&gt; must report the lexer's errors ANTLR reports
 * before its first syntax error, then throw that error, telling the parser's
 * error listeners nothing; with no syntax error, it returns ANTLR's tree. The
 * galop parser must also declare ANTLR's parser's public static fields, with
 * the same values, and its public methods.
 */
public final class AntlrParserTest {
  private final Class<?> antlrLexer;
  private final Class<?> antlrParser;
  private final Class<?> galopLexer;
  private final Class<?> galopParser;
  private final Class<?> listener;
  private final Class<?> visitor;
  private final String start;

  private AntlrParserTest(String pkg, String base, String api, String start) throws ClassNotFoundException {
    antlrLexer = Class.forName(pkg + "." + base + "Lexer");
    antlrParser = Class.forName(pkg + "." + base + "Parser");
    galopLexer = Class.forName(pkg + "." + base + "GalopLexer");
    galopParser = Class.forName(pkg + "." + base + "GalopParser");
    listener = Class.forName(pkg + "." + api + "Listener");
    visitor = Class.forName(pkg + "." + api + "Visitor");
    this.start = start;
  }

  // tok is a token as the comparison sees it.
  static List<Object> tok(Token t) {
    if (t == null) {
      return null;
    }
    return Arrays.asList(t.getType(), t.getText(), t.getTokenIndex(), t.getStartIndex(), t.getStopIndex(), t.getLine(),
        t.getCharPositionInLine(), t.getChannel());
  }

  static String kindOf(Throwable e) {
    return e == null ? null : e.getClass().getSimpleName();
  }

  // expected is the token types f gives, a getExpectedTokens.
  static String expected(Supplier<IntervalSet> f) {
    try {
      IntervalSet set = f.get();
      return set == null ? null : set.toString();
    } catch (RuntimeException x) {
      // A state that is not ANTLR's can make it fail.
      return "throws " + x;
    }
  }

  static List<Object> exc(RecognitionException e) {
    if (e == null) {
      return null;
    }
    return Arrays.asList(kindOf(e), tok(e.getOffendingToken()), e.getOffendingState(), expected(e::getExpectedTokens),
        tok(e instanceof NoViableAltException ? ((NoViableAltException) e).getStartToken() : null));
  }

  /** Trace records a parse's listener events. */
  static final class Trace implements ParseTreeListener {
    final List<Object> out;

    Trace(List<Object> out) {
      this.out = out;
    }

    @Override
    public void enterEveryRule(ParserRuleContext ctx) {
      out.add(Arrays.asList("enter", ctx.getClass().getSimpleName(), tok(ctx.start)));
    }

    @Override
    public void exitEveryRule(ParserRuleContext ctx) {
      out.add(Arrays.asList("exit", ctx.getClass().getSimpleName(), tok(ctx.stop)));
    }

    @Override
    public void visitTerminal(TerminalNode node) {
      out.add(Arrays.asList("terminal", tok(node.getSymbol())));
    }

    @Override
    public void visitErrorNode(ErrorNode node) {
      out.add(Arrays.asList("error node", tok(node.getSymbol())));
    }
  }

  /** Errors records errors among the listener events. */
  static final class Errors extends BaseErrorListener {
    final List<Object> out;
    final String who;

    Errors(List<Object> out, String who) {
      this.out = out;
      this.who = who;
    }

    @Override
    public void syntaxError(Recognizer<?, ?> recognizer, Object symbol, int line, int column, String msg,
        RecognitionException e) {
      if (who.equals("parser")) {
        Parser p = (Parser) recognizer;
        out.add(Arrays.asList(who, line, column, msg, exc(e), tok((Token) symbol), p.getState(),
            expected(p::getExpectedTokens)));
      } else {
        out.add(Arrays.asList(who, line, column, msg, kindOf(e), symbol == null ? null : tok((Token) symbol)));
      }
    }
  }

  static boolean isError(Object event) {
    Object who = ((List<?>) event).get(0);
    return who.equals("lexer") || who.equals("parser");
  }

  // TSET is the temporary field of a list label's set match, which galop
  // leaves unset (a known difference: see docs/DESIGN.md).
  private static final Pattern TSET = Pattern.compile("_tset[0-9]+");

  // ref is a field's value: a token, a context by class and span, or a value.
  static Object ref(Object v) {
    if (v instanceof List) {
      List<Object> out = new ArrayList<>();
      for (Object x : (List<?>) v) {
        out.add(ref(x));
      }
      return out;
    }
    if (v instanceof ParserRuleContext) {
      ParserRuleContext c = (ParserRuleContext) v;
      return Arrays.asList(c.getClass().getSimpleName(), tok(c.start), tok(c.stop));
    }
    if (v instanceof Token) {
      return tok((Token) v);
    }
    return v;
  }

  // dump is a tree as the comparison sees it.
  static List<Object> dump(ParseTree node) throws IllegalAccessException {
    if (node instanceof TerminalNode) {
      return Arrays.asList(node instanceof ErrorNode ? "error" : "token", tok(((TerminalNode) node).getSymbol()));
    }
    ParserRuleContext ctx = (ParserRuleContext) node;
    Map<String, Object> fields = new TreeMap<>();
    for (Field f : ctx.getClass().getFields()) {
      Class<?> d = f.getDeclaringClass();
      // The fields of the grammar's context classes, not the runtime's.
      if (Modifier.isStatic(f.getModifiers()) || !ParserRuleContext.class.isAssignableFrom(d) ||
          d == ParserRuleContext.class || TSET.matcher(f.getName()).matches()) {
        continue;
      }
      fields.put(f.getName(), ref(f.get(ctx)));
    }
    List<Object> kids = new ArrayList<>();
    for (int i = 0; i < ctx.getChildCount(); i++) {
      kids.add(dump(ctx.getChild(i)));
    }
    return Arrays.asList(ctx.getClass().getSimpleName(), tok(ctx.start), tok(ctx.stop), ctx.invokingState,
        exc(ctx.exception), fields, kids);
  }

  // firstDiff is the first place two dumps differ: the innermost tree.
  static List<Object> firstDiff(List<?> a, List<?> b) {
    if (a.size() == 7 && b.size() == 7 && a.subList(0, 6).toString().equals(b.subList(0, 6).toString())) {
      List<?> ak = (List<?>) a.get(6);
      List<?> bk = (List<?>) b.get(6);
      if (ak.size() == bk.size()) {
        for (int i = 0; i < ak.size(); i++) {
          if (!Objects.toString(ak.get(i)).equals(Objects.toString(bk.get(i)))) {
            return firstDiff((List<?>) ak.get(i), (List<?>) bk.get(i));
          }
        }
      }
    }
    return Arrays.asList(brief(a), brief(b));
  }

  private static Object brief(List<?> d) {
    if (d.size() != 7) {
      return d;
    }
    List<Object> out = new ArrayList<>(d.subList(0, 6));
    out.add(((List<?>) d.get(6)).size() + " children");
    return out;
  }

  // handler makes an InvocationHandler of f, answering Object's methods
  // itself.
  interface Call {
    Object call(Object self, Method m, Object[] args) throws Throwable;
  }

  static InvocationHandler handler(Call f) {
    return (self, m, args) -> {
      switch (m.getName()) {
        case "equals":
          return self == args[0];
        case "hashCode":
          return System.identityHashCode(self);
        case "toString":
          return "proxy";
        default:
          return f.call(self, m, args);
      }
    };
  }

  // walked is what ANTLR's ParseTreeWalker tells the grammar's listener for
  // tree, every method of it recording its name.
  List<String> walked(ParseTree tree) {
    List<String> out = new ArrayList<>();
    Object l = Proxy.newProxyInstance(listener.getClassLoader(), new Class<?>[] {listener},
        handler((self, m, args) -> {
          String text = ((ParseTree) args[0]).getText();
          switch (m.getName()) {
            case "visitTerminal":
              out.add("t " + text);
              break;
            case "visitErrorNode":
              out.add("e " + text);
              break;
            default:
              out.add(m.getName() + " " + text);
          }
          return null;
        }));
    ParseTreeWalker.DEFAULT.walk((ParseTreeListener) l, tree);
    return out;
  }

  // visited is what the grammar's visitor visits for tree: each method
  // returns its name and its children's results.
  Object visited(ParseTree tree) {
    Object[] self = new Object[1];
    self[0] = Proxy.newProxyInstance(visitor.getClassLoader(), new Class<?>[] {visitor},
        handler((proxy, m, args) -> {
          String name = m.getName();
          if (name.equals("visitTerminal")) {
            return "t " + ((ParseTree) args[0]).getText();
          }
          if (name.equals("visitErrorNode")) {
            return "e " + ((ParseTree) args[0]).getText();
          }
          if (name.equals("visit")) {
            return ((ParseTree) args[0]).accept(cast(proxy));
          }
          List<Object> out = new ArrayList<>();
          if (!name.equals("visitChildren")) {
            out.add(name);
          }
          RuleNode ctx = (RuleNode) args[0];
          for (int i = 0; i < ctx.getChildCount(); i++) {
            ParseTree c = ctx.getChild(i);
            out.add(c instanceof TerminalNode ? "t " + c.getText() : c.accept(cast(proxy)));
          }
          return out;
        }));
    return tree.accept(cast(self[0]));
  }

  @SuppressWarnings("unchecked")
  private static org.antlr.v4.runtime.tree.ParseTreeVisitor<Object> cast(Object v) {
    return (org.antlr.v4.runtime.tree.ParseTreeVisitor<Object>) v;
  }

  /** Bail is BailErrorStrategy recording the exception it sets on the contexts. */
  static final class Bail extends BailErrorStrategy {
    final List<Object> seen = new ArrayList<>();

    @Override
    public void recover(Parser recognizer, RecognitionException e) {
      try {
        super.recover(recognizer, e);
      } finally {
        seen.add(exc(recognizer.getContext().exception));
      }
    }

    @Override
    public Token recoverInline(Parser recognizer) {
      try {
        return super.recoverInline(recognizer);
      } finally {
        seen.add(exc(recognizer.getContext().exception));
      }
    }
  }

  // parse is a parse of text with galop's classes or ANTLR's: its events,
  // tree, toStringTree, walk, visits, stream position, parser state, syntax
  // error count, how many tokens the stream read and how many it holds once
  // filled; with bail, its errors, what it threw, the strategy's exceptions,
  // and the stream's position and size, before and after filling it. Without listen, no parse listener: the events are
  // the errors alone. fresh gives ANTLR's parser empty DFAs, as in a fresh
  // process.
  Object parse(boolean galop, String text, boolean bail, boolean listen, boolean fresh)
      throws ReflectiveOperationException {
    List<Object> out = new ArrayList<>();
    Lexer lexer = (Lexer) (galop ? galopLexer : antlrLexer).getConstructor(CharStream.class)
        .newInstance(CharStreams.fromString(text));
    lexer.removeErrorListeners();
    lexer.addErrorListener(new Errors(out, "lexer"));
    CommonTokenStream stream = new CommonTokenStream(lexer);
    Parser parser = (Parser) (galop ? galopParser : antlrParser).getConstructor(TokenStream.class).newInstance(stream);
    if (fresh) {
      ATN atn = parser.getATN();
      DFA[] dfas = new DFA[atn.getNumberOfDecisions()];
      for (int i = 0; i < dfas.length; i++) {
        dfas[i] = new DFA(atn.getDecisionState(i), i);
      }
      parser.setInterpreter(new ParserATNSimulator(parser, atn, dfas, new PredictionContextCache()));
    }
    parser.removeErrorListeners();
    parser.addErrorListener(new Errors(out, "parser"));
    Method m = ruleMethod(parser.getClass());
    if (bail) {
      Bail strategy = new Bail();
      parser.setErrorHandler(strategy);
      String thrown = null;
      try {
        m.invoke(parser);
      } catch (InvocationTargetException x) {
        Throwable e = x.getCause();
        thrown = e instanceof RecognitionException ? kindOf(e) : e instanceof ParseCancellationException ? "cancelled" : "other " + e;
      }
      List<Integer> at = Arrays.asList(stream.index(), stream.size());
      // Reading the stream on lexes the rest of the input, reporting the
      // lexer's errors after where the parse stopped.
      stream.fill();
      return Arrays.asList(out, thrown, strategy.seen, parser.getState(), at, stream.size()).toString();
    }
    if (listen) {
      parser.addParseListener(new Trace(out));
    }
    ParserRuleContext tree = (ParserRuleContext) m.invoke(parser);
    int read = stream.size();
    List<Object> got = Arrays.asList(out, dump(tree), tree.toStringTree(parser), walked(tree), visited(tree), stream.index(),
        parser.getState(), parser.getNumberOfSyntaxErrors(), read, 0);
    // Reading the stream on lexes the rest of the input, reporting the
    // lexer's errors after where the parse stopped (into out).
    stream.fill();
    got.set(9, stream.size());
    return got;
  }

  // first is a parse of text with galop's parse<Start>: the lexer's errors
  // and the parser's, and the tree's toStringTree or the line, column and
  // message of the SyntaxError it threw.
  String first(String text) throws ReflectiveOperationException {
    List<Object> out = new ArrayList<>();
    Lexer lexer = (Lexer) galopLexer.getConstructor(CharStream.class).newInstance(CharStreams.fromString(text));
    lexer.removeErrorListeners();
    lexer.addErrorListener(new Errors(out, "lexer"));
    Parser parser = (Parser) galopParser.getConstructor(TokenStream.class).newInstance(new CommonTokenStream(lexer));
    parser.removeErrorListeners();
    parser.addErrorListener(new Errors(out, "parser"));
    Method m = galopParser.getMethod("parse" + Character.toUpperCase(start.charAt(0)) + start.substring(1));
    try {
      out.add(((ParserRuleContext) m.invoke(parser)).toStringTree(parser));
    } catch (InvocationTargetException x) {
      Throwable e = x.getCause();
      Class<?> c = e.getClass();
      if (!c.getSimpleName().equals("SyntaxError")) {
        throw x;
      }
      out.add(Arrays.asList("thrown", c.getField("line").get(e), c.getField("column").get(e), c.getField("msg").get(e)));
    }
    return out.toString();
  }

  // wantFirst is what first gives for a parse whose result is want (see
  // parse): the lexer's errors before the first syntax error, then that
  // error, thrown, or the tree's toStringTree if there is none.
  static String wantFirst(List<?> want) {
    List<Object> out = new ArrayList<>();
    for (Object ev : (List<?>) want.get(0)) {
      List<?> e = (List<?>) ev;
      if (e.get(0).equals("lexer")) {
        out.add(e);
      } else if (e.get(0).equals("parser")) {
        out.add(Arrays.asList("thrown", e.get(1), e.get(2), e.get(3)));
        return out.toString();
      }
    }
    out.add(want.get(2));
    return out.toString();
  }

  // parseAlone is parse(true, text, false, false, false) on a new thread.
  List<?> parseAlone(String text) throws Exception {
    Object[] out = new Object[1];
    Throwable[] thrown = new Throwable[1];
    Thread th = new Thread(() -> {
      try {
        out[0] = parse(true, text, false, false, false);
      } catch (Throwable e) {
        thrown[0] = e;
      }
    });
    th.start();
    th.join();
    if (thrown[0] instanceof Exception) {
      throw (Exception) thrown[0];
    }
    if (thrown[0] != null) {
      throw new RuntimeException(thrown[0]);
    }
    return (List<?>) out[0];
  }

  private Method ruleMethod(Class<?> c) throws NoSuchMethodException {
    try {
      return c.getMethod(start);
    } catch (NoSuchMethodException e) {
      // ANTLR escapes a rule named like a reserved word.
      return c.getMethod(start + "_");
    }
  }

  // declarationProblems lists what ANTLR's parser class declares that
  // galop's does not: a public static field (or its value), or a public
  // method.
  List<String> declarationProblems() throws IllegalAccessException {
    List<String> out = new ArrayList<>();
    for (Field f : antlrParser.getDeclaredFields()) {
      int mods = f.getModifiers();
      if (!Modifier.isPublic(mods) || !Modifier.isStatic(mods)) {
        continue;
      }
      Field g;
      try {
        g = galopParser.getField(f.getName());
      } catch (NoSuchFieldException e) {
        out.add("galop's parser does not declare " + f.getName());
        continue;
      }
      if (!Objects.deepEquals(f.get(null), g.get(null))) {
        out.add("galop's parser declares " + f.getName() + " as " + Arrays.deepToString(new Object[] {g.get(null)}) +
            ", ANTLR's as " + Arrays.deepToString(new Object[] {f.get(null)}));
      }
    }
    for (Method m : antlrParser.getDeclaredMethods()) {
      if (!Modifier.isPublic(m.getModifiers())) {
        continue;
      }
      try {
        Method g = galopParser.getMethod(m.getName(), m.getParameterTypes());
        if (g.getReturnType() != m.getReturnType()) {
          out.add("galop's " + m.getName() + " returns " + g.getReturnType().getSimpleName() + ", ANTLR's " +
              m.getReturnType().getSimpleName());
        }
      } catch (NoSuchMethodException e) {
        out.add("galop's parser has no method " + m);
      }
    }
    return out;
  }

  // mutants are each sentence with one token's text removed, duplicated or
  // swapped with the next one's (ANTLR's lexer's default-channel tokens,
  // whose spans count code points; a token whose span overlaps the one
  // before, as one a lexer's superclass inserts may, is left out).
  List<String> mutants(List<String> sentences) throws ReflectiveOperationException {
    Random rnd = new Random(1);
    List<String> out = new ArrayList<>();
    for (String s : sentences) {
      Lexer lexer = (Lexer) antlrLexer.getConstructor(CharStream.class).newInstance(CharStreams.fromString(s));
      lexer.removeErrorListeners();
      List<int[]> spans = new ArrayList<>();
      for (Token t = lexer.nextToken(); t.getType() != Token.EOF; t = lexer.nextToken()) {
        boolean after = spans.isEmpty() || t.getStartIndex() >= spans.get(spans.size() - 1)[1];
        if (t.getChannel() == Token.DEFAULT_CHANNEL && after) {
          spans.add(new int[] {t.getStartIndex(), t.getStopIndex() + 1});
        }
      }
      if (spans.isEmpty()) {
        continue;
      }
      int[] cs = s.codePoints().toArray();
      int i = rnd.nextInt(spans.size());
      int a = spans.get(i)[0];
      int b = spans.get(i)[1];
      out.add(cut(cs, 0, a) + cut(cs, b, cs.length));
      out.add(cut(cs, 0, b) + " " + cut(cs, a, b) + cut(cs, b, cs.length));
      if (i + 1 < spans.size()) {
        int c = spans.get(i + 1)[0];
        int d = spans.get(i + 1)[1];
        out.add(cut(cs, 0, a) + cut(cs, c, d) + cut(cs, b, c) + cut(cs, a, b) + cut(cs, d, cs.length));
      }
    }
    return out;
  }

  private static String cut(int[] cs, int from, int to) {
    return new String(cs, from, to - from);
  }

  private static final String[] PARTS = {"events", "tree", "toStringTree", "walk", "visits", "stream index", "state", "syntax errors", "stream size", "filled size"};

  public static void main(String[] args) throws Exception {
    AntlrParserTest t = new AntlrParserTest(args[0], args[1], args[2], args[3]);
    List<String> sentences = new ArrayList<>();
    List<String[]> files = new ArrayList<>();
    boolean noneValid = false;
    for (int i = 4; i < args.length; i++) {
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

    List<String> problems = t.declarationProblems();
    long antlrNanos = 0;
    long galopNanos = 0;
    int valid = 0;
    int errors = 0;
    for (String[] in : inputs) {
      String text = in[1];
      String brief = in[0] + " " + Debug.quote(Debug.cut(text, 80));
      long t0 = System.nanoTime();
      List<?> want = (List<?>) t.parse(false, text, false, true, false);
      long t1 = System.nanoTime();
      List<?> got = (List<?>) t.parse(true, text, false, true, false);
      antlrNanos += t1 - t0;
      galopNanos += System.nanoTime() - t1;
      if (((List<?>) want.get(0)).stream().noneMatch(AntlrParserTest::isError)) {
        valid++;
      } else {
        errors++;
        want = (List<?>) t.parse(false, text, false, true, true);
        Object wantBail = t.parse(false, text, true, true, true);
        Object gotBail = t.parse(true, text, true, true, false);
        if (!wantBail.equals(gotBail)) {
          problems.add(brief + ": BailErrorStrategy:\n  ANTLR " + wantBail + "\n  galop " + gotBail);
        }
      }
      String wantFirst = wantFirst(want);
      String gotFirst = t.first(text);
      if (!wantFirst.equals(gotFirst)) {
        problems.add(brief + ": parse<Start>:\n  ANTLR " + Debug.cut(wantFirst, 600) + "\n  galop " + Debug.cut(gotFirst, 600));
      }
      // Without parse listeners galop builds the contexts as it parses where
      // the parse has no errors: the same tree and errors. It parses on a
      // thread of its own, so with buffers no other parse has grown.
      List<?> plain = t.parseAlone(text);
      List<Object> wantPlain = new ArrayList<>();
      List<Object> wantErrors = new ArrayList<>();
      for (Object e : (List<?>) want.get(0)) {
        if (isError(e)) {
          wantErrors.add(e);
        }
      }
      wantPlain.add(wantErrors);
      wantPlain.addAll(want.subList(1, want.size()));
      List<String> differ = new ArrayList<>();
      for (int i = 0; i < PARTS.length; i++) {
        if (!Objects.toString(plain.get(i)).equals(Objects.toString(wantPlain.get(i)))) {
          differ.add(PARTS[i]);
        }
      }
      if (!differ.isEmpty()) {
        problems.add(brief + ": without parse listeners, different " + String.join(", ", differ));
      }
      for (int i = 0; i < PARTS.length; i++) {
        Object w = want.get(i);
        Object g = got.get(i);
        if (Objects.toString(w).equals(Objects.toString(g))) {
          continue;
        }
        if (i == 0) {
          List<?> wl = (List<?>) w;
          List<?> gl = (List<?>) g;
          int k = 0;
          while (k < wl.size() && k < gl.size() && Objects.toString(wl.get(k)).equals(Objects.toString(gl.get(k)))) {
            k++;
          }
          w = wl.subList(k, Math.min(k + 3, wl.size()));
          g = gl.subList(k, Math.min(k + 3, gl.size()));
        } else if (i == 1) {
          List<Object> d = firstDiff((List<?>) w, (List<?>) g);
          w = d.get(0);
          g = d.get(1);
        }
        problems.add(brief + ": different " + PARTS[i] + ":\n  ANTLR " + Debug.cut(Objects.toString(w), 600) +
            "\n  galop " + Debug.cut(Objects.toString(g), 600));
        break;
      }
    }
    System.out.printf("%d inputs (%d valid, %d with errors), %d problems; ANTLR %.2fs, galop %.2fs%n", inputs.size(),
        valid, errors, problems.size(), antlrNanos / 1e9, galopNanos / 1e9);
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
