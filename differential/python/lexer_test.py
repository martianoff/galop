"""Checks galop's Python lexers against ANTLR's, token by token.

Usage: lexer_test.py [--before-4.10] <ANTLR lexer module> <galop lexer
module> <galop native lexer module> <samples> [<corpus manifest>]. With
--before-4.10, ANTLR's lexer comes from an ANTLR tool older than 4.10, which
wrote literal names with their escapes interpreted ('\t' as a tab, where
ANTLR 4.10 and galop write a backslash and a t): galop's literal names must
be ANTLR's once their escapes are interpreted. The first two modules each
declare a class of their own name; the native module has lex(). The inputs
are the galop-sample sentences in <samples>, mutants of them (code
points inserted, inputs cut short), the sentences joined into one input, a
few edge cases and, with a manifest, every file it lists. For each input both
lexers must give the same tokens (type, channel, start, stop, line, column,
text, through EOF) and the same token recognition errors, and the native
lexer the same tokens split into default-channel and hidden ones, each error
with the index of the first default-channel token after it. Read through a
CaseChangingStream, which upper- or lower-cases what LA returns, every input
but the files and the joined one must give ANTLR's tokens from galop's lexer
too, and so must every input, and the input with its line feeds turned into
carriage returns, with the lexers' _interp replaced by CrLines. The class
attributes ANTLR's lexer declares must be galop's too, and its constants the
native module's. Making galop's lexer must print nothing: it checks no
runtime version (ANTLR's lexer prints a warning when the runtime's differs
from the tool's that generated it).
"""

import contextlib
import importlib
import io
import random
import sys
import time

from antlr4 import InputStream
from antlr4.atn.LexerATNSimulator import LexerATNSimulator
from antlr4.error.ErrorListener import ErrorListener
from python.runfiles import runfiles


class Recorder(ErrorListener):
    def __init__(self, tokens):
        self.tokens = tokens
        self.errors = []
        self.error_at = []

    def syntaxError(self, recognizer, symbol, line, column, msg, e):
        self.errors.append((line, column, msg))
        # ANTLR's lexer reports an error while producing the next token.
        self.error_at.append(sum(1 for t in self.tokens if t[1] == 0))


class CaseChangingStream:
    """ANTLR's documented way to lex case insensitively
    (doc/resources/CaseChangingStream.py in ANTLR's repository): LA returns
    each character upper- or lower-cased, everything else is the wrapped
    stream's, so token texts keep the input's case. A character whose other
    case is longer (\u00df upper-cases to "SS") is left as it is."""

    def __init__(self, stream, upper):
        self._stream = stream
        self._upper = upper

    def __getattr__(self, name):
        return self._stream.__getattribute__(name)

    def LA(self, offset):
        c = self._stream.LA(offset)
        if c <= 0:
            return c
        s = chr(c).upper() if self._upper else chr(c).lower()
        return ord(s) if len(s) == 1 else c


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


def lex(cls, text, case=None, cr=False):
    """ANTLR-style lexing with cls, of text read through a CaseChangingStream
    when case is "upper" or "lower", with a CrLines simulator when cr is set:
    the tokens, the errors and, for each error, how many default-channel
    tokens came before it."""
    stream = InputStream(text)
    lexer = cls(stream if case is None else CaseChangingStream(stream, case == "upper"))
    if cr:
        old = lexer._interp
        lexer._interp = CrLines(lexer, old.atn, old.decisionToDFA, old.sharedContextCache)
    lexer.removeErrorListeners()
    tokens = []
    recorder = Recorder(tokens)
    lexer.addErrorListener(recorder)
    while True:
        t = lexer.nextToken()
        tokens.append((t.type, t.channel, t.start, t.stop, t.line, t.column, t.text))
        if t.type == -1:
            return tokens, recorder.errors, recorder.error_at


def split(lexed):
    """ANTLR's tokens as the native lexer gives them: default-channel tokens
    with [start, end) spans and their text (the EOF token's is "<EOF>", or the
    text a more command left pending), hidden ones with the index of the next
    default-channel token, the errors, and where each error falls."""
    tokens, errors, error_at = lexed
    default, hidden = [], []
    for t in tokens:
        if t[1] == 0 or t[0] == -1:
            default.append((t[0], t[2], t[3] + 1, t[4], t[5], t[6]))
        else:
            hidden.append((t[0], t[2], t[3] + 1, t[4], t[5], t[1], len(default)))
    return default, hidden, errors, error_at


def lex_native(module, text):
    ts = module.lex(text)
    default = list(zip(ts.types, ts.starts, ts.ends, ts.lines, ts.columns, [ts.text(i) for i in range(len(ts.types))]))
    return default, [tuple(h) for h in ts.hidden], [(e.line, e.column, e.msg) for e in ts.errors], ts.error_at


def samples(path):
    """The sentences of a galop-sample file: each is its length in bytes on a
    line, then its text and a newline."""
    with open(path, "rb") as f:
        data = f.read()
    out, i = [], 0
    while i < len(data):
        j = data.index(b"\n", i)
        n = int(data[i:j])
        out.append(data[j + 1 : j + 1 + n].decode("utf-8"))
        i = j + 1 + n + 1
    return out


def mutants(inputs, rnd):
    noise = list("$#@`~\\\"'\n\r\t \x00é€→😀{}[]()/*-+=<>!?.,;:|&^%09azAZ_")
    out = []
    for s in inputs:
        cs = list(s)
        for _ in range(3):
            cs.insert(rnd.randint(0, len(cs)), rnd.choice(noise))
        out.append("".join(cs))
        if len(s) > 1:
            out.append(s[: rnd.randint(1, len(s) - 1)])
    return out


def interpreted(names):
    """Literal names as an ANTLR tool older than 4.10 writes them: with each
    escape interpreted, as Python reads the escapes it left in its string
    literals."""
    return [n.encode("latin-1", "backslashreplace").decode("unicode_escape") for n in names]


def main(argv):
    before_4_10 = argv[:1] == ["--before-4.10"]
    if before_4_10:
        argv = argv[1:]
    r = runfiles.Create()
    antlr = getattr(importlib.import_module(argv[0]), argv[0])
    galop = getattr(importlib.import_module(argv[1]), argv[1])
    native = importlib.import_module(argv[2])
    problems = []
    for attr in ["literalNames", "symbolicNames", "ruleNames", "channelNames", "modeNames", "grammarFileName"]:
        theirs = getattr(galop, attr)
        if attr == "literalNames" and before_4_10:
            theirs = interpreted(theirs)
        if getattr(antlr, attr) != theirs:
            problems.append("%s: ANTLR %r, galop %r" % (attr, getattr(antlr, attr), theirs))
    # A grammar with code has a native lexer class, named as ANTLR's, which
    # holds what the grammar's members declare.
    native_class = getattr(native, argv[0], None)
    for k, v in vars(antlr).items():
        if isinstance(v, int) and not k.startswith("_") and getattr(galop, k, None) != v:
            problems.append("constant %s: ANTLR %r, galop %r" % (k, v, getattr(galop, k, None)))
        native_name = k + "_" if k in ("Token", "Tokens", "HiddenToken", "LexError", "LexerModeError") else k
        theirs = getattr(native, native_name, getattr(native_class, k, None))
        if isinstance(v, int) and not k.startswith("_") and k not in ("DEFAULT_MODE", "MORE", "SKIP", "DEFAULT_TOKEN_CHANNEL", "HIDDEN", "MIN_CHAR_VALUE", "MAX_CHAR_VALUE") and theirs != v:
            problems.append("native constant %s: ANTLR %r, galop %r" % (k, v, theirs))

    printed = io.StringIO()
    with contextlib.redirect_stdout(printed):
        galop(InputStream(""))
    if printed.getvalue():
        problems.append("galop's lexer printed %r when made" % printed.getvalue())

    path = r.Rlocation(argv[3])
    if path.endswith("_inputs.txt"):
        # One input per line, with Python's backslash escapes.
        with open(path, encoding="ascii") as f:
            sentences = [line.rstrip("\n").encode("ascii").decode("unicode_escape") for line in f]
    else:
        sentences = samples(path)
    files = []
    if len(argv) > 4:
        with open(r.Rlocation(argv[4]), encoding="utf-8") as f:
            for line in f:
                name, location = line.rstrip("\n").split("\t")
                with open(r.Rlocation(location), encoding="utf-8") as src:
                    files.append((name, src.read()))
    inputs = [("sample %d" % i, s) for i, s in enumerate(sentences)]
    inputs += [("mutant %d" % i, s) for i, s in enumerate(mutants(sentences, random.Random(1)))]
    inputs += [("joined", "\n".join(sentences)), ("empty", ""), ("newline", "\n")]
    inputs += [("one code point " + repr(c), c) for c in "\"'/\\{@$\x00é😀"]
    inputs += files

    times = [0.0, 0.0, 0.0]
    mismatches = 0
    native_mismatches = 0
    for name, text in inputs:
        t0 = time.perf_counter()
        a = lex(antlr, text)
        t1 = time.perf_counter()
        b = lex(galop, text)
        t2 = time.perf_counter()
        c = lex_native(native, text)
        times[0] += t1 - t0
        times[1] += t2 - t1
        times[2] += time.perf_counter() - t2
        want = split(a)
        if c != want:
            native_mismatches += 1
            if native_mismatches <= 5:
                problems.append("native %s %r:" % (name, text[:80]))
                for what, x, y in zip(["tokens", "hidden", "errors", "error_at"], want, c):
                    if x != y:
                        diff = next(((u, v) for u, v in zip(x, y) if u != v), (x[len(y):len(y) + 1], y[len(x):len(x) + 1]))
                        problems.append("  %s: ANTLR %r, galop %r" % (what, diff[0], diff[1]))
        if a[:2] != b[:2]:
            mismatches += 1
            if mismatches <= 5:
                problems.append("%s %r:" % (name, text[:80]))
                for x, y in zip(a[0], b[0]):
                    if x != y:
                        problems.append("  first different token: ANTLR %r, galop %r" % (x, y))
                        break
                if len(a[0]) != len(b[0]):
                    problems.append("  ANTLR %d tokens, galop %d" % (len(a[0]), len(b[0])))
                if a[1] != b[1]:
                    problems.append("  errors: ANTLR %r, galop %r" % (a[1][:3], b[1][:3]))
    case_mismatches = 0
    for name, text in inputs[: len(inputs) - len(files)]:
        if name == "joined":
            continue
        for case in ("upper", "lower"):
            a, b = lex(antlr, text, case), lex(galop, text, case)
            if a[:2] != b[:2]:
                case_mismatches += 1
                if case_mismatches <= 5:
                    problems.append("%s, %s-cased %r:" % (name, case, text[:80]))
                    diff = next(((x, y) for x, y in zip(a[0], b[0]) if x != y), (a[0][len(b[0]):][:1], b[0][len(a[0]):][:1]))
                    problems.append("  first different token: ANTLR %r, galop %r; errors: ANTLR %r, galop %r" % (diff + (a[1][:3], b[1][:3])))
    cr_mismatches = 0
    for name, text in inputs:
        for t in (text, text.replace("\n", "\r")):
            a, b = lex(antlr, t, cr=True), lex(galop, t, cr=True)
            if a[:2] != b[:2]:
                cr_mismatches += 1
                if cr_mismatches <= 5:
                    problems.append("%s, with CrLines %r:" % (name, t[:80]))
                    diff = next(((x, y) for x, y in zip(a[0], b[0]) if x != y), (a[0][len(b[0]):][:1], b[0][len(a[0]):][:1]))
                    problems.append("  first different token: ANTLR %r, galop %r; errors: ANTLR %r, galop %r" % (diff + (a[1][:3], b[1][:3])))
    if cr_mismatches > 5:
        problems.append("... %d inputs differ in all with CrLines" % cr_mismatches)
    print("%d inputs (%d files), %d mismatches, %d native, %d case-changed, %d with CrLines; ANTLR %.2fs, galop %.2fs, native %.2fs"
          % (len(inputs), len(files), mismatches, native_mismatches, case_mismatches, cr_mismatches, times[0], times[1], times[2]))
    if case_mismatches > 5:
        problems.append("... %d case-changed inputs differ in all" % case_mismatches)
    if mismatches > 5:
        problems.append("... %d inputs differ in all" % mismatches)
    if native_mismatches > 5:
        problems.append("... %d inputs differ in all for the native lexer" % native_mismatches)
    for p in problems:
        print(p)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
