"""Checks galop's antlr-flavor Python parser against ANTLR's Python parser.

Usage: antlr_parser_test.py <grammar name> <galop class> <native base>
<start rule> <samples> [<corpus manifest>].
ANTLR's modules are <grammar name>Lexer and <grammar name>Parser; galop's
parser is <galop class> in the module of that name, a subclass of ANTLR's.
The inputs are parser_test.py's. Both parsers read tokens from ANTLR's lexer,
with a parse listener and error listeners on the lexer and the parser, and
must give the same (and, without a parse listener, the same tree and
errors):

  - parse listener events (enterEveryRule, exitEveryRule, visitTerminal,
    visitErrorNode), with the lexer's and the parser's errors among them, in
    order: each error's position, message, exception type and offending
    token;
  - tree: every context's class, start and stop tokens, exception (its type,
    offending token and, for "no viable alternative", start token), labels
    (attributes not starting with "_"), and children, tokens and error tokens
    alike (made-up ones included);
  - token stream position after the parse, and number of syntax errors.

Making galop's parser prints what making ANTLR's prints: ANTLR's version
check, which galop's parser inherits, and nothing else.

With BailErrorStrategy, both must raise ParseCancellationException with the
same exception type and offending token, after the same errors.

Where ANTLR reports an error, ANTLR parses again as in a fresh process (see
parser_test.py), which is what galop parses as.
"""

import contextlib
import importlib
import io
import random
import sys
import time

from antlr4 import CommonTokenStream, InputStream
from antlr4.dfa.DFA import DFA
from antlr4.PredictionContext import PredictionContextCache
from antlr4.error.ErrorListener import ErrorListener
from antlr4.error.ErrorStrategy import BailErrorStrategy
from antlr4.error.Errors import ParseCancellationException
from antlr4.tree.Tree import ErrorNode, ParseTreeListener, TerminalNode
from python.runfiles import runfiles

from differential.python.parser_test import mutants, samples, shard

# The context attributes the tree comparison leaves out: links (compared by
# position), the invoking state (galop's is the parent rule's start state)
# and the parser.
SKIP = {"parser", "parentCtx", "children", "start", "stop", "exception", "invokingState"}


def tok(t):
    """A token as the comparison sees it."""
    if t is None:
        return None
    return (t.type, t.text, t.tokenIndex, t.line, t.column, t.channel)


def exc(e):
    if e is None:
        return None
    return (type(e).__name__, tok(e.offendingToken), tok(getattr(e, "startToken", None)))


class Trace(ParseTreeListener):
    """Records a parse's listener events."""

    def __init__(self, out):
        self.out = out

    def enterEveryRule(self, ctx):
        self.out.append(("enter", type(ctx).__name__, tok(ctx.start)))

    def exitEveryRule(self, ctx):
        self.out.append(("exit", type(ctx).__name__, tok(ctx.stop)))

    def visitTerminal(self, node):
        self.out.append(("terminal", tok(node.symbol)))

    def visitErrorNode(self, node):
        self.out.append(("error node", tok(node.symbol)))


class Errors(ErrorListener):
    """Records errors among the listener events."""

    def __init__(self, out, who):
        self.out = out
        self.who = who

    def syntaxError(self, recognizer, symbol, line, column, msg, e):
        self.out.append((self.who, line, column, msg, exc(e) if self.who == "parser" else type(e).__name__,
                         tok(symbol)))


def dump(node):
    """A tree as the comparison sees it."""
    if isinstance(node, TerminalNode):
        return ("error" if isinstance(node, ErrorNode) else "token", tok(node.symbol))
    attrs = {}
    for k, v in vars(node).items():
        if k in SKIP or k.startswith("_"):
            continue
        if isinstance(v, list):
            attrs[k] = [ref(x) for x in v]
        else:
            attrs[k] = ref(v)
    return (type(node).__name__, tok(node.start), tok(node.stop), exc(node.exception),
            attrs, [dump(c) for c in (node.children or [])])


def first_diff(a, b):
    """The first place two dumps differ: the innermost tree, or event."""
    if isinstance(a, tuple) and isinstance(b, tuple) and len(a) == len(b) == 6 and a[:5] == b[:5]:
        for x, y in zip(a[5], b[5]):
            if x != y:
                return first_diff(x, y)
    if isinstance(a, tuple) and len(a) == 6:
        return a[:5] + ("%d children" % len(a[5]),), b[:5] + ("%d children" % len(b[5]),) if isinstance(b, tuple) and len(b) == 6 else b
    return a, b


def ref(v):
    """A label's value: a token, or a context by class and span."""
    if v is None:
        return None
    if hasattr(v, "tokenIndex"):
        return tok(v)
    return (type(v).__name__, tok(v.start), tok(v.stop))


def main(argv):
    sys.stdout.reconfigure(errors="backslashreplace")
    r = runfiles.Create()
    grammar, galop_class, base, start, sample_path = argv[:5]
    lexer_cls = getattr(importlib.import_module(grammar + "Lexer"), grammar + "Lexer")
    parser_cls = getattr(importlib.import_module(grammar + "Parser"), grammar + "Parser")
    galop_cls = getattr(importlib.import_module(galop_class), galop_class)
    native_lexer = importlib.import_module(base + "_lexer")

    sentences = samples(r.Rlocation(sample_path))
    inputs = [("sample %d" % i, s) for i, s in enumerate(sentences)]
    inputs += [("mutant %d" % i, s) for i, s in enumerate(mutants(sentences, native_lexer, random.Random(1)))]
    inputs += [("pair %d" % i, a + "\n" + b) for i, (a, b) in enumerate(zip(sentences[::2], sentences[1::2]))]
    if len(argv) > 5:
        with open(r.Rlocation(argv[5]), encoding="utf-8") as f:
            for line in f:
                name, location = line.rstrip("\n").split("\t")
                with open(r.Rlocation(location), encoding="utf-8") as src:
                    inputs.append((name, src.read()))
    inputs = shard(inputs)
    method = start + "_" if hasattr(parser_cls, start + "_") else start

    def parse(cls, text, bail=False, listen=True):
        """A parse of text with cls: its events, tree, stream position and
        syntax error count; with bail, its events and the exception. Without
        listen, no parse listener: the events are the errors alone."""
        out = []
        lexer = lexer_cls(InputStream(text))
        lexer.removeErrorListeners()
        lexer.addErrorListener(Errors(out, "lexer"))
        stream = CommonTokenStream(lexer)
        parser = cls(stream)
        parser.removeErrorListeners()
        parser.addErrorListener(Errors(out, "parser"))
        if bail:
            parser._errHandler = BailErrorStrategy()
            try:
                getattr(parser, method)()
            except ParseCancellationException as e:
                return [x for x in out if x[0] in ("lexer", "parser")], exc(e.args[0] if e.args else None)
            return [x for x in out if x[0] in ("lexer", "parser")], None
        if listen:
            parser.addParseListener(Trace(out))
        tree = getattr(parser, method)()
        return out, dump(tree), stream.index, parser.getNumberOfSyntaxErrors()

    def clear_next_tokens():
        for st in parser_cls.atn.states:
            st.nextTokenWithinRule = None

    def fresh(text, bail=False):
        saved = parser_cls.decisionsToDFA, parser_cls.sharedContextCache
        parser_cls.decisionsToDFA = [DFA(ds, i) for i, ds in enumerate(parser_cls.atn.decisionToState)]
        parser_cls.sharedContextCache = PredictionContextCache()
        clear_next_tokens()
        try:
            return parse(parser_cls, text, bail)
        finally:
            parser_cls.decisionsToDFA, parser_cls.sharedContextCache = saved
            clear_next_tokens()

    def printed(cls):
        """What making a parser of cls prints."""
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            cls(CommonTokenStream(lexer_cls(InputStream(""))))
        return out.getvalue()

    problems = []
    made = printed(galop_cls), printed(parser_cls)
    if made[0] != made[1]:
        problems.append("made, galop's parser prints %r, ANTLR's %r" % made)
    times = [0.0, 0.0]
    valid = 0
    for name, text in inputs:
        t0 = time.perf_counter()
        want = parse(parser_cls, text)
        t1 = time.perf_counter()
        got = parse(galop_cls, text)
        times[0] += t1 - t0
        times[1] += time.perf_counter() - t1
        if not any(x[0] in ("lexer", "parser") for x in want[0]):
            valid += 1
        else:
            clear_next_tokens()
            want = fresh(text)
            want_bail, got_bail = fresh(text, True), parse(galop_cls, text, True)
            if want_bail != got_bail:
                problems.append("%s %r: BailErrorStrategy:\n  ANTLR %s\n  galop %s" % (name, text[:80], want_bail, got_bail))
        # Without parse listeners galop builds the contexts directly where the
        # parse has no errors: the same tree and errors.
        plain = parse(galop_cls, text, listen=False)
        want_plain = ([x for x in want[0] if x[0] in ("lexer", "parser")],) + want[1:]
        if plain != want_plain:
            problems.append("%s %r: without parse listeners, different %s" % (
                name, text[:80], ", ".join(p for p, w, g in zip(["errors", "tree", "stream index", "syntax errors"], want_plain, plain) if w != g)))
        if want != got:
            parts = ["events", "tree", "stream index", "syntax errors"]
            for part, w, g in zip(parts, want, got):
                if w != g:
                    if isinstance(w, list):
                        k = next((i for i, (a, b) in enumerate(zip(w, g)) if a != b), min(len(w), len(g)))
                        w, g = w[k:k + 3], g[k:k + 3]
                    elif part == "tree":
                        w, g = first_diff(w, g)
                    problems.append("%s %r: different %s:\n  ANTLR %s\n  galop %s" % (name, text[:80], part, w, g))
                    break
    print("%d inputs (%d valid), %d problems; ANTLR %.2fs, galop %.2fs"
          % (len(inputs), valid, len(problems), times[0], times[1]))
    for p in problems[:10]:
        print(p)
    if len(problems) > 10:
        print("... %d in all" % len(problems))
    return 1 if problems or valid == 0 else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
