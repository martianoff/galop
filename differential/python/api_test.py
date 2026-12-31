"""The Python target's API as docs/api/python.md documents it.

It calls, on Calc.g4's parsers, every documented name of the native flavor's
modules (calc_lexer, calc_parser) and the antlr flavor's CalcGalopParser
module on ANTLR's lexer, and fails when one is renamed or removed or stops doing what
the reference says.
"""

import unittest

import antlr4
from antlr4.atn.LexerATNSimulator import LexerATNSimulator
from antlr4.error.ErrorListener import ErrorListener
from antlr4.error.Errors import ParseCancellationException
from antlr4.error.ErrorStrategy import BailErrorStrategy, DefaultErrorStrategy

import calc_lexer
import calc_parser
import CalcGalopParser as galop_module
from CalcGalopLexer import CalcGalopLexer
from CalcGalopParser import CalcGalopParser, CalcGalopSyntaxError
from CalcLexer import CalcLexer
from CalcParser import CalcParser

SRC = "x = 1; print x, 2;"


class LexerTest(unittest.TestCase):
    def test_lex(self):
        ts = calc_lexer.lex(SRC)
        self.assertIsInstance(ts, calc_lexer.Tokens)
        self.assertEqual(len(ts), 10)
        self.assertEqual(ts.types[-1], calc_lexer.EOF)
        self.assertEqual((ts.starts[0], ts.ends[0], ts.lines[0], ts.columns[0]), (0, 1, 1, 0))
        self.assertEqual(ts.src, SRC)
        self.assertFalse(ts.stopped)
        tok = ts.token(0)
        self.assertIsInstance(tok, calc_lexer.Token)
        self.assertEqual((tok.type, tok.start, tok.end, tok.line, tok.column), (calc_lexer.ID, 0, 1, 1, 0))
        self.assertEqual(ts.text(0), "x")
        # No channel of Calc.g4 holds tokens.
        self.assertEqual((ts.hidden, ts.hidden_before(1)), ([], []))
        self.assertEqual(calc_lexer.HiddenToken._fields, ("type", "start", "end", "line", "column", "channel", "next"))
        _ = ts.hidden_text
        self.assertEqual((calc_lexer.DEFAULT_CHANNEL, calc_lexer.HIDDEN_CHANNEL), (0, 1))
        self.assertEqual(calc_lexer.token_name(calc_lexer.ID), "ID")
        self.assertEqual(calc_lexer.token_name(calc_lexer.T__0), "'='")
        self.assertEqual(calc_lexer.LITERAL_NAMES[calc_lexer.T__0], "'='")
        self.assertEqual(calc_lexer.SYMBOLIC_NAMES[calc_lexer.ID], "ID")

    def test_positions_and_errors(self):
        at = calc_lexer.lex("y", line=3, column=7, mode=calc_lexer.DEFAULT_MODE)
        self.assertEqual(calc_lexer.DEFAULT_MODE, 0)
        self.assertEqual((at.lines[0], at.columns[0]), (3, 7))
        # Positions count code points: src[start:end] is a token's text.
        wide = calc_lexer.lex("\U0001f600 x = 1;")
        self.assertEqual(wide.errors[0].column, 0)
        self.assertEqual((wide.starts[0], wide.ends[0], wide.columns[0]), (2, 3, 2))
        self.assertEqual(wide.src[wide.starts[0]:wide.ends[0]], "x")
        bad = calc_lexer.lex("x = 1 # 2;")
        self.assertEqual(len(bad.errors), 1)
        err = bad.errors[0]
        self.assertIsInstance(err, calc_lexer.LexError)
        self.assertEqual((err.line, err.column, err.msg), (1, 6, "token recognition error at: '#'"))
        self.assertEqual(str(err), "line 1:6 token recognition error at: '#'")
        self.assertEqual(bad.error_at, [3])
        stop = calc_lexer.lex("x = 1 # 2;", stop_at_error=True)
        self.assertTrue(stop.stopped)
        self.assertEqual(stop.types[-1], calc_lexer.EOF)
        self.assertTrue(issubclass(calc_lexer.LexerModeError, Exception))


class ParserTest(unittest.TestCase):
    def test_tree(self):
        prog = calc_parser.parse_prog(calc_lexer.lex(SRC))
        self.assertIsInstance(prog, calc_parser.ProgNode)
        self.assertIsInstance(prog, calc_parser.Node)
        self.assertEqual((prog.rule, prog.rule_name, prog.alt), (calc_parser.RULE_prog, "prog", 0))
        self.assertEqual(calc_parser.RULE_NAMES[calc_parser.RULE_stat], "stat")
        # As in ANTLR, the root stops at the last token before EOF.
        self.assertEqual((prog.start, prog.stop), (0, 8))
        self.assertEqual(prog.child_count, 3)
        self.assertEqual(len(prog.children), 3)
        self.assertIs(prog.parent, None)
        self.assertEqual(prog.get_text(), "x=1;printx,2;<EOF>")
        self.assertEqual(
            prog.to_string_tree(),
            "(prog (stat x = (expr (term (factor (primary 1)))) ;) "
            "(stat print (expr (term (factor (primary x)))) , (expr (term (factor (primary 2)))) ;) <EOF>)",
        )
        self.assertIsNotNone(prog.tree)
        self.assertIsInstance(prog.index, int)
        self.assertEqual(len(prog.stat()), 2)

        assign = prog.stat(0)
        self.assertIsInstance(assign, calc_parser.AssignNode)
        self.assertIsInstance(assign, calc_parser.StatNode)
        self.assertEqual(assign.alt, calc_parser.ALT_Assign)
        self.assertEqual(calc_parser.ALT_NAMES[calc_parser.RULE_stat][assign.alt], "Assign")
        self.assertIsInstance(calc_parser.LABEL_stat_target, int)
        self.assertEqual(assign.get_child(0).get_text(), "x")
        self.assertIs(prog.get_child(5), None)
        self.assertEqual(assign.parent.index, prog.index)
        target = assign.target
        self.assertIsInstance(target, calc_parser.Terminal)
        self.assertEqual((target.type, target.text, target.line, target.column), (calc_lexer.ID, "x", 1, 0))
        self.assertEqual((target.index, target.is_error, target.to_string_tree()), (0, False, "x"))
        self.assertEqual(assign.ID().get_text(), "x")
        self.assertEqual(assign.value.get_text(), assign.expr().get_text())

        print_ = prog.stat(1)
        self.assertIsInstance(print_, calc_parser.PrintNode)
        self.assertEqual([a.get_text() for a in print_.args], ["x", "2"])
        self.assertEqual(print_.expr(1).get_text(), "2")
        self.assertEqual(prog.EOF().get_text(), "<EOF>")

        # A string is lexed first; one function per rule.
        self.assertEqual(calc_parser.parse_stat("y = 2;").get_text(), "y=2;")

    def test_errors_and_recovery(self):
        tokens = calc_lexer.lex("x = ; print 1 # ;")
        with self.assertRaises(calc_parser.ParseError) as caught:
            calc_parser.parse_prog(tokens)
        err = caught.exception
        self.assertEqual((err.line, err.column), (1, 4))
        self.assertEqual(err.msg, "mismatched input ';' expecting {'-', '(', ID, INT}")
        self.assertEqual((err.token, err.kind), (2, calc_parser.INPUT_MISMATCH))
        self.assertEqual(
            (calc_parser.NO_VIABLE_ALT, calc_parser.INPUT_MISMATCH, calc_parser.FAILED_PREDICATE), (1, 2, 3)
        )

        root, errors = calc_parser.parse_prog_with_recovery(tokens)
        self.assertEqual(len(root.stat()), 2)
        self.assertEqual(errors[0].msg, err.msg)
        e = errors[0]
        self.assertGreaterEqual(e.node, 0)
        self.assertEqual(len(e.expected), 4)
        _ = (e.kids, e.read, e.start, e.lexed)
        merged = calc_parser.merge_errors(tokens, root, errors)
        self.assertEqual(
            [str(m) for m in merged],
            [
                "line 1:4 mismatched input ';' expecting {'-', '(', ID, INT}",
                "line 1:14 token recognition error at: '#'",
            ],
        )

    def test_listener_and_visitor(self):
        prog = calc_parser.parse_prog("x = 1; y = 2; print x;")

        class Targets(calc_parser.CalcListener):
            def __init__(self):
                self.targets, self.rules, self.terminals = [], 0, 0

            def enterEveryRule(self, node):
                self.rules += 1

            def visitTerminal(self, node):
                self.terminals += 1

            def enterAssign(self, node):
                self.targets.append(node.target.text)

        listener = Targets()
        calc_parser.walk(listener, prog)
        self.assertEqual((listener.targets, listener.rules, listener.terminals), (["x", "y"], 16, 12))
        _ = (calc_parser.CalcListener.exitEveryRule, calc_parser.CalcListener.visitErrorNode)
        _ = (calc_parser.CalcListener.enterProg, calc_parser.CalcListener.exitProg)

        class Printer(calc_parser.CalcVisitor):
            def defaultResult(self):
                return ""

            def aggregateResult(self, aggregate, nextResult):
                return aggregate + nextResult

            def visitTerminal(self, node):
                return ""

            def visitAssign(self, node):
                return node.target.text + ";"

        self.assertEqual(Printer().visit(prog), "x;y;")
        v = calc_parser.CalcVisitor()
        _ = (v.visitChildren, v.visitErrorNode, v.shouldVisitNextChild, v.visitProg)


class Errors(ErrorListener):
    """Records the syntax errors a recognizer reports."""

    def __init__(self):
        self.msgs = []

    def syntaxError(self, recognizer, offendingSymbol, line, column, msg, e):
        self.msgs.append("line %d:%d %s" % (line, column, msg))


class ANTLRFlavorTest(unittest.TestCase):
    def test_parser(self):
        tokens = antlr4.CommonTokenStream(CalcLexer(antlr4.InputStream("x = ; print 1;")))
        parser = CalcGalopParser(tokens)
        self.assertIsInstance(parser, CalcParser)
        errors = Errors()
        parser.removeErrorListeners()
        parser.addErrorListener(errors)
        ctx = parser.prog()
        self.assertIsInstance(ctx, CalcParser.ProgContext)
        self.assertEqual(errors.msgs, ["line 1:4 mismatched input ';' expecting {'-', '(', ID, INT}"])
        self.assertEqual(len(ctx.stat()), 2)
        stat = CalcGalopParser(antlr4.CommonTokenStream(CalcLexer(antlr4.InputStream("y = 2;")))).stat()
        self.assertIsInstance(stat, CalcParser.AssignContext)

    def test_first_error(self):
        def parser(src):
            p = CalcGalopParser(antlr4.CommonTokenStream(CalcLexer(antlr4.InputStream(src))))
            p.removeErrorListeners()
            p.addErrorListener(errors)
            return p

        errors = Errors()
        prog = parser("x = 1; print x, 2;").parse_prog()
        self.assertIsInstance(prog, CalcParser.ProgContext)
        self.assertEqual(len(prog.stat()), 2)
        self.assertIsInstance(parser("y = 2;").parse_stat(), CalcParser.AssignContext)

        with self.assertRaises(CalcGalopSyntaxError) as caught:
            parser("x = ; print 1;").parse_prog()
        err = caught.exception
        self.assertIsInstance(err, Exception)
        self.assertEqual(err.msg, "mismatched input ';' expecting {'-', '(', ID, INT}")
        self.assertEqual((err.line, err.column, err.token.text), (1, 4, ";"))
        self.assertEqual(str(err), "line 1:4 mismatched input ';' expecting {'-', '(', ID, INT}")
        # Nothing reported to the error listeners.
        self.assertEqual(errors.msgs, [])

        # The lexer's errors, all of them, go to its error listeners first.
        lexer_errors = Errors()
        lexer = CalcLexer(antlr4.InputStream("x = # ; print 1 #;"))
        lexer.removeErrorListeners()
        lexer.addErrorListener(lexer_errors)
        with self.assertRaises(CalcGalopSyntaxError):
            CalcGalopParser(antlr4.CommonTokenStream(lexer)).parse_prog()
        self.assertEqual(
            lexer_errors.msgs,
            ["line 1:4 token recognition error at: '#'", "line 1:16 token recognition error at: '#'"],
        )

    def test_module_api(self):
        self.assertEqual(sorted(galop_module.__all__), ["CalcGalopParser", "CalcGalopSyntaxError"])
        # What the module uses only itself is private.
        for name in ("lex", "ParseError", "Tree", "Terminal", "Node", "merge_errors", "parse_prog"):
            self.assertFalse(hasattr(galop_module, name), name)


class ANTLRFlavorDifferencesTest(unittest.TestCase):
    """How the antlr flavor matches ANTLR's runtime (DESIGN.md, the Python
    parser, antlr flavor, and the Python lexer): the parser reads the token
    stream to EOF before it parses, then leaves it holding what ANTLR's parse
    reads, and an exception of the token source comes where ANTLR's parse
    would meet it; the lexer counts lines through a simulator put in its
    _interp, as ANTLR's does."""

    SRC = "x = 1; y = 2;"

    def test_stream_as_read(self):
        # stat() stops after "x = 1;". Both streams then hold the tokens
        # through the one after the statement, y.
        antlr_stream = antlr4.CommonTokenStream(CalcLexer(antlr4.InputStream(self.SRC)))
        antlr_stat = CalcParser(antlr_stream).stat()
        galop_lexer = CalcGalopLexer(antlr4.InputStream(self.SRC))
        galop_stream = antlr4.CommonTokenStream(galop_lexer)
        galop_stat = CalcGalopParser(galop_stream).stat()
        self.assertEqual(galop_stat.getText(), antlr_stat.getText())
        for stream in (antlr_stream, galop_stream):
            self.assertEqual((stream.index, len(stream.tokens), stream.tokens[-1].text), (4, 5, "y"))
        # Read on, the stream gets the rest of the tokens, and the lexer its
        # own nextToken back.
        antlr_stream.fill()
        galop_stream.fill()
        self.assertEqual([t.text for t in galop_stream.tokens], [t.text for t in antlr_stream.tokens])
        self.assertNotIn("nextToken", vars(galop_lexer))

    def test_token_source_exception(self):
        def limited(cls, limit):
            class Limited(cls):
                n = 0

                def nextToken(self):
                    self.n += 1
                    if self.n > limit:
                        raise RuntimeError("token limit %d" % limit)
                    return super().nextToken()

            return Limited(antlr4.InputStream(self.SRC))

        for parser_cls, lexer_cls in ((CalcParser, CalcLexer), (CalcGalopParser, CalcGalopLexer)):
            # stat() never asks for the sixth token, and reading on does.
            stream = antlr4.CommonTokenStream(limited(lexer_cls, 5))
            parser_cls(stream).stat()
            with self.assertRaisesRegex(RuntimeError, "token limit 5"):
                stream.fill()
            # prog() asks for the fourth, and raises before it reports the
            # syntax error at the end of the tokens before it.
            parser = parser_cls(antlr4.CommonTokenStream(limited(lexer_cls, 3)))
            errors = Errors()
            parser.removeErrorListeners()
            parser.addErrorListener(errors)
            with self.assertRaisesRegex(RuntimeError, "token limit 3"):
                parser.prog()
            self.assertEqual(errors.msgs, [], parser_cls.__name__)

    def test_set_up_after_the_parser(self):
        # Making a parser reads nothing: listeners put on the lexer after it,
        # and a stream set later, count, whatever the lexer.
        class Super(CalcGalopLexer):
            def nextToken(self):
                return super().nextToken()

        def heard(parser_cls, lexer_cls):
            errors = Errors()

            def stream_of(src):
                lexer = lexer_cls(antlr4.InputStream(src))
                return lexer, antlr4.CommonTokenStream(lexer)

            def listen(recognizer):
                recognizer.removeErrorListeners()
                recognizer.addErrorListener(errors)

            lexer, stream = stream_of("x = # ; print 1 #;")
            parser = parser_cls(stream)
            self.assertEqual((len(stream.tokens), lexer.inputStream.index), (0, 0), parser_cls.__name__)
            listen(lexer)
            listen(parser)
            trees = [parser.prog().getText()]
            lexer, stream = stream_of("y = # 2; z")
            parser.setTokenStream(stream)
            self.assertEqual(len(stream.tokens), 0, parser_cls.__name__)
            listen(lexer)
            trees.append(parser.prog().getText())
            return trees, errors.msgs

        want = heard(CalcParser, CalcLexer)
        self.assertEqual(len(want[1]), 5)
        for lexer_cls in (CalcGalopLexer, CalcLexer, Super):
            self.assertEqual(heard(CalcGalopParser, lexer_cls), want, lexer_cls.__name__)

    def test_interpreter_counts_lines(self):
        # An interpreter that counts a lone CR as a line break: both lexers
        # count lines through its consume.
        class CrLines(LexerATNSimulator):
            def consume(self, input):
                c = input.LA(1)
                if c == 10 or (c == 13 and input.LA(2) != 10):
                    self.line += 1
                    self.column = 0
                else:
                    self.column += 1
                input.consume()

        for cls, line in ((CalcLexer, 2), (CalcGalopLexer, 2)):
            lexer = cls(antlr4.InputStream("x\ry"))
            old = lexer._interp
            lexer._interp = CrLines(lexer, old.atn, old.decisionToDFA, old.sharedContextCache)
            self.assertEqual(lexer.getAllTokens()[1].line, line, cls.__name__)


def recording(base):
    """A subclass of the strategy base that records which of its methods the
    parser calls, each once, in the order first called."""

    class Recording(base):
        def __init__(self):
            super().__init__()
            self.calls = []

        def note(self, name):
            if name not in self.calls:
                self.calls.append(name)

        def sync(self, recognizer):
            self.note("sync")
            super().sync(recognizer)

        def reportError(self, recognizer, e):
            self.note("reportError")
            super().reportError(recognizer, e)

        def recover(self, recognizer, e):
            self.note("recover")
            super().recover(recognizer, e)

        def recoverInline(self, recognizer):
            self.note("recoverInline")
            return super().recoverInline(recognizer)

    return Recording


class ANTLRFlavorStrategyTest(unittest.TestCase):
    """A documented difference from ANTLR's runtime (DESIGN.md, the Python
    parser, antlr flavor): the rule methods recover as ANTLR's default error
    strategy does whatever strategy the parser has, so a strategy of the
    program's own is not called, a subclass of DefaultErrorStrategy included;
    and under a BailErrorStrategy, or a subclass, the parse raises ANTLR's
    ParseCancellationException without calling the strategy."""

    ERRS = ["line 1:4 mismatched input ';' expecting {'-', '(', ID, INT}"]
    NO_VIABLE = ["line 1:4 no viable alternative at input ';'"]

    def run_with(self, cls, src, base):
        """Parses src with parser class cls under a recording subclass of base:
        the errors heard, whether the parse was cancelled, and the calls."""
        lexer = CalcLexer(antlr4.InputStream(src))
        lexer.removeErrorListeners()
        parser = cls(antlr4.CommonTokenStream(lexer))
        errors = Errors()
        parser.removeErrorListeners()
        parser.addErrorListener(errors)
        parser._errHandler = recording(base)()
        cancelled = False
        try:
            parser.prog()
        except ParseCancellationException:
            cancelled = True
        return errors.msgs, cancelled, parser._errHandler.calls

    def test_own_strategy(self):
        src = "x = ; print 1;"
        self.assertEqual(self.run_with(CalcParser, src, DefaultErrorStrategy), (self.ERRS, False, ["sync", "reportError", "recover"]))
        self.assertEqual(self.run_with(CalcGalopParser, src, DefaultErrorStrategy), (self.ERRS, False, []))
        self.assertEqual(self.run_with(CalcGalopParser, "x = 1; print 1;", DefaultErrorStrategy), ([], False, []))

    def test_bail_strategy(self):
        # A failed prediction: reported, then cancelled; a failed match:
        # cancelled unreported.
        src = "x = ; print 1;"
        self.assertEqual(self.run_with(CalcParser, src, BailErrorStrategy), (self.NO_VIABLE, True, ["sync", "reportError", "recover"]))
        self.assertEqual(self.run_with(CalcGalopParser, src, BailErrorStrategy), (self.NO_VIABLE, True, []))
        src = "x = 1 print 1;"
        self.assertEqual(self.run_with(CalcParser, src, BailErrorStrategy), ([], True, ["sync", "recoverInline", "recover"]))
        self.assertEqual(self.run_with(CalcGalopParser, src, BailErrorStrategy), ([], True, []))


if __name__ == "__main__":
    unittest.main()
