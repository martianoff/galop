"""Checks galop's Python lexers for a lexer grammar with a superClass option
against ANTLR's Python lexer.

Usage: superclass_test.py <inputs>. The grammar is PyActions.g4 with
superClass = PyActionsBase, whose nextToken inserts tokens: galop's antlr
flavor lexer must lex through Lexer's token loop as ANTLR's does, giving
ANTLR's tokens, errors, actions' log and what the superclass saw, for the
lines of <inputs> and mutants of them. The native lexer is generated with
superClass = PyActionsMembers, which only adds members: its tokens, errors
and log must be ANTLR's, without the tokens PyActionsBase inserts.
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
import PyActionsMembers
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
    errors, what the actions logged, what the superclass saw and how often
    skip was called, and what it raised."""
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
    return tokens, recorder.errors, lexer.__dict__.get("log", []), (lexer.seen, lexer.skips), raised


def lex_native(text):
    """Lexes text with the native lexer: the tokens in input order, every
    channel, as (type, channel, line, column, text), the errors and the log."""
    lexer = pyactions_lexer.PyActions()
    ts = lexer.lex(text)
    tokens = []
    h = 0
    for i in range(len(ts)):
        while h < len(ts.hidden) and ts.hidden[h].next == i:
            ht = ts.hidden[h]
            tokens.append((ht.type, ht.channel, ht.line, ht.column, ts.hidden_text(h)))
            h += 1
        tokens.append((ts.types[i], 0, ts.lines[i], ts.columns[i], ts.text(i)))
    errors = ["%d:%d %s" % (e.line, e.column, e.msg) for e in ts.errors]
    return tokens, errors, lexer.__dict__.get("log", [])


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
    inserted = 0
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
        if any(t[6] == ";" for t in want[0]):
            inserted += 1
        if want[4] is not None:
            continue
        # ";" is no token of the grammar's: only PyActionsBase makes one.
        short = [(t[0], t[1], t[4], t[5], t[6]) for t in want[0] if t[6] != ";"]
        native = lex_native(text)
        if native != (short, want[1], want[2]):
            failures += 1
            print("native flavor, %r:\n galop %r\n ANTLR %r" % (text, native, (short, want[1], want[2])))
    if inserted < len(inputs) // 20:
        failures += 1
        print("of %d inputs, only %d have a token the superclass inserted" % (len(inputs), inserted))
    if PyActionsMembers.PyActionsMembers.made == 0:
        failures += 1
        print("the native lexer did not run its superclass's __init__")
    print("%d inputs, %d failures" % (len(inputs), failures))
    sys.exit(1 if failures else 0)


if __name__ == "__main__":
    main()
