"""Checks galop's Python lexers for PyActions.g4, a lexer grammar with
embedded actions and predicates, against ANTLR's Python lexer.

Usage: actions_test.py <inputs>. The inputs are the lines of <inputs>, with
Python's backslash escapes, and mutants of each: characters inserted, removed
or swapped. For each input, galop's antlr flavor lexer must give ANTLR's
tokens (type, channel, start, stop, line, column, text, through EOF) and
token recognition errors, and its actions must log what ANTLR's log; the
native lexer must give the same tokens, errors and log, with the texts the
actions set. Where ANTLR's lexer raises (popMode with no saved mode), the
antlr flavor must raise the same, and the native lexer a LexerModeError.
With its _interp replaced by CrLines, the antlr flavor lexer must give
ANTLR's too, for each input and the input with its line feeds turned into
carriage returns; and so it must read through the streams of streams.py,
which change what LA returns or getText gives.
"""

import random
import sys

from antlr4 import InputStream
from antlr4.atn.LexerATNSimulator import LexerATNSimulator
from antlr4.error.ErrorListener import ErrorListener
from python.runfiles import runfiles

from differential.python.streams import STREAMS, names_for

import PyActions
import PyActionsGalopLexer
import pyactions_lexer


class Recorder(ErrorListener):
    def __init__(self):
        self.errors = []

    def syntaxError(self, recognizer, symbol, line, column, msg, e):
        self.errors.append("%d:%d %s" % (line, column, msg))


class CrLines(LexerATNSimulator):
    """A simulator that also counts a carriage return not followed by a line
    feed as a line break, as some projects put in their lexers' _interp:
    ANTLR's lexer counts lines through its consume."""

    def consume(self, input):
        c = input.LA(1)
        if c == 10 or (c == 13 and input.LA(2) != 10):
            self.line += 1
            self.column = 0
        else:
            self.column += 1
        input.consume()


def lex(cls, text, cr=False, stream=InputStream):
    """Lexes text with an ANTLR-style lexer class, read through the character
    stream that stream makes of it: the tokens in full, the
    errors, what the actions logged, and what it raised."""
    lexer = cls(stream(text))
    if cr:
        old = lexer._interp
        lexer._interp = CrLines(lexer, old.atn, old.decisionToDFA, old.sharedContextCache)
    lexer.removeErrorListeners()
    recorder = Recorder()
    lexer.addErrorListener(recorder)
    tokens = []
    raised = None
    try:
        while True:
            t = lexer.nextToken()
            tokens.append((t.type, t.channel, t.start, t.stop, t.line, t.column, t.text))
            if t.type == -1:
                break
    except Exception as e:  # popMode with no saved mode
        raised = str(e)
    return tokens, recorder.errors, lexer.__dict__.get("log", []), raised


def lex_native(text):
    """Lexes text with the native lexer: the tokens in input order, every
    channel, as (type, channel, line, column, text), the errors, the log, and
    the mode error it raised."""
    lexer = pyactions_lexer.PyActions()
    try:
        ts = lexer.lex(text)
    except pyactions_lexer.LexerModeError as e:
        return None, None, lexer.__dict__.get("log", []), e.msg
    tokens = []
    h = 0
    for i in range(len(ts)):
        while h < len(ts.hidden) and ts.hidden[h].next == i:
            ht = ts.hidden[h]
            tokens.append((ht.type, ht.channel, ht.line, ht.column, ts.hidden_text(h)))
            h += 1
        tokens.append((ts.types[i], 0, ts.lines[i], ts.columns[i], ts.text(i)))
    errors = ["%d:%d %s" % (e.line, e.column, e.msg) for e in ts.errors]
    return tokens, errors, lexer.__dict__.get("log", []), None


def mutants(lines):
    rng = random.Random(1)
    alphabet = "#<>/[]{}()\"!~%^*+@.$=az09A \né😀"
    out = list(lines)
    for _ in range(40):
        for s in lines:
            cs = list(s)
            for _ in range(1 + rng.randrange(3)):
                i = rng.randrange(len(cs) + 1)
                k = rng.randrange(3)
                if k == 0:
                    cs.insert(i, alphabet[rng.randrange(len(alphabet))])
                elif k == 1:
                    if i < len(cs):
                        del cs[i]
                elif i + 1 < len(cs):
                    cs[i], cs[i + 1] = cs[i + 1], cs[i]
            out.append("".join(cs))
    return out


def main():
    path = runfiles.Create().Rlocation(sys.argv[1])
    with open(path, encoding="utf-8") as f:
        lines = [line.rstrip("\n").encode("latin-1", "backslashreplace").decode("unicode_escape") for line in f]
    inputs = mutants(lines)
    failures = 0
    with_errors = with_logs = 0
    for i, text in enumerate(inputs):
        want = lex(PyActions.PyActions, text)
        got = lex(PyActionsGalopLexer.PyActionsGalopLexer, text)
        if got != want:
            failures += 1
            print("antlr flavor, %r:\n galop %r\n ANTLR %r" % (text, got, want))
        for t in (text, text.replace("\n", "\r")):
            want_cr = lex(PyActions.PyActions, t, cr=True)
            got_cr = lex(PyActionsGalopLexer.PyActionsGalopLexer, t, cr=True)
            if got_cr != want_cr:
                failures += 1
                print("antlr flavor with CrLines, %r:\n galop %r\n ANTLR %r" % (t, got_cr, want_cr))
        for name in names_for(i, len(inputs)):
            want_other = lex(PyActions.PyActions, text, stream=STREAMS[name])
            got_other = lex(PyActionsGalopLexer.PyActionsGalopLexer, text, stream=STREAMS[name])
            if got_other != want_other:
                failures += 1
                print("antlr flavor through %s, %r:\n galop %r\n ANTLR %r" % (name, text, got_other, want_other))
        if want[1]:
            with_errors += 1
        if want[2]:
            with_logs += 1
        native = lex_native(text)
        if want[3] is not None:
            # ANTLR's lexer raised: the native lexer must raise too, with what
            # the actions logged before.
            if native[0] is not None or native[2] != want[2]:
                failures += 1
                print("native flavor, %r: raised %r, log %r\n ANTLR raised %r, log %r" % (text, native[3], native[2], want[3], want[2]))
            continue
        short = [(t[0], t[1], t[4], t[5], t[6]) for t in want[0]]
        if native != (short, want[1], want[2], None):
            failures += 1
            print("native flavor, %r:\n galop %r\n ANTLR %r" % (text, native, (short, want[1], want[2], None)))
    if with_errors < len(inputs) // 10 or with_logs < len(inputs) // 5:
        failures += 1
        print("of %d inputs, only %d have token recognition errors and %d log actions" % (len(inputs), with_errors, with_logs))
    print("%d inputs, %d failures" % (len(inputs), failures))
    sys.exit(1 if failures else 0)


if __name__ == "__main__":
    main()
