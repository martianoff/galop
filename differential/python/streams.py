"""Character streams that change what the lexer matches but not the tokens'
texts, as programs write them to lex case insensitively: ANTLR's lexer
matches what a stream's LA returns and takes token texts from its getText.
lexer_test.py, actions_test.py and superclass_test.py lex through each,
with ANTLR's lexer and galop's.
"""

from antlr4 import InputStream


def changed(c, upper=True):
    """Code point c upper- or lower-cased. EOF, and a character whose other
    case is longer (\u00df upper-cases to "SS"), is left as it is."""
    if c <= 0:
        return c
    s = chr(c).upper() if upper else chr(c).lower()
    return ord(s) if len(s) == 1 else c


class CaseChangingStream:
    """ANTLR's documented way to lex case insensitively
    (doc/resources/CaseChangingStream.py in ANTLR's repository): LA returns
    each character upper- or lower-cased, everything else is the wrapped
    stream's, so token texts keep the input's case."""

    def __init__(self, stream, upper):
        self._stream = stream
        self._upper = upper

    def __getattr__(self, name):
        return self._stream.__getattribute__(name)

    def LA(self, offset):
        return changed(self._stream.LA(offset), self._upper)


class UpperData(InputStream):
    """A subclass that changes only data, which the runtime's LA reads:
    getText reads strdata."""

    def __init__(self, text):
        super().__init__(text)
        self.data = [changed(c) for c in self.data]


class UpperTupleData(InputStream):
    """UpperData with data in another sequence than the runtime's list."""

    def __init__(self, text):
        super().__init__(text)
        self.data = tuple(changed(c) for c in self.data)


class UpperLA(InputStream):
    """A subclass that overrides LA."""

    def LA(self, offset):
        return changed(super().LA(offset))


class InTurn(CaseChangingStream):
    """A wrapper that gives LA(1) only once the characters before it are
    consumed, as ANTLR's lexer reads them: one LA(1) and one consume each. A
    predicate may look further ahead."""

    def __init__(self, stream):
        super().__init__(stream, True)
        self._consumed = 0

    def LA(self, offset):
        if offset == 1 and self._stream.index > self._consumed:
            return -1
        return super().LA(offset)

    def consume(self):
        self._stream.consume()
        self._consumed = max(self._consumed, self._stream.index)


class UpperConsume(InputStream):
    """A subclass that overrides consume, to upper-case the next character in
    data, which the runtime's LA reads."""

    def consume(self):
        super().consume()
        if self.index < self.size:
            self.data[self.index] = changed(self.data[self.index])


class OwnText:
    """A mixin whose getText is its own: the text with its case swapped."""

    def getText(self, start, stop):
        return super().getText(start, stop).swapcase()


class UpperDataOwnText(OwnText, UpperData):
    pass


class UpperLAOwnText(OwnText, UpperLA):
    pass


class PlainOwnText(OwnText, InputStream):
    pass


class Subclass(InputStream):
    pass


class Delegating:
    """A wrapper that passes everything on, LA included, but has a data and a
    strdata of its own, which ANTLR's lexer does not read."""

    def __init__(self, stream):
        self._stream = stream
        self.data = []
        self.strdata = ""

    def __getattr__(self, name):
        return getattr(self._stream, name)


def _assigned_data(text):
    stream = InputStream(text)
    stream.data = [changed(c) for c in stream.data]
    return stream


def _assigned_la(text):
    stream = Subclass(text)
    stream.LA = lambda offset: changed(InputStream.LA(stream, offset))
    return stream


# STREAMS makes each stream from a text, by name.
STREAMS = {
    "wrapper, upper case": lambda text: CaseChangingStream(InputStream(text), True),
    "wrapper, lower case": lambda text: CaseChangingStream(InputStream(text), False),
    "subclass changing data": UpperData,
    "subclass changing data to a tuple": UpperTupleData,
    "data assigned": _assigned_data,
    "subclass overriding LA": UpperLA,
    "LA assigned": _assigned_la,
    "wrapper with its own consume": lambda text: InTurn(InputStream(text)),
    "subclass overriding consume": UpperConsume,
    "subclass changing data, own getText": UpperDataOwnText,
    "subclass overriding LA, own getText": UpperLAOwnText,
    "subclass with its own getText": PlainOwnText,
    "delegating wrapper": lambda text: Delegating(InputStream(text)),
}

_WRAPPERS = ("wrapper, upper case", "wrapper, lower case")
_OTHERS = [name for name in STREAMS if name not in _WRAPPERS]


def names_for(i, n):
    """The names of the streams to lex the i-th of n inputs through: every
    one of a small set, else the wrappers and one of the others in turn."""
    if n < 200:
        return list(STREAMS)
    return [*_WRAPPERS, _OTHERS[i % len(_OTHERS)]]
