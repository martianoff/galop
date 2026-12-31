"""Checks that full-context prediction's cache does not grow with the inputs.

Usage: fullcache_test.py

It parses thousands of distinct FullCache.g4 programs (see the grammar), each
a block full-context prediction reads to its end, with galop's native and
antlr-flavor Python parsers, and checks that the memory the process keeps does
not grow with them: the cache keeps a state per set of configurations, which
the blocks share, not per token sequence read. It parses the programs of the
grammar's shape, a large working set, again and again, and checks that the cache
settles: it neither starts over nor computes a state once it has seen them. With
the cache bounded to a few states, it keeps to the bound, starts over only where
it answers too little, and every parse builds the tree it builds unbounded.
"""

import gc
import sys
import tracemalloc
import unittest

from antlr4 import CommonTokenStream, InputStream
from antlr4.error.ErrorListener import ErrorListener

import FullCacheGalopParser
import FullCacheLexer
import fullcache_lexer
import fullcache_parser

# WARM programs fill the caches; MORE programs after them may grow the memory
# kept by at most LIMIT bytes.
WARM = 500
MORE = 3000
LIMIT = 4 << 20


def program(i):
    """The i-th program: a type whose fields, one per binary digit of i, take
    arguments where the digit is 1, so no two programs have the same tokens.
    The ')' after it is left unread, so the parse runs in LL mode (see the
    grammar)."""
    out = ["type t {"]
    n = i
    while n:
        out.append(" f : g")
        if n & 1:
            out.append(" (a : 1)")
        n >>= 1
    out.append(" } )")
    return "".join(out)


# GROUPS call stacks times BOXES depths of boxes are the shapes' working set:
# over 2^19 configurations, the bound galop 1.0.1's cache had.
GROUPS = 100
BOXES = 60


def shape(i):
    """A shape with BOXES boxes, one in the other, in i groups."""
    return "[ " * i + "shape s" + " < A 1" * BOXES + " >" * BOXES + " ]" * i + " shape e )"


def native(text):
    return fullcache_parser.parse_document(fullcache_lexer.lex(text))


def antlr_flavor(text):
    lexer = FullCacheLexer.FullCacheLexer(InputStream(text))
    return FullCacheGalopParser.FullCacheGalopParser(CommonTokenStream(lexer)).document()


def broken(text, i):
    """text without one of its tokens."""
    words = text.split()
    del words[i % len(words)]
    return " ".join(words)


def outcome(text):
    """What each flavor makes of text, recovering: its tree and its errors."""
    native_tree = fullcache_parser.parse_document_with_recovery(fullcache_lexer.lex(text))
    errors = []

    class Listener(ErrorListener):
        def syntaxError(self, recognizer, offending, line, column, msg, e):
            errors.append("line %d:%d %s" % (line, column, msg))

    parser = FullCacheGalopParser.FullCacheGalopParser(
        CommonTokenStream(FullCacheLexer.FullCacheLexer(InputStream(text)))
    )
    parser.removeErrorListeners()
    parser.addErrorListener(Listener())
    tree = parser.document().toStringTree(recog=parser)
    root, native_errors = native_tree
    return (str(root), [str(e) for e in native_errors]), (tree, errors)


def kept():
    gc.collect()
    return tracemalloc.get_traced_memory()[0]


class FullCacheTest(unittest.TestCase):
    def grown(self, parse):
        """How many bytes MORE programs grow the memory kept, after WARM."""
        for i in range(1, WARM + 1):
            parse(program(i))
        tracemalloc.start()
        try:
            before = kept()
            for i in range(WARM + 1, WARM + MORE + 1):
                parse(program(i))
            return kept() - before
        finally:
            tracemalloc.stop()

    def test_native_keeps_no_more_memory(self):
        grown = self.grown(native)
        print("native: %d more programs grew the memory kept by %d KB" % (MORE, grown >> 10))
        self.assertLessEqual(grown, LIMIT)

    def test_antlr_flavor_keeps_no_more_memory(self):
        grown = self.grown(antlr_flavor)
        print("antlr flavor: %d more programs grew the memory kept by %d KB" % (MORE, grown >> 10))
        self.assertLessEqual(grown, LIMIT)

    def settles(self, mod, parse):
        """Parses the shapes three times: a call stack's automaton is built
        the second time it is predicted. A fourth pass must find every state
        it needs."""
        for _ in range(3):
            for i in range(1, GROUPS + 1):
                parse(shape(i))
        before = dict(mod._FULL_STATES)
        for i in range(1, GROUPS + 1):
            parse(shape(i))
        self.assertGreater(mod._full_configs, 1 << 19)
        self.assertEqual(len(mod._FULL_STATES), len(before))
        self.assertTrue(all(before.get(k) is st for k, st in mod._FULL_STATES.items()))

    def test_native_settles(self):
        self.settles(fullcache_parser, native)

    def test_antlr_flavor_settles(self):
        self.settles(FullCacheGalopParser, antlr_flavor)

    def test_working_set_past_the_bound(self):
        """A cache three quarters the size of the working set keeps what it
        has and answers from it, and starts over for other inputs."""
        mod = fullcache_parser
        old = mod._FULL_MAX_CONFIGS, mod._FULL_CREDIT
        texts = [shape(i) for i in range(1, 21)]
        try:
            mod._full_clear()
            for _ in range(3):
                want = [str(native(t)) for t in texts]
            mod._FULL_MAX_CONFIGS = mod._full_configs * 3 // 4
            mod._FULL_CREDIT = 100
            mod._full_clear()
            for _ in range(3):
                for t in texts:
                    native(t)
            before = dict(mod._FULL_STATES)
            self.assertTrue(before)
            for _ in range(20):
                self.assertEqual([str(native(t)) for t in texts], want)
            self.assertLessEqual(mod._full_configs, mod._FULL_MAX_CONFIGS)
            self.assertEqual(len(mod._FULL_STATES), len(before))
            self.assertTrue(all(before.get(k) is st for k, st in mod._FULL_STATES.items()))
            others = [shape(i) for i in range(21, 36)]
            for _ in range(20):
                for t in others:
                    native(t)
            self.assertFalse(any(before.get(k) is st for k, st in mod._FULL_STATES.items()))
        finally:
            mod._FULL_MAX_CONFIGS, mod._FULL_CREDIT = old
            mod._full_clear()

    def bounded(self, credit):
        """Parses programs, a third of them with a syntax error, with the
        cache bounded to 4 states and the given credit, and checks that every
        tree and error is the one the unbounded cache gives. It returns how
        many times the cache started over."""
        texts = [program(i) for i in range(1, 200)] + [shape(i) for i in range(1, 6)]
        texts = [t if i % 3 else broken(t, i) for i, t in enumerate(texts)]
        self.assertTrue(any(outcome(t)[0][1] for t in texts))
        want = [outcome(t) for t in texts]
        resets = []
        mods = fullcache_parser, FullCacheGalopParser
        saved = [(mod, mod._full_clear, mod._FULL_MAX_STATES, mod._FULL_CREDIT) for mod in mods]
        try:
            for mod, clear, _, _ in saved:

                def counted(mod=mod, clear=clear):
                    resets.append(len(mod._FULL_STATES))
                    clear()

                mod._FULL_MAX_STATES, mod._FULL_CREDIT = 4, credit
                clear()
                mod._full_clear = counted
            for t, w in zip(texts, want):
                self.assertEqual(outcome(t), w, t)
                for mod in mods:
                    self.assertLessEqual(len(mod._FULL_STATES), 4)
        finally:
            for mod, clear, states, old in saved:
                mod._full_clear, mod._FULL_MAX_STATES, mod._FULL_CREDIT = clear, states, old
                clear()
        self.assertLessEqual(max(resets, default=0), 4)
        return len(resets)

    def test_bounded_cache_starts_over(self):
        self.assertGreater(self.bounded(1), 0)

    def test_full_cache_refuses(self):
        self.assertEqual(self.bounded(1 << 30), 0)


if __name__ == "__main__":
    result = unittest.TextTestRunner(verbosity=2).run(unittest.defaultTestLoader.loadTestsFromTestCase(FullCacheTest))
    sys.exit(0 if result.wasSuccessful() else 1)
