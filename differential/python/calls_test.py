"""Checks a program's second and later calls of rule methods on one parser.

ANTLR's error strategy goes on in the state the call before left it in, until a
token matches, the parser is reset or it gets another strategy. galop's antlr
flavor must report the same errors and build the same trees as ANTLR's parser,
and leave the strategy in the same state, for all inputs of up to 5 tokens of
//differential/calls:Calls.g4.
"""

import itertools
import unittest

from antlr4 import CommonTokenStream, InputStream
from antlr4.error.ErrorListener import ErrorListener
from antlr4.error.Errors import ParseCancellationException
from antlr4.error.ErrorStrategy import BailErrorStrategy, DefaultErrorStrategy

from CallsGalopParser import CallsGalopParser
from CallsLexer import CallsLexer
from CallsParser import CallsParser

INPUTS = ["".join(t) for n in range(6) for t in itertools.product("abc()", repeat=n)]


class Errors(ErrorListener):
    def __init__(self, heard):
        self.heard = heard

    def syntaxError(self, recognizer, offendingSymbol, line, column, msg, e):
        self.heard.append((line, column, msg, None if e is None else e.offendingState))


def tokens(text):
    return CommonTokenStream(CallsLexer(InputStream(text)))


def clear_token_sets():
    """Empties the token sets ANTLR's ATN states cache, which ANTLR's recovery
    adds to: its messages are then those of a fresh process."""
    for state in CallsParser.atn.states:
        if state is not None:
            state.nextTokenWithinRule = None


def nothing(p, i, text, strategies):
    pass


def reset(p, i, text, strategies):
    p.reset()


def new_stream(p, i, text, strategies):
    p.setTokenStream(tokens(text))


def new_strategy(p, i, text, strategies):
    p._errHandler = DefaultErrorStrategy()


def in_turn(p, i, text, strategies):
    p._errHandler = strategies[(i + 1) % 2]


def run(parser, text, between, rules, bail):
    """What three rule calls give, with between after each."""
    p = parser(tokens(text))
    heard = []
    p.removeErrorListeners()
    p.addErrorListener(Errors(heard))
    if bail:
        p._errHandler = BailErrorStrategy()
    strategies = [p._errHandler, DefaultErrorStrategy()]
    for i, rule in enumerate(rules):
        clear_token_sets()
        try:
            heard.append(getattr(p, rule)().toStringTree(recog=p))
        except ParseCancellationException:
            heard.append("cancelled")
        heard.append(p._errHandler.errorRecoveryMode)
        between(p, i, text, strategies)
    return heard, p.getNumberOfSyntaxErrors()


class CallsTest(unittest.TestCase):
    def check(self, between=nothing, rules=("stat", "stat", "stat"), bail=False):
        failures = []
        for text in INPUTS:
            want = run(CallsParser, text, between, rules, bail)
            got = run(CallsGalopParser, text, between, rules, bail)
            if got != want:
                failures.append("%r:\n got %s\nwant %s" % (text, got, want))
        self.assertEqual(len(failures), 0, "%d inputs differ\n%s" % (len(failures), "\n".join(failures[:5])))

    def test_same_rule(self):
        self.check()

    def test_another_rule(self):
        self.check(rules=("stat", "list_", "stat"))

    def test_reset(self):
        self.check(reset)

    def test_new_stream(self):
        self.check(new_stream)

    def test_new_strategy(self):
        self.check(new_strategy)

    def test_two_strategies_in_turn(self):
        self.check(in_turn)

    def test_bail(self):
        self.check(bail=True)


if __name__ == "__main__":
    unittest.main()
