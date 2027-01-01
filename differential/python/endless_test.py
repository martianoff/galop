"""Checks that a parse of //differential/endless:Endless.g4, which has rules no
input ends, ends where ANTLR's recurses too deeply: with the syntax errors up to
there, one that names the rule, and the tree built so far."""

import unittest

import endless_lexer
import endless_parser
from antlr4 import CommonTokenStream, InputStream
from antlr4.error.ErrorListener import ErrorListener
from EndlessGalopParser import EndlessGalopParser
from EndlessLexer import EndlessLexer

# The inputs, with the tree and the errors, the same in every target.
CASES = [
    ("", "s", ["line 1:0 mismatched input '<EOF>' expecting {'k', 'm', 'x'}"]),
    (
        "x",
        "(s (a (b x) (a b (a (b <EOF>)))))",
        [
            "line 1:1 mismatched input '<EOF>' expecting 'x'",
            "line 1:1 parse stopped: rule a can never end, it calls itself again without reading a token",
        ],
    ),
    (
        "x x",
        "(s (a (b x) (a (b x) (a b (a (b <EOF>))))))",
        [
            "line 1:3 mismatched input '<EOF>' expecting 'x'",
            "line 1:3 parse stopped: rule a can never end, it calls itself again without reading a token",
        ],
    ),
    (
        "x y",
        "(s (a (b x) (a (b y) (a b (a (b <EOF>))))))",
        [
            "line 1:2 mismatched input 'y' expecting 'x'",
            "line 1:3 parse stopped: rule a can never end, it calls itself again without reading a token",
        ],
    ),
    ("y", "(s y)", ["line 1:0 mismatched input 'y' expecting {'k', 'm', 'x'}"]),
    ("k", "(s k (t u) <EOF>)", ["line 1:1 mismatched input '<EOF>' expecting 'y'"]),
    (
        "k y",
        "(s k (t (u y (t u))) <EOF>)",
        [
            "line 1:3 mismatched input '<EOF>' expecting 'y'",
        ],
    ),
    (
        "k y y x",
        "(s k (t (u y (t (u y (t (t u) x))))) <EOF>)",
        [
            "line 1:6 mismatched input 'x' expecting 'y'",
        ],
    ),
    ("k x", "(s k (t (t u) x) <EOF>)", ["line 1:2 mismatched input 'x' expecting 'y'"]),
    (
        "m",
        "(s m (l b (l (b <EOF>))))",
        [
            "line 1:1 mismatched input '<EOF>' expecting 'x'",
            "line 1:1 parse stopped: rule l can never end, it calls itself again without reading a token",
        ],
    ),
    (
        "m x",
        "(s m (l (b x) (l b (l (b <EOF>)))))",
        [
            "line 1:3 mismatched input '<EOF>' expecting 'x'",
            "line 1:3 parse stopped: rule l can never end, it calls itself again without reading a token",
        ],
    ),
    (
        "m x y",
        "(s m (l (b x) (l b (l (b y) (l (b <EOF>))))))",
        [
            "line 1:4 mismatched input 'y' expecting 'x'",
            "line 1:5 parse stopped: rule l can never end, it calls itself again without reading a token",
        ],
    ),
    (
        "m y x y",
        "(s m (l (b y x) (l b (l (b y) (l (b <EOF>))))))",
        [
            "line 1:2 extraneous input 'y' expecting 'x'",
            "line 1:6 mismatched input 'y' expecting 'x'",
            "line 1:7 parse stopped: rule l can never end, it calls itself again without reading a token",
        ],
    ),
]


class Errors(ErrorListener):
    def __init__(self):
        self.errors = []

    def syntaxError(self, recognizer, symbol, line, column, msg, e):
        self.errors.append("line %d:%d %s" % (line, column, msg))


class EndlessTest(unittest.TestCase):
    def test_antlr_flavor(self):
        for text, tree, want in CASES:
            with self.subTest(text=text):
                parser = EndlessGalopParser(CommonTokenStream(EndlessLexer(InputStream(text))))
                errors = Errors()
                parser.removeErrorListeners()
                parser.addErrorListener(errors)
                self.assertEqual((parser.s().toStringTree(recog=parser), errors.errors), (tree, want))

    def test_native_flavor(self):
        for text, tree, want in CASES:
            with self.subTest(text=text):
                root, errors = endless_parser.parse_s_with_recovery(endless_lexer.lex(text))
                self.assertEqual((root.to_string_tree(), [str(e) for e in errors]), (tree, want))


if __name__ == "__main__":
    unittest.main()
