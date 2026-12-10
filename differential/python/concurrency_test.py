"""Checks that galop's native Python parser can run on several threads at once.

Usage: concurrency_test.py <native base> <start rule> <samples>

The parser module's prediction caches are shared by every parse (see
predict_runtime.gala in galop's python package). Two checks:

- Interning a prediction context: a thread is stopped, by a trace function, at
  the line that adds a context to _CTX, until a second thread interning another
  context gets there too. The interner from before the fix, kept below, gives
  both contexts one id; the generated one must give each its own.
- Parsing: threads parse the sentences and mutants of them from a cold start,
  each in its own order, while the caches fill; every result must equal the
  one a single thread gets afterwards.
"""

import importlib
import linecache
import random
import sys
import threading
import unittest

from python.runfiles import runfiles

from differential.python.parser_test import samples

THREADS = 8

_OLD_CTX = [((0x7FFFFFFF, -1),)]
_OLD_CTX_ID = {_OLD_CTX[0]: 0}


def _old_intern(pairs):
    """The interner galop generated before it took a lock to add a context."""
    i = _OLD_CTX_ID.get(pairs)
    if i is None:
        i = len(_OLD_CTX)
        _OLD_CTX.append(pairs)
        _OLD_CTX_ID[pairs] = i
    return i


def interleaved(intern, keys):
    """Interns each of keys on its own thread, stopping each thread at the
    line that appends to the context list until every thread has reached it
    or a second has passed (a thread that waits on a lock never gets there).
    Returns the ids in the order of keys."""
    barrier = threading.Barrier(len(keys), timeout=1)
    code = intern.__code__

    def trace(frame, event, arg):
        if frame.f_code is not code:
            return None
        if event == "line":
            line = linecache.getline(code.co_filename, frame.f_lineno)
            if ".append(pairs)" in line:
                try:
                    barrier.wait()
                except threading.BrokenBarrierError:
                    pass
        return trace

    ids = [None] * len(keys)

    def run(n):
        sys.settrace(lambda frame, event, arg: trace if frame.f_code is code else None)
        try:
            ids[n] = intern(keys[n])
        finally:
            sys.settrace(None)

    threads = [threading.Thread(target=run, args=(n,)) for n in range(len(keys))]
    for t in threads:
        t.start()
    for t in threads:
        t.join()
    return ids


def outcome(parse, lex, text):
    try:
        return "tree " + str(parse(lex(text)))
    except Exception as e:  # ParseError, with ANTLR's message and position
        return "error " + type(e).__name__ + ": " + str(e)


class ConcurrencyTest(unittest.TestCase):
    def test_old_interner_gives_two_contexts_one_id(self):
        # The check below would pass for the wrong reason if this harness
        # could not make the old interner fail.
        ids = interleaved(_old_intern, [((1, 0),), ((2, 0),)])
        self.assertEqual(ids[0], ids[1])

    def test_interner_gives_each_context_its_id(self):
        keys = [((0x7FFFFF00 + n, 0),) for n in range(4)]
        ids = interleaved(PARSER._intern, keys)
        self.assertEqual(len(set(ids)), len(keys), ids)
        for key, i in zip(keys, ids):
            self.assertEqual(PARSER._CTX[i], key)
            self.assertEqual(PARSER._CTX_ID[key], i)

    def test_threads_parse_as_one_does(self):
        # Runs first in a fresh module state (see main): the caches fill while
        # the threads parse.
        self.assertTrue(COLD, "the threads must start with empty caches")
        got = [None] * THREADS
        old = sys.getswitchinterval()
        sys.setswitchinterval(1e-6)
        try:
            def run(n):
                order = list(range(len(INPUTS)))
                random.Random(n).shuffle(order)
                out = {}
                for i in order:
                    out[i] = outcome(PARSE, LEXER.lex, INPUTS[i])
                got[n] = out

            threads = [threading.Thread(target=run, args=(n,)) for n in range(THREADS)]
            for t in threads:
                t.start()
            for t in threads:
                t.join()
        finally:
            sys.setswitchinterval(old)
        want = [outcome(PARSE, LEXER.lex, text) for text in INPUTS]
        for n in range(THREADS):
            for i, text in enumerate(INPUTS):
                self.assertEqual(got[n][i], want[i], "thread %d, input %r" % (n, text))
        for key, i in PARSER._CTX_ID.items():
            self.assertEqual(PARSER._CTX[i], key)


def mutants(sentences, rnd, n):
    """n copies of sentences with a span of characters removed or doubled."""
    out = []
    for _ in range(n):
        s = rnd.choice(sentences)
        if len(s) < 2:
            continue
        a = rnd.randrange(len(s))
        b = min(len(s), a + rnd.randrange(1, 8))
        out.append(s[:a] + s[b:] if rnd.random() < 0.5 else s[:b] + s[a:b] + s[b:])
    return out


def main():
    global PARSER, LEXER, PARSE, INPUTS, COLD
    base, start, sample_path = sys.argv[1:4]
    PARSER = importlib.import_module(base + "_parser")
    LEXER = importlib.import_module(base + "_lexer")
    PARSE = getattr(PARSER, "parse_" + start)
    sentences = samples(runfiles.Create().Rlocation(sample_path))[:40]
    INPUTS = sentences + mutants(sentences, random.Random(1), 40)
    COLD = len(PARSER._CTX) == 1 and not PARSER._FULL
    suite = unittest.TestSuite()
    # The parsing check first, while the caches are empty.
    for name in ("test_threads_parse_as_one_does", "test_interner_gives_each_context_its_id",
                 "test_old_interner_gives_two_contexts_one_id"):
        suite.addTest(ConcurrencyTest(name))
    result = unittest.TextTestRunner(verbosity=2).run(suite)
    sys.exit(0 if result.wasSuccessful() else 1)


if __name__ == "__main__":
    main()
