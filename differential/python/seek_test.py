"""Checks galop's antlr flavor Python lexer for PySeek.g4, whose actions move
the input, against ANTLR's Python lexer: an action at the end of a rule that
moves the input back, where lexing goes on from, and one met before the end,
after which the input goes back to the token's end."""

import random
import sys

from antlr4 import InputStream
from antlr4.error.ErrorListener import ErrorListener

import PySeek
import PySeekGalopLexer


class Recorder(ErrorListener):
    def __init__(self):
        self.errors = []

    def syntaxError(self, recognizer, symbol, line, column, msg, e):
        self.errors.append("%d:%d %s" % (line, column, msg))


def lex(cls, text):
    """The tokens of text in full, and the errors."""
    lexer = cls(InputStream(text))
    lexer.removeErrorListeners()
    recorder = Recorder()
    lexer.addErrorListener(recorder)
    tokens = []
    while True:
        t = lexer.nextToken()
        tokens.append((t.type, t.channel, t.start, t.stop, t.line, t.column, t.text))
        if t.type == -1:
            return tokens, recorder.errors


def inputs():
    rng = random.Random(2)
    out = ["1..10", "1..", "12 .. 3..4..5", "1...2", "a1..b\n2..", "<a> <ab> <a", "<a>..<b>1..<c>", "..1..\n..", "9..9..9 <z>"]
    alphabet = "0123..456789..<>ab \n"
    for _ in range(200):
        out.append("".join(alphabet[rng.randrange(len(alphabet))] for _ in range(1 + rng.randrange(12))))
    return out


def main():
    failures = 0
    for text in inputs():
        want = lex(PySeek.PySeek, text)
        got = lex(PySeekGalopLexer.PySeekGalopLexer, text)
        if got != want:
            failures += 1
            print("%r:\n galop %r\n ANTLR %r" % (text, got, want))
    print("%d failures" % failures)
    sys.exit(1 if failures else 0)


if __name__ == "__main__":
    main()
