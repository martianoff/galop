"""Checks that full-context prediction's cache does not grow with the inputs.

Usage: fullcache_test.py

It parses thousands of distinct FullCache.g4 programs (see the grammar), each
a block full-context prediction reads to its end, with galop's native and
antlr-flavor Python parsers, and checks that the memory the process keeps does
not grow with them: the cache keeps a state per set of configurations, which
the blocks share, not per token sequence read. With the cache bounded to a few
states, it starts over instead of passing the bound, and every parse builds the
tree it builds unbounded.
"""

import gc
import sys
import tracemalloc
import unittest

from antlr4 import CommonTokenStream, InputStream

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
    arguments where the digit is 1, so no two programs have the same tokens."""
    out = ["type t {"]
    n = i
    while n:
        out.append(" f : g")
        if n & 1:
            out.append(" (a : 1)")
        n >>= 1
    out.append(" }")
    return "".join(out)


def native(text):
    return fullcache_parser.parse_document(fullcache_lexer.lex(text))


def antlr_flavor(text):
    lexer = FullCacheLexer.FullCacheLexer(InputStream(text))
    return FullCacheGalopParser.FullCacheGalopParser(CommonTokenStream(lexer)).document()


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

    def test_bounded_cache_starts_over(self):
        texts = [program(i) for i in range(1, 200)]
        want = [str(native(t)) for t in texts]
        mod = fullcache_parser
        clear, old = mod._full_clear, mod._FULL_MAX_STATES
        resets = []

        def counted():
            resets.append(len(mod._FULL_STATES))
            clear()

        clear()
        mod._full_clear, mod._FULL_MAX_STATES = counted, 4
        try:
            for t, w in zip(texts, want):
                self.assertEqual(str(native(t)), w, t)
                self.assertLessEqual(len(mod._FULL_STATES), 4)
        finally:
            mod._full_clear, mod._FULL_MAX_STATES = clear, old
            clear()
        self.assertTrue(resets, "the bounded cache never started over")
        self.assertLessEqual(max(resets), 4)

if __name__ == "__main__":
    result = unittest.TextTestRunner(verbosity=2).run(unittest.defaultTestLoader.loadTestsFromTestCase(FullCacheTest))
    sys.exit(0 if result.wasSuccessful() else 1)
