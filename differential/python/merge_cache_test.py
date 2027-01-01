"""Pins the input ANTLR's Python runtime parses in two ways (see
//differential/mergecache:MergeCache.g4): what its first parse gives, and what
its second and galop's parsers give, every time."""

import unittest

import mergecache_lexer
import mergecache_parser
from antlr4 import CommonTokenStream, InputStream
from antlr4.dfa.DFA import DFA
from antlr4.error.ErrorListener import ErrorListener
from antlr4.PredictionContext import PredictionContextCache
from MergeCacheGalopParser import MergeCacheGalopParser
from MergeCacheLexer import MergeCacheLexer
from MergeCacheParser import MergeCacheParser

# The rule, the input, ANTLR's first answer and its second, which is galop's.
CASES = [
    ("x", "ababbb", "(x a b (x a b b))", "(x a b (x a b b) b)"),
    ("y3", "aabcb", "(y3 a a b c)", "(y3 (y0 a (y3 a b c) b))"),
    # Not the tree alone: here the second parse reports a syntax error.
    ("y3", "aabcba", "(y3 a a b c)", "error"),
    ("z0", "bbbababb", "(z0 (z1 b b) (z0 b) a b)", "(z0 (z1 b) (z0 (z1 b) (z0 b) a b) a b)"),
]


class Errors(ErrorListener):
    def __init__(self):
        self.n = 0

    def syntaxError(self, *args):
        self.n += 1


def antlr(parser, rule, text):
    p = parser(CommonTokenStream(MergeCacheLexer(InputStream(text))))
    errors = Errors()
    p.removeErrorListeners()
    p.addErrorListener(errors)
    tree = getattr(p, rule)()
    return "error" if errors.n else tree.toStringTree(recog=p)


def native(rule, text):
    try:
        return getattr(mergecache_parser, "parse_" + rule)(mergecache_lexer.lex(text)).to_string_tree()
    except mergecache_parser.ParseError:
        return "error"


class MergeCacheTest(unittest.TestCase):
    def test_answers(self):
        for rule, text, first, second in CASES:
            with self.subTest(rule=rule, text=text):
                # As in a fresh process.
                MergeCacheParser.decisionsToDFA = [
                    DFA(s, i) for i, s in enumerate(MergeCacheParser.atn.decisionToState)
                ]
                MergeCacheParser.sharedContextCache = PredictionContextCache()
                self.assertEqual(antlr(MergeCacheParser, rule, text), first)
                self.assertEqual(antlr(MergeCacheParser, rule, text), second)
                for _ in range(2):
                    self.assertEqual(native(rule, text), second)
                    self.assertEqual(antlr(MergeCacheGalopParser, rule, text), second)


if __name__ == "__main__":
    unittest.main()
