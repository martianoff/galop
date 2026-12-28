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
    order: each error's position, message, exception, offending token, and
    the parser's state and expected tokens (getExpectedTokens);
  - tree: every context's class, start and stop tokens, invoking state,
    exception, labels (attributes not starting with "_"), and children,
    tokens and error tokens alike (made-up ones included);
  - an exception: its type, offending token and state, expected tokens
    (getExpectedTokens, which reads ANTLR's ATN at that state through the
    contexts' invoking states), and, for "no viable alternative", start
    token;
  - token stream position after the parse, and number of syntax errors.

Making galop's parser prints what making ANTLR's prints: ANTLR's version
check, which galop's parser inherits, and nothing else.

With BailErrorStrategy, both must raise ParseCancellationException with the
same exception type and offending token, after the same errors, and leave
the token stream at the same position; filling the token stream after it
must then report the same lexer errors and read the same tokens.

Where ANTLR reports an error, ANTLR parses again as in a fresh process (see
parser_test.py), which is what galop parses as; each parse starts with the
ATN's cached next-token sets cleared, which ANTLR's error recovery changes.

Before the inputs, every state of galop's parser that stands for a state of
ANTLR's ATN (_ANTLR_STATE) must stand for one of its kind: a rule call of
the same rule, a token or set match, a precedence predicate of the same
precedence, a decision of the same kind, a loop back.
"""

import contextlib
import importlib
import io
import random
import sys
import time

from antlr4 import CommonTokenStream, InputStream
from antlr4.atn.ATNState import ATNState
from antlr4.atn.Transition import Transition
from antlr4.dfa.DFA import DFA
from antlr4.PredictionContext import PredictionContextCache
from antlr4.error.ErrorListener import ErrorListener
from antlr4.error.ErrorStrategy import BailErrorStrategy
from antlr4.error.Errors import ParseCancellationException
from antlr4.tree.Tree import ErrorNode, ParseTreeListener, TerminalNode
from python.runfiles import runfiles

from differential.python.parser_test import mutants, samples, shard

# The context attributes the tree comparison leaves out: links (compared by
# position) and the parser.
SKIP = {"parser", "parentCtx", "children", "start", "stop", "exception"}


def tok(t):
    """A token as the comparison sees it."""
    if t is None:
        return None
    return (t.type, t.text, t.tokenIndex, t.line, t.column, t.channel)


def expected(f):
    """The token types f() gives, a getExpectedTokens."""
    try:
        return tuple(f())
    except Exception as x:  # a state that is not ANTLR's can make it fail
        return "raises %r" % x


def exc(e):
    if e is None:
        return None
    return (type(e).__name__, tok(e.offendingToken), e.offendingState, expected(e.getExpectedTokens),
            tok(getattr(e, "startToken", None)))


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
        if self.who == "parser":
            self.out.append((self.who, line, column, msg, exc(e), tok(symbol), recognizer.state,
                             expected(recognizer.getExpectedTokens)))
        else:
            self.out.append((self.who, line, column, msg, type(e).__name__, tok(symbol)))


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
    """A label's value (a token, or a context by class and span), or a
    context's invoking state."""
    if v is None or isinstance(v, int):
        return v
    if hasattr(v, "tokenIndex"):
        return tok(v)
    return (type(v).__name__, tok(v.start), tok(v.stop))


def state_problems(galop, atn):
    """Where galop's module's _ANTLR_STATE gives a state of ANTLR's ATN of
    another kind than galop's state."""
    A, trans, dec = galop._ANTLR_STATE, galop._TRANS, galop._S_DEC
    # The states inside a set decision's alternatives, which the parse skips.
    skipped = set()
    for s in range(len(A)):
        if dec[s] >= 0 and galop._DEC_SET_AFTER[dec[s]] >= 0:
            todo = [t[1] for t in trans[s]]
            while todo:
                x = todo.pop()
                if x not in skipped and x != galop._DEC_SET_AFTER[dec[s]]:
                    skipped.add(x)
                    todo.extend(t[1] for t in trans[x])
    block_starts = (ATNState.BLOCK_START, ATNState.STAR_BLOCK_START, ATNState.PLUS_BLOCK_START)
    decision_types = {0: block_starts, 1: (ATNState.BLOCK_START,), 2: (ATNState.STAR_LOOP_ENTRY,), 3: (ATNState.PLUS_LOOP_BACK,)}
    problems = []
    for s in range(len(A)):
        if s in skipped:
            continue
        a = atn.states[A[s]] if 0 <= A[s] < len(atn.states) else None
        t = a.transitions[0] if a is not None and a.transitions else None
        kind, target, arg = trans[s][0] if trans[s] else (0, -1, 0)
        if dec[s] >= 0 and galop._DEC_SET_AFTER[dec[s]] >= 0:
            what, ok = "a set decision", t is not None and t.serializationType in (Transition.SET, Transition.ATOM)
        elif dec[s] >= 0:
            what = "a decision of kind %d" % galop._DEC_KIND[dec[s]]
            ok = a is not None and a.stateType in decision_types[galop._DEC_KIND[dec[s]]] and a.decision >= 0
        elif galop._S_SYNC[s] == 2:
            what, ok = "a star loop's back", a is not None and a.stateType == ATNState.STAR_LOOP_BACK
        elif galop._S_SYNC[s] == 1:
            what, ok = "a plus loop's block start", a is not None and a.stateType == ATNState.PLUS_BLOCK_START
        elif kind == 1:
            rule = galop._S_RULE[target]
            what = "a call of rule %d" % rule
            ok = t is not None and t.serializationType == Transition.RULE and t.target.ruleIndex == rule
        elif kind == 2:
            what, ok = "a match of token %d" % arg, t is not None and t.serializationType == Transition.ATOM and t.label_ == arg
        elif kind == 3:
            what = "a set match"
            ok = t is not None and t.serializationType in (Transition.SET, Transition.NOT_SET, Transition.WILDCARD)
        elif kind == 4:
            what = "a precedence predicate of %d" % arg
            ok = t is not None and t.serializationType == Transition.PRECEDENCE and t.precedence == arg
        else:
            continue
        if not ok or a.ruleIndex != galop._S_RULE[s]:
            problems.append("galop's state %d, %s in rule %d, is ANTLR's state %d: %s" % (
                s, what, galop._S_RULE[s], A[s], "none" if a is None else "%s in rule %d" % (type(a).__name__, a.ruleIndex)))
    return problems


def main(argv):
    sys.stdout.reconfigure(errors="backslashreplace")
    r = runfiles.Create()
    grammar, galop_class, base, start, sample_path = argv[:5]
    lexer_cls = getattr(importlib.import_module(grammar + "Lexer"), grammar + "Lexer")
    parser_cls = getattr(importlib.import_module(grammar + "Parser"), grammar + "Parser")
    galop_module = importlib.import_module(galop_class)
    galop_cls = getattr(galop_module, galop_class)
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
        """A parse of text with cls: its events, tree, stream position,
        syntax error count and how many tokens the stream read; with bail,
        its events, the exception, the stream's position and size, and its
        size and the events after filling it. Without listen, no parse
        listener: the events are the errors alone."""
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
                cancelled = None
            except ParseCancellationException as e:
                cancelled = exc(e.args[0] if e.args else None)
            at = (stream.index, len(stream.tokens))
            # Reading the stream on lexes the rest of the input, reporting
            # the lexer's errors after where the parse stopped.
            stream.fill()
            return [x for x in out if x[0] in ("lexer", "parser")], cancelled, at, len(stream.tokens)
        if listen:
            parser.addParseListener(Trace(out))
        tree = getattr(parser, method)()
        read = len(stream.tokens)
        # Reading the stream on lexes the rest of the input, reporting the
        # lexer's errors after where the parse stopped.
        stream.fill()
        return out, dump(tree), stream.index, parser.getNumberOfSyntaxErrors(), read, len(stream.tokens)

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
    if hasattr(galop_module, "_ANTLR_STATE"):
        problems.extend(state_problems(galop_module, parser_cls.atn))
    made = printed(galop_cls), printed(parser_cls)
    if made[0] != made[1]:
        problems.append("made, galop's parser prints %r, ANTLR's %r" % made)
    times = [0.0, 0.0]
    valid = 0
    for name, text in inputs:
        clear_next_tokens()
        t0 = time.perf_counter()
        want = parse(parser_cls, text)
        t1 = time.perf_counter()
        clear_next_tokens()
        got = parse(galop_cls, text)
        times[0] += t1 - t0
        times[1] += time.perf_counter() - t1
        if not any(x[0] in ("lexer", "parser") for x in want[0]):
            valid += 1
        else:
            clear_next_tokens()
            want = fresh(text)
            want_bail = fresh(text, True)
            clear_next_tokens()
            got_bail = parse(galop_cls, text, True)
            if want_bail != got_bail:
                problems.append("%s %r: BailErrorStrategy:\n  ANTLR %s\n  galop %s" % (name, text[:80], want_bail, got_bail))
        # Without parse listeners galop builds the contexts directly where the
        # parse has no errors: the same tree and errors.
        clear_next_tokens()
        plain = parse(galop_cls, text, listen=False)
        want_plain = ([x for x in want[0] if x[0] in ("lexer", "parser")],) + want[1:]
        if plain != want_plain:
            problems.append("%s %r: without parse listeners, different %s" % (
                name, text[:80], ", ".join(p for p, w, g in zip(["errors", "tree", "stream index", "syntax errors", "stream size", "filled size"], want_plain, plain) if w != g)))
        if want != got:
            parts = ["events", "tree", "stream index", "syntax errors", "stream size", "filled size"]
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
