"""Writes Letters.g4: lexer rules made of many single-range alternatives, one
per range of Unicode letters and of decimal digits, as grammars that list
Unicode categories range by range write them. galop once took 13 s to
generate it; merging such alternatives into one set makes it a fraction of a
second (see the generation guard in docs/FUZZ_AND_PERF.md).

Usage: python3 letters.py > Letters.g4
"""

import sys
import unicodedata

BACKSLASH = chr(92)


def ranges(pred):
    """The code point ranges where pred holds, as (first, last) pairs."""
    out, start = [], None
    for cp in range(0x110000):
        if pred(cp):
            if start is None:
                start = cp
        elif start is not None:
            out.append((start, cp - 1))
            start = None
    if start is not None:
        out.append((start, 0x10FFFF))
    return out


def alternative(r):
    first, last = (BACKSLASH + "u{%04X}" % c for c in r)
    return "[%s]" % first if r[0] == r[1] else "[%s-%s]" % (first, last)


def rule(rs):
    return "\n    | ".join(alternative(r) for r in rs)


def main():
    category = lambda cp: unicodedata.category(chr(cp))
    letters = ranges(lambda cp: category(cp).startswith("L"))
    digits = ranges(lambda cp: category(cp) == "Nd")
    ws = BACKSLASH + "t" + BACKSLASH + "r" + BACKSLASH + "n"
    sys.stdout.write(f"""lexer grammar Letters;

// Rules made of many single-range alternatives, as grammars that list Unicode
// categories range by range write them (letters and decimal digits, Unicode {unicodedata.unidata_version}).
// Written by letters.py.

NAME   : LETTER (LETTER | DIGIT | '_')* ;
NUMBER : DIGIT+ ;
TAG    : '#' LETTER+ ;
WORD   : '@' (LETTER | DIGIT)+ ;
WS     : [ {ws}]+ -> skip ;

fragment LETTER
    : {rule(letters)}
    ;

fragment DIGIT
    : {rule(digits)}
    ;
""")


if __name__ == "__main__":
    main()
