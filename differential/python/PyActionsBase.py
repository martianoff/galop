"""The superclass of the PyActions lexers of superclass_test.py, written as
a grammar's superClass is for ANTLR's Python target: it extends
antlr4.Lexer and overrides nextToken, calling Lexer's, as many grammars'
superclasses do to insert tokens."""

import sys

from antlr4.Lexer import Lexer


class PyActionsBase(Lexer):
    def __init__(self, input=None, output=sys.stdout):
        super().__init__(input, output)
        # What nextToken saw after each token: the token's type, the lexer's
        # text, line, column and token start.
        self.seen = []
        # The calls of skip, from the grammar's skip commands and actions.
        self.skips = 0
        # A token nextToken holds back, to return after the one it made.
        self._held = None

    def skip(self):
        """Counts the call and skips the token, as Lexer's."""
        self.skips += 1
        super().skip()

    def nextToken(self):
        """Lexer's tokens, with a token ";" of the same type before each
        "\\n", the "\\n" held back for the next call."""
        if self._held is not None:
            t, self._held = self._held, None
            return t
        t = super().nextToken()
        self.seen.append("%d %r %d:%d from %d" % (t.type, self.text, self.line, self.column, self._tokenStartCharIndex))
        if t.text == "\n":
            self._held = t
            semi = t.clone()
            semi.text = ";"
            return semi
        return t
