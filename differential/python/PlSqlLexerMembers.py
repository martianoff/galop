"""PlSqlLexer.g4's superclass for galop's native Python lexer, which gives
the grammar's code the members of ANTLR's lexer: the two predicates the
grammar's rules call."""

_PAIRS = {ord("["): ord("]"), ord("{"): ord("}"), ord("<"): ord(">"), ord("("): ord(")")}


class PlSqlLexerBase:
    def IsNewlineAtPos(self, pos):
        """Whether the code point pos places from the input's position (LA's
        offset) is a newline or out of the input."""
        c = self._input.LA(pos)
        return c == -1 or c == ord("\n")

    def IsQQuoteDelimiter(self):
        """Whether a q'...' string's closing delimiter, the code point before
        the input's position, matches its opening one, the third of the
        token: a bracket its pair, any other code point itself."""
        opening = self._input.LA(self._tokenStartCharIndex + 2 - self._input.index)
        return self._input.LA(-2) == _PAIRS.get(opening, opening)
