"""Checks that the native Python parser's retry of one item changes nothing.

Usage: items_test.py <native base> <start rule> <corpus manifest>

The SLL first pass of an entry rule with a loop over one rule call parses a
failed item again on its own in LL mode before it gives up (see galop's
docs/DESIGN.md, "Why a retry of one item is exact"). Turned off (the module's
_ITEMS), the first pass gives up at once and the whole parse runs again in LL
mode, as it did before. On every corpus file, mutants of every third, and a
large file made of the top-level declarations of every third and mutants of
it, the test checks that the parse with the retry gives what the parse
without gives: the same tree or the same syntax error, and the same
recovering parse. Sharded by Bazel, each shard checks its share of the
inputs (parser_test.shard).
"""

import importlib
import random
import sys
import unittest

from python.runfiles import runfiles

from differential.python.parser_test import mutants, shard

ARGS = []


def outcome(native, start, lexer, text):
    """Everything a parse of text gives, as text."""
    try:
        tree = getattr(native, "parse_" + start)(lexer.lex(text)).to_string_tree()
    except native.ParseError as e:
        tree = "error %d:%d %s" % (e.line, e.column, e.msg)
    node, errors = getattr(native, "parse_" + start + "_with_recovery")(lexer.lex(text))
    return tree, node.to_string_tree(), [(e.line, e.column, e.msg) for e in errors]


def large(native, start, lexer, sources):
    """A file of a package clause, then the top-level declarations of the
    sources that parse, in order."""
    out = ["package large\n\n"]
    for src in sources:
        ts = lexer.lex(src)
        try:
            root = getattr(native, "parse_" + start)(ts)
        except native.ParseError:
            continue
        for c in root.children:
            if isinstance(c, native.Node) and c.rule_name == "topLevelDeclaration":
                out.append(src[ts.starts[c.start] : ts.ends[c.stop]] + "\n\n")
    return "".join(out)


class ItemsTest(unittest.TestCase):
    def test_items_change_nothing(self):
        base, start, manifest = ARGS
        native = importlib.import_module(base + "_parser")
        lexer = importlib.import_module(base + "_lexer")
        r = runfiles.Create()
        inputs = []
        with open(r.Rlocation(manifest), encoding="utf-8") as f:
            for line in f:
                name, location = line.rstrip("\n").split("\t")
                with open(r.Rlocation(location), encoding="utf-8-sig") as src:
                    inputs.append((name, src.read()))
        third = [src for _, src in inputs[::3]]
        rnd = random.Random(1)
        inputs += [("mutant %d" % i, s) for i, s in enumerate(mutants(third, lexer, rnd))]
        big = large(native, start, lexer, third)
        inputs.append(("the large file", big))
        inputs += [("mutant %d of the large file" % i, s) for i, s in enumerate(mutants([big, big], lexer, rnd))]
        inputs = shard(inputs)
        try:
            for name, text in inputs:
                native._ITEMS = False
                want = outcome(native, start, lexer, text)
                native._ITEMS = True
                self.assertEqual(outcome(native, start, lexer, text), want, name)
        finally:
            native._ITEMS = True


if __name__ == "__main__":
    ARGS[:] = sys.argv[1:4]
    unittest.main(argv=sys.argv[:1])
