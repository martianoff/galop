"""Checks the work a parse of nested Prefix.g4 input takes.

Usage: prefix_test.py

Its entry rule, stat, does not end with EOF. A parse in LL mode runs a
full-context prediction at every level of a nested expression but the
innermost, each over all the levels inside it; a parse that reads the whole
input keeps its SLL pass and runs none (see "Entry rules that do not end with
EOF" in docs/DESIGN.md). Full-context prediction notes each decision and call
stack it meets in _FULL_SEEN, so the test counts work, not time.
"""

import sys
import unittest

from antlr4 import CommonTokenStream, InputStream

import PrefixGalopParser
import PrefixLexer
import prefix_lexer
import prefix_parser

DEPTHS = (10, 50, 100)


def nested(depth, tail=""):
    return "CASE " * depth + "1" + " END" * depth + tail


def native(text):
    prefix_parser.parse_stat(prefix_lexer.lex(text))


def antlr_flavor(text):
    PrefixGalopParser.PrefixGalopParser(CommonTokenStream(PrefixLexer.PrefixLexer(InputStream(text)))).stat()


class PrefixTest(unittest.TestCase):
    def check(self, module, parse):
        for depth in DEPTHS:
            module._full_clear()
            parse(nested(depth))
            self.assertEqual(len(module._FULL_SEEN), 0, "depth %d" % depth)
            # What follows the statement makes the parse run again in LL mode.
            parse(nested(depth, " END"))
            self.assertGreaterEqual(len(module._FULL_SEEN), depth - 1, "depth %d, with more input" % depth)

    def test_native(self):
        self.check(prefix_parser, native)

    def test_antlr_flavor(self):
        self.check(PrefixGalopParser, antlr_flavor)


if __name__ == "__main__":
    sys.setrecursionlimit(10000)
    result = unittest.TextTestRunner(verbosity=2).run(unittest.defaultTestLoader.loadTestsFromTestCase(PrefixTest))
    sys.exit(0 if result.wasSuccessful() else 1)
