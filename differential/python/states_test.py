"""Checks galop's numbers for ANTLR's parser states against ANTLR's ATN.

Usage: states_test.py <ANTLR parser module>...

For each parser, galop's antlr flavor of the same grammar must stand every
state its walk can be at for a state of ANTLR's ATN of the same kind
(antlr_parser_test.py's state_problems, which the parser tests run for their
grammars). ANTLR's tool numbers the states one after the other, so counting one
too many or too few shifts the numbers of all that follow.
"""

import importlib
import sys

from differential.python.antlr_parser_test import state_problems


def main(names):
    problems = []
    for name in names:
        antlr = getattr(importlib.import_module(name), name)
        galop = importlib.import_module(name.removesuffix("Parser") + "GalopParser")
        found = state_problems(galop, antlr.atn)
        print("%s: %d states, %d wrong" % (name, len(galop._ANTLR_STATE), len(found)))
        problems.extend("%s: %s" % (name, p) for p in found)
    for p in problems[:20]:
        print(p)
    return 1 if problems or not names else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
