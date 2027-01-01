"""Checks galop's native Python parser for a grammar with code in its parser
rules against the parser ANTLR's tool generates for the same grammar, on
ANTLR's Python runtime.

Usage: code_test.py <grammar name> <native base> <start rule> <start
arguments (JSON array)> <programs> [<mutants>]

ANTLR's modules are <grammar name>Lexer and <grammar name>Parser; galop's are
<native base>_lexer and <native base>_parser. Both parser modules have
`trace`, a list the grammar's actions record what they see in. The inputs
are the programs, one a line in <programs>, and <mutants> (default 3000)
mutants of them: a program with one token removed, duplicated, swapped with
the next one, or with the text of another token of the programs put before
it.

For each input, galop's parser (<Grammar>Parser(tokens).parse_<start>_with_recovery)
must give what ANTLR's gives:
  - the trace, everything the actions recorded, in order;
  - the tree of contexts: each context's class, start and stop tokens,
    invoking state, exception, attributes and labels, and children;
  - every error, lexical or syntactic, those the code reports
    (notifyErrorListeners) and failed predicates included (merged with the
    lexer's errors, see merge_errors);
and where ANTLR reports a syntax error, galop's parse_<start> must raise
ParseError with ANTLR's first error, once the trace holds what ANTLR's held
when it reported it.

ANTLR's parser is run as in a fresh process, with empty DFAs and caches, so
that its errors do not depend on the inputs before (galop's do not), and also
with the DFAs it kept, whose trace and tree must be the same (see
parser_test.py for the runtime's leak through the ATN's nextTokens sets,
which the test undoes after each input).

It exits 1 on any mismatch, or when no input is valid.
"""

import gc
import importlib
import json
import random
import re
import sys

from antlr4 import CommonTokenStream, InputStream
from antlr4.dfa.DFA import DFA
from antlr4.PredictionContext import PredictionContextCache
from antlr4.error import Errors
from antlr4.error.ErrorListener import ErrorListener
from python.runfiles import runfiles


class Recorder(ErrorListener):
    """Records every error, the lexer's and the parser's, in order, with how
    long the trace was when the parser's first error was reported."""

    def __init__(self, trace, parser_cls):
        self.trace = trace
        self.parser_cls = parser_cls
        self.errors = []
        self.first = None
        self.first_trace = 0

    def syntaxError(self, recognizer, symbol, line, column, msg, e):
        if self.first is None and isinstance(recognizer, self.parser_cls):
            self.first = [line, column, msg]
            self.first_trace = len(self.trace)
        self.errors.append([line, column, msg])


def tokens_of(native_lexer, s):
    """The [start, end) offsets of the default-channel tokens of s, EOF left
    out."""
    ts = native_lexer.lex(s)
    return [(ts.starts[i], ts.ends[i]) for i in range(len(ts.types) - 1)]


def mutants(native_lexer, programs, words, n, rnd):
    """n programs, each with one token removed, duplicated, swapped with the
    next one, or with a token of words put before it."""
    out = []
    while len(out) < n:
        s = programs[rnd.randrange(len(programs))]
        ts = tokens_of(native_lexer, s)
        if not ts:
            continue
        i = rnd.randrange(len(ts))
        a, b = ts[i]
        k = rnd.randrange(4)
        if k == 0:
            out.append(s[:a] + s[b:])
        elif k == 1:
            out.append(s[:b] + " " + s[a:b] + s[b:])
        elif k == 2:
            if i + 1 < len(ts):
                c, d = ts[i + 1]
                out.append(s[:a] + s[c:d] + s[b:c] + s[a:b] + s[d:])
        else:
            out.append(s[:a] + words[rnd.randrange(len(words))] + " " + s[a:])
    return out


# The fields every context has, which dump writes in its own way or not.
COMMON = {"parser", "parentCtx", "invokingState", "children", "start", "stop", "exception"}

# UNNAMED are the fields ANTLR's contexts declare for a set or wildcard with
# a list label (`seps+=('.'|':')`), which code cannot name: _tset<n>, where n
# is the set's index among the grammar's tokens, holding what was matched
# before it is appended, and s<type> for each token of the set, never set.
# galop's contexts do not have them (see docs/DESIGN.md, "The Python
# target"); the test grammar has no label of either form.
UNNAMED = re.compile(r"^(_tset|s)[0-9]+$")


def is_terminal(t):
    return hasattr(t, "symbol")


def is_context(t):
    return hasattr(t, "parentCtx") and hasattr(t, "children")


def is_token(t):
    return hasattr(t, "tokenIndex") and not hasattr(t, "symbol")


def value(v):
    """An attribute or label's value: a token as its index and text, a
    context as its class and start, a list of them in brackets."""
    if isinstance(v, list):
        return "[" + ",".join(value(x) for x in v) + "]"
    if v is None:
        return "None"
    if is_token(v):
        return "#%d%r" % (v.tokenIndex, v.text)
    if is_context(v):
        return "%s@%s" % (type(v).__name__, "-" if v.start is None else v.start.tokenIndex)
    return repr(v)


def exception_kind(e, m):
    """The name of exception e, an instance of one of the exception classes
    of module m (the antlr4 runtime's or galop's parser module)."""
    for k in ["NoViableAltException", "InputMismatchException", "FailedPredicateException"]:
        if isinstance(e, getattr(m, k)):
            return k
    return "other " + type(e).__name__


def dump(t, m):
    """The tree under t: each context's class, start and stop, invoking
    state, exception, other fields (attributes and labels, sorted) and
    children; each terminal's token and whether it is an error node."""
    if is_terminal(t):
        e = "e" if type(t).__name__ == "ErrorNodeImpl" else "t"
        return "%s#%d%r" % (e, t.symbol.tokenIndex, t.symbol.text)
    fields = sorted(k for k in vars(t) if k not in COMMON and not UNNAMED.match(k))
    tok = lambda x: "None" if x is None else "#%d" % x.tokenIndex
    exc = ""
    if t.exception is not None:
        off = getattr(t.exception, "offendingToken", None)
        exc = " !" + exception_kind(t.exception, m) + ("" if off is None else "#%d" % off.tokenIndex)
    kids = " ".join(dump(c, m) for c in (t.children or []))
    return "%s<%s,%s inv=%d%s %s>(%s)" % (type(t).__name__, tok(t.start), tok(t.stop), t.invokingState, exc,
                                         " ".join(k + "=" + value(getattr(t, k)) for k in fields), kids)


def around(a, b):
    """a's text around where it first differs from b."""
    k = 0
    while k < len(a) and k < len(b) and a[k] == b[k]:
        k += 1
    return ("..." if k > 200 else "") + a[max(0, k - 200):k + 200]


def main(argv):
    r = runfiles.Create()
    grammar, base, start, start_args, program_path = argv[:5]
    count = int(argv[5]) if len(argv) > 5 else 3000
    args = json.loads(start_args)
    lexer_cls = getattr(importlib.import_module(grammar + "Lexer"), grammar + "Lexer")
    antlr_module = importlib.import_module(grammar + "Parser")
    parser_cls = getattr(antlr_module, grammar + "Parser")
    native_lexer = importlib.import_module(base + "_lexer")
    native = importlib.import_module(base + "_parser")
    galop_cls = getattr(native, grammar + "Parser")
    entry = "parse_" + start

    def clear_next_tokens():
        # Undo the runtime's leak (see parser_test.py).
        for st in parser_cls.atn.states:
            st.nextTokenWithinRule = None

    def antlr_run(text, fresh):
        """ANTLR's parse of text, with empty DFAs (fresh) or the ones it kept:
        the trace, the tree, every error and the first syntax error with how
        long the trace was then."""
        saved = parser_cls.decisionsToDFA, parser_cls.sharedContextCache
        if fresh:
            parser_cls.decisionsToDFA = [DFA(ds, i) for i, ds in enumerate(parser_cls.atn.decisionToState)]
            parser_cls.sharedContextCache = PredictionContextCache()
        clear_next_tokens()
        trace = antlr_module.trace
        del trace[:]
        recorder = Recorder(trace, parser_cls)
        try:
            lexer = lexer_cls(InputStream(text))
            lexer.removeErrorListeners()
            lexer.addErrorListener(recorder)
            p = parser_cls(CommonTokenStream(lexer))
            p.removeErrorListeners()
            p.addErrorListener(recorder)
            try:
                tree = dump(getattr(p, start)(*args), Errors)
            except Exception as e:  # what the code raises
                tree = "raised %r" % e
            return {"trace": list(trace), "tree": tree, "errors": recorder.errors, "first": recorder.first,
                    "first_trace": recorder.first_trace}
        finally:
            parser_cls.decisionsToDFA, parser_cls.sharedContextCache = saved
            clear_next_tokens()

    def galop_run(text):
        """galop's parse of text, recovering from errors."""
        trace = native.trace
        del trace[:]
        tokens = native_lexer.lex(text)
        p = galop_cls(tokens)
        try:
            root, errors = getattr(p, entry + "_with_recovery")(*args)
            merged = [[e.line, e.column, e.msg] for e in native.merge_errors(tokens, root, errors)]
            return {"trace": list(trace), "tree": dump(p.result, native), "errors": merged}
        except Exception as e:
            return {"trace": list(trace), "tree": "raised %r" % e, "errors": []}

    def galop_first(text):
        """galop's parse_<start>, which stops at the first syntax error: the
        error and the trace then, or None."""
        trace = native.trace
        del trace[:]
        try:
            getattr(galop_cls(native_lexer.lex(text)), entry)(*args)
            return None, list(trace)
        except native.ParseError as e:
            return [e.line, e.column, e.msg], list(trace)
        except Exception as e:
            return ["raised", repr(e)], list(trace)

    with open(r.Rlocation(program_path), encoding="utf-8") as f:
        programs = [l.rstrip("\n") for l in f if l.strip() and not l.startswith("//")]
    words = sorted({s[a:b] for s in programs for a, b in tokens_of(native_lexer, s)})
    inputs = [("program %d" % (i + 1), s) for i, s in enumerate(programs)]
    inputs += [("mutant %d" % i, s) for i, s in enumerate(mutants(native_lexer, programs, words, count, random.Random(1)))]

    problems = []
    valid = invalid = traced = 0
    for name, text in inputs:
        brief = "%s %r" % (name, text[:80])
        want = antlr_run(text, True)
        kept = antlr_run(text, False)
        if kept["trace"] != want["trace"] or kept["tree"] != want["tree"]:
            problems.append("%s: ANTLR's parser differs with the DFAs it kept (trace %s)" % (brief, str(kept["trace"])[:300]))
            continue
        traced += len(want["trace"])
        got = galop_run(text)
        if want["errors"]:
            invalid += 1
        else:
            valid += 1
        if got["trace"] != want["trace"]:
            problems.append("%s: different traces:\n  ANTLR %r\n  galop %r" % (brief, want["trace"], got["trace"]))
        elif got["tree"] != want["tree"]:
            problems.append("%s: different trees:\n  ANTLR %s\n  galop %s" % (brief, around(want["tree"], got["tree"]),
                                                                              around(got["tree"], want["tree"])))
        elif got["errors"] != want["errors"]:
            problems.append("%s: different errors:\n  ANTLR %r\n  galop %r" % (brief, want["errors"], got["errors"]))
        first, first_trace = galop_first(text)
        want_trace = want["trace"] if want["first"] is None else want["trace"][:want["first_trace"]]
        if first != want["first"]:
            problems.append("%s: different first errors:\n  ANTLR %r\n  galop %r" % (brief, want["first"], first))
        elif first_trace != want_trace:
            problems.append("%s: different traces up to the first error:\n  ANTLR %r\n  galop %r" % (brief, want_trace, first_trace))
    # A ParseError a program keeps does not keep the walk that found it: the
    # parser it was raised by has a new one, which has parsed nothing.
    kept = []
    for _, text in inputs[:200]:
        try:
            getattr(galop_cls(native_lexer.lex(text)), entry)(*args)
        except native.ParseError as e:
            kept.append(e)
        except Exception:  # what the code raises
            pass
    gc.collect()
    alive = [o for o in gc.get_objects() if type(o) in (native._Found, native._Report) or type(o) is native._Recovery and o.frames]
    if alive:
        problems.append("%d kept ParseErrors keep %s" % (len(kept), sorted({type(o).__name__ for o in alive})))
    print("%d inputs (%d without errors, %d with), %d trace lines, %d problems" % (len(inputs), valid, invalid, traced, len(problems)))
    for p in problems[:10]:
        print(p)
    if len(problems) > 10:
        print("... %d in all" % len(problems))
    return 1 if problems or valid == 0 else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
