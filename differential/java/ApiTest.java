package galopdiff;

import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Objects;

import org.antlr.v4.runtime.ANTLRErrorStrategy;
import org.antlr.v4.runtime.BailErrorStrategy;
import org.antlr.v4.runtime.BaseErrorListener;
import org.antlr.v4.runtime.CharStream;
import org.antlr.v4.runtime.CharStreams;
import org.antlr.v4.runtime.CommonTokenStream;
import org.antlr.v4.runtime.DefaultErrorStrategy;
import org.antlr.v4.runtime.Lexer;
import org.antlr.v4.runtime.Parser;
import org.antlr.v4.runtime.RecognitionException;
import org.antlr.v4.runtime.Recognizer;
import org.antlr.v4.runtime.Token;
import org.antlr.v4.runtime.TokenFactory;
import org.antlr.v4.runtime.TokenSource;
import org.antlr.v4.runtime.atn.LexerATNSimulator;
import org.antlr.v4.runtime.misc.ParseCancellationException;

import galopgen.CalcLexer;
import galopgen.CalcParser;
import galopgen.CalcParser.AssignNode;
import galopgen.CalcParser.ExprNode;
import galopgen.CalcParser.Node;
import galopgen.CalcParser.ParseError;
import galopgen.CalcParser.PrintNode;
import galopgen.CalcParser.ProgNode;
import galopgen.CalcParser.Recovered;
import galopgen.CalcParser.StatNode;
import galopgen.CalcParser.Terminal;

/**
 * The Java target's API as docs/api/java.md documents it, called on Calc.g4's
 * classes: every documented name and signature of the native flavor, and the
 * antlr flavor's constructors, rule methods and parse&lt;Rule&gt; methods. It
 * does not compile when a documented name is renamed or removed, and fails
 * when one stops doing what the reference says.
 */
public final class ApiTest {
    private static final String SRC = "x = 1; print x, 2;";

    private ApiTest() {}

    public static void main(String[] args) {
        lexer();
        parser();
        errors();
        listenerAndVisitor();
        antlrFlavor();
        antlrFlavorDifferences();
        antlrFlavorStrategies();
        System.out.println("ApiTest: ok");
    }

    private static void same(Object got, Object want, String what) {
        if (!Objects.equals(got, want)) {
            throw new AssertionError(what + ": got " + got + ", want " + want);
        }
    }

    private static void lexer() {
        CalcLexer.Tokens ts = CalcLexer.lex(SRC);
        same(ts.length(), 10, "length");
        same(ts.types[9], CalcLexer.EOF, "EOF");
        same(Arrays.asList(ts.starts[0], ts.ends[0], ts.lines[0], ts.columns[0]), Arrays.asList(0, 1, 1, 0), "positions");
        same(ts.src, SRC, "src");
        same(ts.stopped, false, "stopped");
        CalcLexer.Token tok = ts.token(0);
        same(Arrays.asList(tok.type, tok.start, tok.end, tok.line, tok.column), Arrays.asList(CalcLexer.ID, 0, 1, 1, 0), "token");
        same(ts.text(0), "x", "text");
        // No channel of Calc.g4 holds tokens.
        List<CalcLexer.HiddenToken> hidden = ts.hiddenBefore(1);
        same(ts.hidden.size() + hidden.size(), 0, "hidden");
        for (int i = 0; i < ts.hidden.size(); i++) {
            CalcLexer.HiddenToken h = ts.hidden.get(i);
            same(ts.hiddenText(i), ts.src.substring(h.start, h.end), "hiddenText " + h.channel + " " + h.next);
        }
        same(Arrays.asList(CalcLexer.DEFAULT_CHANNEL, CalcLexer.HIDDEN_CHANNEL), Arrays.asList(0, 1), "channels");
        same(CalcLexer.tokenName(CalcLexer.ID), "ID", "tokenName");
        same(CalcLexer.tokenName(CalcLexer.T__0), "'='", "tokenName literal");
        same(CalcLexer.LITERAL_NAMES.get(CalcLexer.T__0), "'='", "LITERAL_NAMES");
        same(CalcLexer.SYMBOLIC_NAMES.get(CalcLexer.ID), "ID", "SYMBOLIC_NAMES");

        CalcLexer.Tokens at = CalcLexer.lex("y", 3, 7, CalcLexer.DEFAULT_MODE, false);
        same(Arrays.asList(at.lines[0], at.columns[0], CalcLexer.DEFAULT_MODE), Arrays.asList(3, 7, 0), "line and column");
        // Spans are string (UTF-16) indexes, columns code points: U+1F600 is
        // two chars and one column.
        CalcLexer.Tokens wide = CalcLexer.lex("\uD83D\uDE00 y");
        same(Arrays.asList(wide.errors.get(0).column, wide.starts[0], wide.columns[0]), Arrays.asList(0, 3, 2), "positions past the BMP");
        CalcLexer.Tokens bad = CalcLexer.lex("x = 1 # 2;");
        CalcLexer.LexError err = bad.errors.get(0);
        same(Arrays.asList(bad.errors.size(), err.line, err.column), Arrays.asList(1, 1, 6), "LexError");
        same(err.msg, "token recognition error at: '#'", "msg");
        same(err.toString(), "line 1:6 token recognition error at: '#'", "toString");
        same(Arrays.toString(bad.errorAt), "[3]", "errorAt");
        CalcLexer.Tokens stop = CalcLexer.lex("x = 1 # 2;", 1, 0, 0, true);
        same(stop.stopped, true, "stopAtError");
        same(stop.types[stop.length() - 1], CalcLexer.EOF, "stopAtError EOF");
        RuntimeException modeError = (CalcLexer.LexerModeError) null;
        same(modeError, null, "LexerModeError");
    }

    private static void parser() {
        ProgNode prog = CalcParser.parseProg(CalcLexer.lex(SRC));
        Node node = prog;
        same(Arrays.asList(node.rule(), node.alt()), Arrays.asList(CalcParser.RULE_prog, 0), "rule");
        same(prog.ruleName(), "prog", "ruleName");
        same(CalcParser.RULE_NAMES.get(CalcParser.RULE_stat), "stat", "RULE_NAMES");
        // As in ANTLR, the root stops at the last token before EOF.
        same(Arrays.asList(prog.start(), prog.stop(), prog.childCount(), prog.children().size()), Arrays.asList(0, 8, 3, 3), "span");
        same(prog.parent(), null, "parent");
        same(prog.getChild(5), null, "getChild");
        same(prog.getText(), "x=1;printx,2;<EOF>", "getText");
        same(prog.toStringTree(),
                "(prog (stat x = (expr (term (factor (primary 1)))) ;) "
                        + "(stat print (expr (term (factor (primary x)))) , (expr (term (factor (primary 2)))) ;) <EOF>)",
                "toStringTree");
        CalcParser.Tree tree = prog.tree;
        same(tree.node(prog.index).getText(), prog.getText(), "tree and index");
        same(tree.tokens.length(), 10, "tree.tokens");

        List<StatNode> stats = prog.stat();
        same(stats.size(), 2, "stat()");
        AssignNode assign = (AssignNode) prog.stat(0);
        same(Arrays.asList(assign.alt(), CalcParser.ALT_Assign), Arrays.asList(1, 1), "alt");
        same(CalcParser.ALT_NAMES.get(CalcParser.RULE_stat).get(assign.alt()), "Assign", "ALT_NAMES");
        same(CalcParser.LABEL_stat_target > 0, true, "LABEL_stat_target");
        same(assign.parent().index, prog.index, "parent");
        Terminal target = assign.target();
        same(Arrays.asList(target.type(), target.line(), target.column(), target.index), Arrays.asList(CalcLexer.ID, 1, 0, 0), "Terminal");
        same(target.getText() + target.toStringTree() + target.isError, "xxfalse", "Terminal text");
        same(assign.ID().getText(), "x", "ID()");
        ExprNode value = assign.value();
        same(value.getText(), assign.expr().getText(), "value()");

        PrintNode print = (PrintNode) prog.stat(1);
        List<String> args = new ArrayList<>();
        for (ExprNode a : print.args()) {
            args.add(a.getText());
        }
        same(args, Arrays.asList("x", "2"), "args()");
        same(print.expr(1).getText(), "2", "expr(i)");
        same(print.expr().size(), 2, "expr()");
        same(prog.EOF().getText(), "<EOF>", "EOF()");
        same(CalcParser.parseProg(SRC).getText(), prog.getText(), "parseProg(String)");
        same(CalcParser.parseStat("y = 2;").getText(), "y=2;", "parseStat");
    }

    private static void errors() {
        CalcLexer.Tokens tokens = CalcLexer.lex("x = ; print 1 # ;");
        ParseError err = null;
        try {
            CalcParser.parseProg(tokens);
        } catch (ParseError e) {
            err = e;
        }
        if (err == null) {
            throw new AssertionError("parseProg: no ParseError");
        }
        same(Arrays.asList(err.line, err.column, err.token, err.kind()), Arrays.asList(1, 4, 2, CalcParser.INPUT_MISMATCH), "ParseError");
        same(err.msg, "mismatched input ';' expecting {'-', '(', ID, INT}", "msg");
        same(err.start <= err.read, true, "start and read");
        same(Arrays.asList(CalcParser.NO_VIABLE_ALT, CalcParser.INPUT_MISMATCH, CalcParser.FAILED_PREDICATE), Arrays.asList(1, 2, 3), "kinds");

        Recovered<ProgNode> recovered = CalcParser.parseProgWithRecovery(tokens);
        same(recovered.root.stat().size(), 2, "root");
        same(recovered.errors.size(), 1, "errors");
        same(recovered.errors.get(0).msg, err.msg, "errors' msg");
        same(CalcParser.parseProgWithRecovery("x = ;").errors.size(), 1, "parseProgWithRecovery(String)");
        List<String> merged = new ArrayList<>();
        for (ParseError e : CalcParser.mergeErrors(recovered)) {
            merged.add(e.line + ":" + e.column + " " + e.msg);
        }
        same(merged, Arrays.asList("1:4 mismatched input ';' expecting {'-', '(', ID, INT}", "1:14 token recognition error at: '#'"), "mergeErrors");
    }

    /** Targets records the assignments' targets and counts what it walks. */
    private static final class Targets extends CalcParser.CalcListener {
        final List<String> targets = new ArrayList<>();
        int rules;
        int terminals;

        @Override
        public void enterEveryRule(Node node) {
            rules++;
        }

        @Override
        public void visitTerminal(Terminal node) {
            terminals++;
        }

        @Override
        public void enterAssign(AssignNode node) {
            targets.add(node.target().getText());
        }
    }

    /** Printer gives the assignments' targets. */
    private static final class Printer extends CalcParser.CalcVisitor<String> {
        @Override
        protected String defaultResult() {
            return "";
        }

        @Override
        protected String aggregateResult(String aggregate, String nextResult) {
            return aggregate + nextResult;
        }

        @Override
        protected boolean shouldVisitNextChild(Node node, String currentResult) {
            return true;
        }

        @Override
        public String visitTerminal(Terminal node) {
            return "";
        }

        @Override
        public String visitAssign(AssignNode node) {
            return node.target().getText() + ";";
        }
    }

    private static void listenerAndVisitor() {
        ProgNode prog = CalcParser.parseProg("x = 1; y = 2; print x;");
        Targets listener = new Targets();
        CalcParser.walk(listener, prog);
        same(listener.targets, Arrays.asList("x", "y"), "listener");
        same(Arrays.asList(listener.rules, listener.terminals), Arrays.asList(16, 12), "listener counts");
        CalcParser.CalcListener base = new CalcParser.CalcListener();
        base.exitEveryRule(prog);
        base.enterProg(prog);
        base.exitProg(prog);
        base.visitErrorNode(prog.EOF());
        Printer printer = new Printer();
        same(printer.visit(prog), "x;y;", "visit");
        same(printer.visit(prog.EOF()), "", "visit(Terminal)");
        same(printer.visitChildren(prog), "x;y;", "visitChildren");
        same(printer.visitProg(prog), "x;y;", "visitProg");
        same(printer.visitErrorNode(prog.EOF()), "", "visitErrorNode");
    }

    /** Errors records the syntax errors a recognizer reports. */
    private static final class Errors extends BaseErrorListener {
        final List<String> msgs = new ArrayList<>();

        @Override
        public void syntaxError(Recognizer<?, ?> recognizer, Object offendingSymbol, int line, int column, String msg,
                RecognitionException e) {
            msgs.add("line " + line + ":" + column + " " + msg);
        }
    }

    private static void antlrFlavor() {
        Lexer lexer = new antlrflavor.CalcGalopLexer(CharStreams.fromString("x = ; print 1;"));
        antlrflavor.CalcGalopParser parser = new antlrflavor.CalcGalopParser(new CommonTokenStream(lexer));
        Parser asParser = parser;
        Errors errors = new Errors();
        asParser.removeErrorListeners();
        asParser.addErrorListener(errors);
        antlrflavor.CalcParser.ProgContext prog = parser.prog();
        same(errors.msgs, Arrays.asList("line 1:4 mismatched input ';' expecting {'-', '(', ID, INT}"), "errors");
        same(prog.stat().size(), 2, "prog()");
        antlrflavor.CalcParser.StatContext stat = new antlrflavor.CalcGalopParser(
                new CommonTokenStream(new antlrflavor.CalcGalopLexer(CharStreams.fromString("y = 2;")))).stat();
        same(stat instanceof antlrflavor.CalcParser.AssignContext, true, "stat()");

        // parse<Rule>: the first syntax error ANTLR reports, thrown, and the
        // parser's error listeners hear nothing.
        antlrflavor.CalcGalopParser first = new antlrflavor.CalcGalopParser(
                new CommonTokenStream(new antlrflavor.CalcGalopLexer(CharStreams.fromString("x = ; print 1 +;"))));
        Errors heard = new Errors();
        first.removeErrorListeners();
        first.addErrorListener(heard);
        antlrflavor.CalcGalopParser.SyntaxError err = null;
        try {
            first.parseProg();
        } catch (antlrflavor.CalcGalopParser.SyntaxError e) {
            err = e;
        }
        if (err == null) {
            throw new AssertionError("parseProg: no SyntaxError");
        }
        same(Arrays.asList(err.line, err.column, err.token.getText()), Arrays.asList(1, 4, ";"), "SyntaxError");
        same(err.msg, "mismatched input ';' expecting {'-', '(', ID, INT}", "SyntaxError.msg");
        same(err.getMessage(), "line 1:4 " + err.msg, "SyntaxError.getMessage");
        same(err.getCause() instanceof RecognitionException, true, "SyntaxError.getCause");
        same(heard.msgs.size(), 0, "parseProg's listeners");
        same(first.getErrorListeners().size(), 1, "parseProg restores the listeners");
        antlrflavor.CalcParser.StatContext parsed = new antlrflavor.CalcGalopParser(
                new CommonTokenStream(new antlrflavor.CalcGalopLexer(CharStreams.fromString("y = 2;")))).parseStat();
        same(parsed.getText(), "y=2;", "parseStat");
    }

    // antlrFlavorDifferences checks, against ANTLR's parser, how far the
    // antlr flavor's parser leaves the token stream read and where an
    // exception the token source throws comes out (DESIGN.md, the Java
    // antlr flavor), and that the lexer counts lines through an interpreter
    // set with setInterpreter, as ANTLR's does.
    private static void antlrFlavorDifferences() {
        // stat() stops after "x = 1;": the stream holds the tokens through
        // the one after the statement, y, and reads the rest on demand.
        String src = "x = 1; y = 2;";
        CommonTokenStream antlrStream = new CommonTokenStream(new antlrflavor.CalcLexer(CharStreams.fromString(src)));
        antlrflavor.CalcParser.StatContext antlrStat = new antlrflavor.CalcParser(antlrStream).stat();
        CommonTokenStream galopStream = new CommonTokenStream(new antlrflavor.CalcGalopLexer(CharStreams.fromString(src)));
        Lexer galopSource = (Lexer) galopStream.getTokenSource();
        antlrflavor.CalcParser.StatContext galopStat = new antlrflavor.CalcGalopParser(galopStream).stat();
        same(galopStat.getText(), antlrStat.getText(), "stat()");
        same(Arrays.asList(antlrStream.index(), antlrStream.size(), antlrStream.get(antlrStream.size() - 1).getText()),
                Arrays.asList(4, 5, "y"), "ANTLR's stream after stat()");
        same(Arrays.asList(galopStream.index(), galopStream.size(), galopStream.get(galopStream.size() - 1).getText()),
                Arrays.asList(4, 5, "y"), "galop's stream after stat()");
        antlrStream.fill();
        galopStream.fill();
        same(galopStream.getTokens().toString(), antlrStream.getTokens().toString(), "the stream filled after stat()");
        same(galopStream.getTokenSource() == galopSource, true, "the stream's own token source, once it has read the rest");

        // A token source that throws at its sixth token: stat() never asks
        // for it, and the stream meets the exception when it reads on.
        same(limitedStat(false, src, 5), "token limit 5", "ANTLR: the limit, after stat(), filling the stream");
        same(limitedStat(true, src, 5), "token limit 5", "galop: the limit, after stat(), filling the stream");

        // A parse listener that throws past depth 6 and a source that throws
        // past 9 tokens, then past 2: whichever ANTLR's parse meets first
        // comes out.
        String deep = "print ((((((((1))))))));";
        same(deepProg(true, deep, 9), deepProg(false, deep, 9), "a listener before the token limit");
        same(deepProg(true, deep, 2), deepProg(false, deep, 2), "the token limit before a listener");
        same(deepProg(false, deep, 9), "too deep", "ANTLR's listener first");
        same(deepProg(false, deep, 2), "token limit 2", "ANTLR's limit first");

        // Making a parser reads nothing: listeners put on the lexer after it,
        // and a stream set later, count, whatever the lexer.
        List<String> want = setUpAfter(false, antlrflavor.CalcLexer::new);
        same(want.size(), 7, "ANTLR's parser, set up after it was made");
        same(setUpAfter(true, antlrflavor.CalcGalopLexer::new), want, "galop's lexer, set up after the parser");
        same(setUpAfter(true, antlrflavor.CalcLexer::new), want, "ANTLR's lexer, set up after galop's parser");
        same(setUpAfter(true, (in) -> new antlrflavor.CalcGalopLexer(in) {
            @Override
            public Token nextToken() {
                return super.nextToken();
            }
        }), want, "a lexer's subclass, set up after the parser");

        // An interpreter that counts a lone CR as a line break: both lexers
        // count lines through its consume.
        Lexer antlrLexer = new antlrflavor.CalcLexer(CharStreams.fromString("x\ry"));
        antlrLexer.setInterpreter(new CrLines(antlrLexer));
        same(antlrLexer.getAllTokens().get(1).getLine(), 2, "ANTLR's lexer with CrLines");
        Lexer galopLexer = new antlrflavor.CalcGalopLexer(CharStreams.fromString("x\ry"));
        galopLexer.setInterpreter(new CrLines(galopLexer));
        same(galopLexer.getAllTokens().get(1).getLine(), 2, "galop's lexer with CrLines");
    }

    // setUpAfter is what a program that sets the lexer and the stream up after
    // it makes the parser gets of two inputs: the errors, in order, and the
    // trees' text.
    private static List<String> setUpAfter(boolean galop, java.util.function.Function<org.antlr.v4.runtime.CharStream, Lexer> lexers) {
        Errors errors = new Errors();
        Parser parser = null;
        for (String src : Arrays.asList("x = # ; print 1 #;", "y = # 2; z")) {
            Lexer lexer = lexers.apply(CharStreams.fromString(src));
            CommonTokenStream stream = new CommonTokenStream(lexer);
            if (parser == null) {
                parser = galop ? new antlrflavor.CalcGalopParser(stream) : new antlrflavor.CalcParser(stream);
                parser.removeErrorListeners();
                parser.addErrorListener(errors);
            } else {
                parser.setTokenStream(stream);
            }
            same(Arrays.asList(stream.size(), lexer.getInputStream().index()), Arrays.asList(0, 0), "tokens read before a rule's method");
            lexer.removeErrorListeners();
            lexer.addErrorListener(errors);
            errors.msgs.add((galop ? ((antlrflavor.CalcGalopParser) parser).prog() : ((antlrflavor.CalcParser) parser).prog()).getText());
        }
        return errors.msgs;
    }

    // Recording is a DefaultErrorStrategy that records which of its methods
    // the parser calls, each once, in the order first called.
    private static final class Recording extends DefaultErrorStrategy {
        final List<String> calls = new ArrayList<>();

        void note(String name) {
            if (!calls.contains(name)) {
                calls.add(name);
            }
        }

        @Override
        public void sync(Parser recognizer) {
            note("sync");
            super.sync(recognizer);
        }

        @Override
        public void reportError(Parser recognizer, RecognitionException e) {
            note("reportError");
            super.reportError(recognizer, e);
        }

        @Override
        public void recover(Parser recognizer, RecognitionException e) {
            note("recover");
            super.recover(recognizer, e);
        }

        @Override
        public Token recoverInline(Parser recognizer) {
            note("recoverInline");
            return super.recoverInline(recognizer);
        }
    }

    // RecordingBail is a BailErrorStrategy that records its calls as
    // Recording does.
    private static final class RecordingBail extends BailErrorStrategy {
        final List<String> calls = new ArrayList<>();

        void note(String name) {
            if (!calls.contains(name)) {
                calls.add(name);
            }
        }

        @Override
        public void sync(Parser recognizer) {
            note("sync");
            super.sync(recognizer);
        }

        @Override
        public void reportError(Parser recognizer, RecognitionException e) {
            note("reportError");
            super.reportError(recognizer, e);
        }

        @Override
        public void recover(Parser recognizer, RecognitionException e) {
            note("recover");
            super.recover(recognizer, e);
        }

        @Override
        public Token recoverInline(Parser recognizer) {
            note("recoverInline");
            return super.recoverInline(recognizer);
        }
    }

    // strategyRun parses src with ANTLR's parser or galop's under strategy:
    // the errors heard, whether the parse was cancelled, and the strategy's
    // calls.
    private static List<Object> strategyRun(boolean galop, String src, ANTLRErrorStrategy strategy, List<String> calls) {
        Lexer lexer = new antlrflavor.CalcLexer(CharStreams.fromString(src));
        lexer.removeErrorListeners();
        CommonTokenStream tokens = new CommonTokenStream(lexer);
        Errors errors = new Errors();
        boolean cancelled = false;
        try {
            if (galop) {
                antlrflavor.CalcGalopParser p = new antlrflavor.CalcGalopParser(tokens);
                p.removeErrorListeners();
                p.addErrorListener(errors);
                p.setErrorHandler(strategy);
                p.prog();
            } else {
                antlrflavor.CalcParser p = new antlrflavor.CalcParser(tokens);
                p.removeErrorListeners();
                p.addErrorListener(errors);
                p.setErrorHandler(strategy);
                p.prog();
            }
        } catch (ParseCancellationException e) {
            cancelled = true;
        }
        return Arrays.asList(errors.msgs, cancelled, calls);
    }

    // antlrFlavorStrategies pins a documented difference from ANTLR's runtime
    // (DESIGN.md, the Java antlr flavor): the rule methods recover as ANTLR's
    // default error strategy does whatever strategy the parser has, so a
    // strategy of the program's own is not called, a subclass of
    // DefaultErrorStrategy included; and a BailErrorStrategy, or a subclass,
    // gets the calls that throw (its recover, or its recoverInline for a
    // failed match), not the others.
    private static void antlrFlavorStrategies() {
        String src = "x = ; print 1;";
        List<String> errs = Arrays.asList("line 1:4 mismatched input ';' expecting {'-', '(', ID, INT}");
        Recording mine = new Recording();
        same(strategyRun(false, src, mine, mine.calls),
                Arrays.asList(errs, false, Arrays.asList("sync", "reportError", "recover")), "ANTLR's parser with its own strategy");
        mine = new Recording();
        same(strategyRun(true, src, mine, mine.calls), Arrays.asList(errs, false, Arrays.asList()), "galop's parser with its own strategy");
        mine = new Recording();
        same(strategyRun(true, "x = 1; print 1;", mine, mine.calls),
                Arrays.asList(Arrays.asList(), false, Arrays.asList()), "galop's parser with its own strategy, valid input");

        // A failed prediction is reported and the strategy's recover cancels;
        // a failed match cancels in its recoverInline.
        List<String> noViable = Arrays.asList("line 1:4 no viable alternative at input ';'");
        RecordingBail bail = new RecordingBail();
        same(strategyRun(false, src, bail, bail.calls),
                Arrays.asList(noViable, true, Arrays.asList("sync", "reportError", "recover")), "ANTLR's parser, failed prediction under bail");
        bail = new RecordingBail();
        same(strategyRun(true, src, bail, bail.calls),
                Arrays.asList(noViable, true, Arrays.asList("recover")), "galop's parser, failed prediction under bail");
        bail = new RecordingBail();
        same(strategyRun(false, "x = 1 print 1;", bail, bail.calls),
                Arrays.asList(Arrays.asList(), true, Arrays.asList("sync", "recoverInline")), "ANTLR's parser, failed match under bail");
        bail = new RecordingBail();
        same(strategyRun(true, "x = 1 print 1;", bail, bail.calls),
                Arrays.asList(Arrays.asList(), true, Arrays.asList("recoverInline")), "galop's parser, failed match under bail");
    }

    // limitedStat parses src as stat() with galop's classes or ANTLR's, from a
    // source that throws past max tokens, then fills the stream; it returns
    // the exception's message.
    private static String limitedStat(boolean galop, String src, int max) {
        Lexer lexer = galop ? new antlrflavor.CalcGalopLexer(CharStreams.fromString(src)) : new antlrflavor.CalcLexer(CharStreams.fromString(src));
        CommonTokenStream stream = new CommonTokenStream(new Limited(lexer, max));
        try {
            if (galop) {
                new antlrflavor.CalcGalopParser(stream).stat();
            } else {
                new antlrflavor.CalcParser(stream).stat();
            }
        } catch (IllegalStateException e) {
            return "during stat(): " + e.getMessage();
        }
        try {
            stream.fill();
        } catch (IllegalStateException e) {
            return e.getMessage();
        }
        return "no exception";
    }

    // deepProg parses src as prog() with galop's classes or ANTLR's, from a
    // source that throws past max tokens, with a parse listener that throws
    // in a rule nested more than 6 deep; it returns the message of what was
    // thrown.
    private static String deepProg(boolean galop, String src, int max) {
        Lexer lexer = galop ? new antlrflavor.CalcGalopLexer(CharStreams.fromString(src)) : new antlrflavor.CalcLexer(CharStreams.fromString(src));
        CommonTokenStream stream = new CommonTokenStream(new Limited(lexer, max));
        Parser p = galop ? new antlrflavor.CalcGalopParser(stream) : new antlrflavor.CalcParser(stream);
        p.addParseListener(new org.antlr.v4.runtime.tree.ParseTreeListener() {
            @Override
            public void visitTerminal(org.antlr.v4.runtime.tree.TerminalNode node) {}

            @Override
            public void visitErrorNode(org.antlr.v4.runtime.tree.ErrorNode node) {}

            @Override
            public void enterEveryRule(org.antlr.v4.runtime.ParserRuleContext ctx) {
                if (ctx.depth() > 6) {
                    throw new IllegalStateException("too deep");
                }
            }

            @Override
            public void exitEveryRule(org.antlr.v4.runtime.ParserRuleContext ctx) {}
        });
        try {
            if (galop) {
                ((antlrflavor.CalcGalopParser) p).prog();
            } else {
                ((antlrflavor.CalcParser) p).prog();
            }
        } catch (IllegalStateException e) {
            return e.getMessage();
        }
        return "no exception";
    }

    // Limited hands out its source's tokens and throws at the one past max.
    private static final class Limited implements TokenSource {
        private final TokenSource source;
        private final int max;
        private int n;

        Limited(TokenSource source, int max) {
            this.source = source;
            this.max = max;
        }

        @Override
        public Token nextToken() {
            if (++n > max) {
                throw new IllegalStateException("token limit " + max);
            }
            return source.nextToken();
        }

        @Override
        public int getLine() {
            return source.getLine();
        }

        @Override
        public int getCharPositionInLine() {
            return source.getCharPositionInLine();
        }

        @Override
        public CharStream getInputStream() {
            return source.getInputStream();
        }

        @Override
        public String getSourceName() {
            return source.getSourceName();
        }

        @Override
        public void setTokenFactory(TokenFactory<?> factory) {
            source.setTokenFactory(factory);
        }

        @Override
        public TokenFactory<?> getTokenFactory() {
            return source.getTokenFactory();
        }
    }

    // CrLines counts a CR not followed by LF as a line break too.
    private static final class CrLines extends LexerATNSimulator {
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
}
