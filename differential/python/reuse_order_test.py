"""Checks that what galop's Python parsers make of an input does not depend on
what the process parsed before.

Usage: reuse_order_test.py <answers>, where the file lists rules, inputs and
ANTLR's answers in a fresh process (//differential/reuse:fallback_answers.txt).
Both flavors parse them in one process, in the file's order, where pairs that
once went wrong come first, and then in random orders. Each answer must be
ANTLR's every time.
"""

import gc
import random
import sys
import unittest

from antlr4 import CommonTokenStream, InputStream
from antlr4.error.ErrorListener import ErrorListener
from antlr4.error.Errors import ParseCancellationException
from antlr4.error.ErrorStrategy import BailErrorStrategy
from python.runfiles import runfiles

import fallback_lexer
import fallback_parser
from FallbackGalopParser import FallbackGalopParser
from FallbackLexer import FallbackLexer

ORDERS = 5


class Counter(ErrorListener):
    def __init__(self):
        self.n = 0

    def syntaxError(self, *args):
        self.n += 1


def native(rule, text):
    try:
        return getattr(fallback_parser, "parse_" + rule)(fallback_lexer.lex(text)).to_string_tree()
    except fallback_parser.ParseError as e:
        return str(e) if "galop:" in str(e) else "error"


def recovering(rule, text):
    root, errors = getattr(fallback_parser, "parse_" + rule + "_with_recovery")(fallback_lexer.lex(text))
    return "error" if errors else root.to_string_tree()


def antlr_flavor(rule, text):
    p = FallbackGalopParser(CommonTokenStream(FallbackLexer(InputStream(text))))
    errors = Counter()
    p.removeErrorListeners()
    p.addErrorListener(errors)
    tree = getattr(p, rule)()
    return "error" if errors.n else tree.toStringTree(recog=p)


def fresh():
    """Empties the prediction states, as in a fresh process."""
    fallback_parser._DFAS[:] = [fallback_parser._DFA() for _ in fallback_parser._DEC_STATE]
    fallback_parser._full_clear()


class ReuseOrderTest(unittest.TestCase):
    def check(self, parse, orders=ORDERS + 1):
        for seed in range(orders):
            rows = ROWS[:]
            if seed:
                random.Random(seed).shuffle(rows)
            wrong = [(r, q, want, got) for r, q, want in rows for got in [parse(r, q)] if got != want]
            self.assertEqual(wrong[:5], [], "%d of %d answers in order %d" % (len(wrong), len(rows), seed))

    def test_native(self):
        self.check(native)

    def test_recovering(self):
        self.check(recovering)

    def test_antlr_flavor(self):
        self.check(antlr_flavor)

    def test_limit_does_not_change_answers(self):
        """How much a fallback's check may build decides only whether a walk
        has to answer: with 0 nearly always, without a limit hardly ever."""
        p = fallback_parser
        limit = p._SCAN_BUILD
        try:
            for p._SCAN_BUILD in (0, 1, float("inf")):
                fresh()
                self.check(native, orders=2)
                self.check(recovering, orders=1)
        finally:
            p._SCAN_BUILD = limit

    def test_remembering_partly_does_not_change_answers(self):
        """A walk computes the full-context predictions the parser no longer
        remembered: here all but the first one or two of each parse."""
        p = fallback_parser
        saved = p._SCAN_BUILD, p._KEEP_BLOCK, p._KEEP_MAX
        recall = p._Replay._recall
        known = []

        def counted(walk, fulls):
            recall(walk, fulls)
            known.append(len(walk.known))

        p._Replay._recall = counted
        try:
            p._SCAN_BUILD, p._KEEP_BLOCK = 0, 1
            most = []
            for p._KEEP_MAX in (p._KEEP_ONE + 1, 1 << 21):
                known.clear()
                fresh()
                self.check(native, orders=1)
                self.check(recovering, orders=1)
                most.append(max(known))
            self.assertTrue(0 < most[0] <= 2 < most[1], most)
        finally:
            p._Replay._recall = recall
            p._SCAN_BUILD, p._KEEP_BLOCK, p._KEEP_MAX = saved

    def test_recalled_predictions(self):
        """Every full-context answer a walk takes over is the one it would
        compute, and it reads as far. A parser remembers none past an error, as
        it stops there, so the walks are given what other walks of the text
        computed, from every rule and past the errors they repaired: some to
        take, and some that are for another call stack."""
        p = fallback_parser
        recalled = p._Replay._predict_full
        known = {}
        uses = [0, 0]

        def recorded(walk, pr):
            key = ((pr.decision, pr.prec, tuple(walk.stack)), walk.pos)
            peek, walk.peek = walk.peek, 0
            alt = p._Predictor._predict_full(walk, pr)
            known[key] = alt, walk.read_to
            walk.peek = max(peek, walk.peek)
            return alt

        def checked(walk, pr):
            key = ((pr.decision, pr.prec, tuple(walk.stack)), walk.pos)
            peek, walk.peek = walk.peek, 0
            alt = p._Predictor._predict_full(walk, pr)
            read_to, walk.peek = walk.read_to, peek
            self.assertEqual(recalled(walk, pr), alt, key)
            self.assertEqual(walk.peek, max(peek, read_to), key)
            uses[bool(walk.errs)] += key in walk.known
            return alt

        try:
            for text in sorted({text + more for _, text, _ in ROWS for more in ("", " a", " b b", " d a b")}):
                tokens = fallback_lexer.lex(text)
                for p._Replay._predict_full in (recorded, checked):
                    for rule in range(len(p.RULE_NAMES)):
                        walk = p._Recovery(tokens)
                        walk.known = known
                        walk.recover(rule)
                known.clear()
        finally:
            p._Replay._predict_full = recalled
        self.assertGreater(min(uses), 100, uses)

    def test_scan_starts_at_every_precedence(self):
        """A fallback's check predicts from every precedence its rule can be
        called with, as the precedence of a prediction static lookahead
        answered is not known. No parse is known whose answer needs one above
        0, so this looks at the scan itself."""
        p = fallback_parser
        rule = p.RULE_NAMES.index("i")
        self.assertEqual(native("i", "dadbdd"), "(i (i (i d) a (i d)) b (i d))")
        scanned = [dfa for d, dfa in enumerate(p._DFAS) if dfa.precs and p._S_RULE[p._DEC_STATE[d]] == rule]
        self.assertTrue(scanned)
        for dfa in scanned:
            # An entry's 0, and the right operands of A, the tightest, and B.
            self.assertEqual(sorted(dfa.precs), [0, 4, 5])
            self.assertEqual(sorted(dfa.starts), [0, 4, 5])
            self.assertGreater(len({st.cls for st in dfa.starts.values()}), 1)

    def test_a_start_state_made_again(self):
        """Two threads can make a start state at once, and the second replaces
        one that a fallback's check has sorted into its class. The check has to
        sort the new one."""
        p = fallback_parser
        self.assertNotEqual(native("i", "dadbdd"), "error")
        parser = p._Parser(fallback_lexer.lex("dadbdd"))
        checked = 0
        for d, dfa in enumerate(p._DFAS):
            if not dfa.precs:
                continue
            for prec, st in list(dfa.starts.items()):
                dfa.starts[prec] = p._DFAState(st.configs)
            twins, dfa.twins = dfa.twins, True
            parser._settled(d)
            dfa.twins = twins
            checked += 1
            self.assertEqual([prec for prec in dfa.precs if dfa.starts[prec].cls is None], [])
        self.assertGreater(checked, 0)

    def test_a_parse_is_freed_when_it_ends(self):
        """No parse, failed or not, waits for the cyclic collector."""
        limit = fallback_parser._SCAN_BUILD
        gc.collect()
        gc.disable()
        try:
            for fallback_parser._SCAN_BUILD in (limit, 0):
                for parse in (native, recovering, antlr_flavor):
                    for rule, text, _ in ROWS:
                        parse(rule, text)
                    self.assertEqual(parses_alive(), [], parse.__name__)
        finally:
            fallback_parser._SCAN_BUILD = limit
            gc.enable()

    def test_a_kept_error_keeps_no_parse(self):
        """A ParseError, or the antlr flavor's ParseCancellationException, a
        program keeps does not keep the parse that raised it."""
        limit = fallback_parser._SCAN_BUILD
        errors = []
        try:
            for fallback_parser._SCAN_BUILD in (limit, 0):
                for rule, text, want in ROWS:
                    if want == "error":
                        try:
                            getattr(fallback_parser, "parse_" + rule)(fallback_lexer.lex(text))
                        except fallback_parser.ParseError as e:
                            errors.append(e)
                        p = FallbackGalopParser(CommonTokenStream(FallbackLexer(InputStream(text))))
                        p.removeErrorListeners()
                        p._errHandler = BailErrorStrategy()
                        try:
                            getattr(p, rule)()
                        except ParseCancellationException as e:
                            errors.append(e)
                        del p
        finally:
            fallback_parser._SCAN_BUILD = limit
        gc.collect()
        self.assertGreater(len(errors), 2000)
        self.assertEqual(parses_alive(), [])
        # Nor the full-context predictions it remembered.
        held = 0
        for e in errors:
            tb = e.__traceback__
            while tb is not None:
                held += tb.tb_frame.f_locals.get("fulls") is not None
                tb = tb.tb_next
        self.assertEqual(held, 0)
        self.assertEqual([e for e in errors if e.__context__ is not None], [])


def parses_alive():
    """The names of the parsers, walks and the exceptions between them that
    are still referenced."""
    names = {"_Parser", "_Replay", "_Recovery", "_Walk", "_FirstWalk", "_BailReplay", "_Stop", "_Fallback", "_Found", "_Report"}
    return sorted({type(o).__name__ for o in gc.get_objects()} & names)


if __name__ == "__main__":
    with open(runfiles.Create().Rlocation(sys.argv.pop(1)), encoding="utf-8") as f:
        ROWS = [tuple(line.rstrip("\n").split("\t")) for line in f if not line.startswith("#")]
    unittest.main()
