"""Checks galop's native Python parser against ANTLR's Python parser.

Usage: parser_test.py <grammar name> <native base> <start rule> <samples>
[<corpus manifest>].
ANTLR's modules are <grammar name>Lexer and <grammar name>Parser; galop's are
<native base>_lexer and <native base>_parser. The inputs are the galop-sample
sentences in <samples>, mutants of them (tokens' text inserted, removed or
swapped), the sentences joined in pairs and, with a manifest, every file it
lists. For each input ANTLR's parser runs as it does by default (LL
prediction, the default error strategy): where it reports no syntax error,
galop's parse_<start rule> must give the same tree (ANTLR's toStringTree);
where it reports one (in a fresh process, below), galop's must raise
ParseError with ANTLR's first error: its line, column and message. Where
ANTLR reports any error, lexical or
syntactic, galop's parse_<start rule>_with_recovery must give the tree ANTLR's
error recovery builds and, merged with the lexer's errors (merge_errors),
every error ANTLR reports to a listener on its lexer and parser, in order.
Wherever the trees are compared and equal, galop's typed API must give what
ANTLR's generated contexts give (see api_problem): each node's class, every
getter and label, the listener's walk and the visitor's visits.

ANTLR's Python runtime leaks one thing from a parse with a syntax error into
later parses: a sync at a loop back adds its recovery set to the ATN's cached
nextTokens set of that state (getExpectedTokens returns the cached set, and
IntervalSet.addSet changes it in place), which changes later syncs and
messages. galop reports what ANTLR reports without that leak, so the test
clears the cache after each input ANTLR reports an error on (see the Python
target's differences in galop's docs/DESIGN.md).

What ANTLR reports can also depend on what the process parsed before, through
the flags its cached DFA states keep; galop's errors are what ANTLR reports
for the tokens in a fresh process. So where ANTLR reports an error, the test
parses the input again with ANTLR's DFAs and caches emptied, and compares
galop's errors and recovered tree with that parse.
"""

import importlib
import inspect
import os
import random
import sys
import time

from antlr4 import CommonTokenStream, InputStream
from antlr4.dfa.DFA import DFA
from antlr4.PredictionContext import PredictionContextCache
from antlr4.ParserRuleContext import ParserRuleContext
from antlr4.error.ErrorListener import ErrorListener
from antlr4.tree.Tree import ErrorNode, ParseTreeListener, ParseTreeWalker
from python.runfiles import runfiles


class Recorder(ErrorListener):
    """Records every error, the lexer's and the parser's, in order."""

    def __init__(self):
        self.errors = []

    def syntaxError(self, recognizer, symbol, line, column, msg, e):
        self.errors.append((line, column, msg))


class Counter(ErrorListener):
    """Counts the parser's syntax errors and keeps the first."""

    def __init__(self):
        self.errors = 0
        self.first = None

    def syntaxError(self, recognizer, symbol, line, column, msg, e):
        if self.first is None:
            self.first = (line, column, msg)
        self.errors += 1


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


def mutants(sentences, native, rnd):
    """Each sentence with one token's text removed, duplicated or swapped
    with the next one's, so that many of them are not in the language."""
    out = []
    for s in sentences:
        ts = native.lex(s)
        n = len(ts.types) - 1
        if n < 1:
            continue
        spans = [(ts.starts[i], ts.ends[i]) for i in range(n)]
        i = rnd.randrange(n)
        a, b = spans[i]
        out.append(s[:a] + s[b:])
        out.append(s[:b] + " " + s[a:b] + s[b:])
        if i + 1 < n:
            c, d = spans[i + 1]
            out.append(s[:a] + s[c:d] + s[b:c] + s[a:b] + s[d:])
    return out


# The typed API. ANTLR's Python3 target names a getter of a rule or token
# x(i=None) when it may occur more than once (x() all, x(i) the i-th), else
# x(); a label is an attribute; a context class XContext (galop: XNode).

_SKIP = {"__init__", "getRuleIndex", "copyFrom", "enterRule", "exitRule", "accept"}


def antlr_getters(ctx):
    """The getters of ANTLR's context classes, from ctx's class up to
    ParserRuleContext: (name, whether it takes an index)."""
    out = []
    for cls in type(ctx).__mro__:
        if cls is ParserRuleContext:
            break
        for name, f in vars(cls).items():
            if inspect.isfunction(f) and name not in _SKIP:
                out.append((name, "i" in inspect.signature(f).parameters))
    return out


def api_name(grammar):
    """The grammar's name as ANTLR names its listener and visitor:
    CalcListener for grammar Calc, MoreParserListener for parser grammar
    MoreParser."""
    parser = importlib.import_module(grammar + "Parser")
    return getattr(parser, grammar + "Parser").grammarFileName[:-len(".g4")]


def escaped(native, name):
    """The name of galop's getter for ANTLR's getter or label name: with a
    trailing underscore when Node has a member of that name."""
    return name + "_" if hasattr(native.Node, name) else name


def galop_labels(native, node):
    """The label properties of galop's node classes."""
    out = []
    for cls in type(node).__mro__:
        if cls is native.Node:
            break
        out += [name for name, f in vars(cls).items() if isinstance(f, property)]
    return out


def kind(ctx):
    return type(ctx).__name__[:-len("Context")]


def has_methods(native, ctx):
    """Whether ANTLR's context class for ctx has listener and visitor methods:
    all but a labeled rule's own context."""
    rule = native.RULE_NAMES[ctx.getRuleIndex()]
    return not native.ALT_NAMES[ctx.getRuleIndex()] or type(ctx).__name__ != rule[0].upper() + rule[1:] + "Context"


def same(native, a, b, nodes):
    """Whether ANTLR's value a (a context, terminal node, token, None or a list
    of them) is galop's b; nodes maps each context's id to galop's node."""
    if isinstance(a, list):
        return isinstance(b, list) and len(a) == len(b) and all(same(native, x, y, nodes) for x, y in zip(a, b))
    if a is None:
        return b is None
    if isinstance(a, ParserRuleContext):
        return isinstance(b, native.Node) and nodes.get(id(a)) == b.index
    if not isinstance(b, native.Terminal):
        return False
    tok = getattr(a, "symbol", a)
    return ((tok.type, tok.text, tok.line, tok.column) == (b.type, b.text, b.line, b.column) and
            (tok is a or isinstance(a, ErrorNode) == b.is_error))


def describe(native, v):
    """ANTLR's or galop's value v (see same), for a message."""
    if isinstance(v, list):
        return "[" + ", ".join(describe(native, x) for x in v) + "]"
    if isinstance(v, native.Node):
        return "%s@%d" % (type(v).__name__, v.start)
    if isinstance(v, native.Terminal):
        return "%r@%d:%d" % (v.text, v.line, v.column)
    if isinstance(v, ParserRuleContext):
        return "%s@%d" % (type(v).__name__, v.start.tokenIndex)
    return repr(v if v is None else getattr(v, "symbol", v).text)


class Events(ParseTreeListener):
    """Records what ANTLR's ParseTreeWalker tells a listener, as galop's walk
    must tell its listener."""

    def __init__(self, native):
        self.native = native
        self.out = []

    def enterEveryRule(self, ctx):
        self.out.append("enterEveryRule")
        if has_methods(self.native, ctx):
            self.out.append("enter" + kind(ctx))

    def exitEveryRule(self, ctx):
        if has_methods(self.native, ctx):
            self.out.append("exit" + kind(ctx))
        self.out.append("exitEveryRule")

    def visitTerminal(self, node):
        self.out.append("t " + node.getText())

    def visitErrorNode(self, node):
        self.out.append("e " + node.getText())


def galop_events(native, grammar, root):
    """What galop's walk tells its listener for root."""
    out = []
    listener = getattr(native, api_name(grammar) + "Listener")()
    for name in vars(type(listener)):
        if name.startswith(("enter", "exit")):
            setattr(listener, name, lambda node, name=name: out.append(name))
    listener.visitTerminal = lambda t: out.append("t " + t.get_text())
    listener.visitErrorNode = lambda t: out.append("e " + t.get_text())
    native.walk(listener, root)
    return out


def antlr_visits(native, tree):
    """What galop's visitor must visit for ANTLR's tree, in order: the method
    of each node that has one, and the tokens."""
    out, stack = [], [tree]
    while stack:
        t = stack.pop()
        if isinstance(t, ParserRuleContext):
            if has_methods(native, t):
                out.append("visit" + kind(t))
            stack.extend(reversed(list(t.getChildren())))
        else:
            out.append(("e " if isinstance(t, ErrorNode) else "t ") + t.getText())
    return out


def galop_visits(native, grammar, root):
    """What galop's visitor visits for root: each method returns its name and
    its children's results, as aggregateResult joins them."""
    base = getattr(native, api_name(grammar) + "Visitor")

    class Recorder(base):
        def defaultResult(self):
            return []

        def aggregateResult(self, aggregate, nextResult):
            return aggregate + nextResult

        def visitTerminal(self, node):
            return ["t " + node.get_text()]

        def visitErrorNode(self, node):
            return ["e " + node.get_text()]

    for name in vars(base):
        if name.startswith("visit") and name not in ("visit", "visitChildren", "visitTerminal", "visitErrorNode"):
            setattr(Recorder, name, lambda self, node, name=name: [name] + self.visitChildren(node))
    return Recorder().visit(root)


def api_problem(native, grammar, tree, root):
    """Compares galop's typed API on root, the root of a tree equal to ANTLR's
    tree, with ANTLR's generated contexts: for each node its class (XContext
    and XNode), each of ANTLR's getters and galop's labels; then the events of
    a walk and the visits of a visitor. Returns the first difference, or
    None; and the number of nodes compared."""
    pairs, stack = [], [(tree, root)]
    while stack:
        ctx, node = stack.pop()
        pairs.append((ctx, node))
        kids = node.children
        stack.extend((ctx.getChild(i), k) for i, k in reversed(list(enumerate(kids))) if isinstance(k, native.Node))
    nodes = {id(ctx): node.index for ctx, node in pairs}
    for ctx, node in pairs:
        where = "%s at token %d: " % (type(node).__name__, node.start)
        if type(node).__name__ != kind(ctx) + "Node":
            return where + "ANTLR's context is a " + type(ctx).__name__, len(pairs)
        for name, indexed in antlr_getters(ctx):
            g = getattr(node, escaped(native, name), None)
            if not callable(g):
                return where + "no getter " + name, len(pairs)
            calls = [()] + ([(i,) for i in range(-1, ctx.getChildCount() + 1)] if indexed else [])
            for args in calls:
                want, got = getattr(ctx, name)(*args), g(*args)
                if not same(native, want, got, nodes):
                    return where + "%s%r is %s, ANTLR's %s" % (name, args, describe(native, got), describe(native, want)), len(pairs)
        for label in galop_labels(native, node):
            field = label[:-1] if label.endswith("_") and escaped(native, label[:-1]) == label else label
            want, got = getattr(ctx, field), getattr(node, label)
            if not same(native, want, got, nodes):
                return where + "%s is %s, ANTLR's %s" % (label, describe(native, got), describe(native, want)), len(pairs)
    events = Events(native)
    ParseTreeWalker.DEFAULT.walk(events, tree)
    got = galop_events(native, grammar, root)
    if events.out != got:
        return "the walk's events differ:\n  ANTLR %s\n  galop %s" % (str(events.out)[:400], str(got)[:400]), len(pairs)
    want, got = antlr_visits(native, tree), galop_visits(native, grammar, root)
    if want != got:
        return "the visits differ:\n  ANTLR %s\n  galop %s" % (str(want)[:400], str(got)[:400]), len(pairs)
    return None, len(pairs)


def shard(inputs):
    """This shard's inputs when Bazel shards the test: every
    TEST_TOTAL_SHARDS-th input from the TEST_SHARD_INDEX-th, so each shard
    gets samples, mutants, pairs and corpus files alike, and the shards
    together check every input once. Touching TEST_SHARD_STATUS_FILE tells
    Bazel the test shards."""
    status = os.environ.get("TEST_SHARD_STATUS_FILE")
    if status:
        open(status, "a").close()
    total = int(os.environ.get("TEST_TOTAL_SHARDS", "1"))
    if total <= 1:
        return inputs
    return inputs[int(os.environ["TEST_SHARD_INDEX"])::total]


def main(argv):
    # The test fails if ANTLR accepts no input. With --none-valid, for a start
    # rule ANTLR accepts nothing from, it fails if ANTLR accepts one, or if fewer
    # than 50 inputs were compared.
    none_valid = "--none-valid" in argv
    argv = [a for a in argv if a != "--none-valid"]
    r = runfiles.Create()
    grammar, base, start, sample_path = argv[:4]
    lexer_cls = getattr(importlib.import_module(grammar + "Lexer"), grammar + "Lexer")
    parser_cls = getattr(importlib.import_module(grammar + "Parser"), grammar + "Parser")
    native_lexer = importlib.import_module(base + "_lexer")
    native = importlib.import_module(base + "_parser")
    parse = getattr(native, "parse_" + start)
    recover = getattr(native, "parse_" + start + "_with_recovery")

    sentences = samples(r.Rlocation(sample_path))
    inputs = [("sample %d" % i, s) for i, s in enumerate(sentences)]
    inputs += [("mutant %d" % i, s) for i, s in enumerate(mutants(sentences, native_lexer, random.Random(1)))]
    inputs += [("pair %d" % i, a + "\n" + b) for i, (a, b) in enumerate(zip(sentences[::2], sentences[1::2]))]
    if len(argv) > 4:
        with open(r.Rlocation(argv[4]), encoding="utf-8") as f:
            for line in f:
                name, location = line.rstrip("\n").split("\t")
                with open(r.Rlocation(location), encoding="utf-8") as src:
                    inputs.append((name, src.read()))
    inputs = shard(inputs)

    def antlr_parse(text):
        """ANTLR's parse of text: its tree, the parser's errors (a Counter) and
        every error, the lexer's and the parser's (a Recorder)."""
        lexer = lexer_cls(InputStream(text))
        lexer.removeErrorListeners()
        recorder = Recorder()
        lexer.addErrorListener(recorder)
        parser = parser_cls(CommonTokenStream(lexer))
        parser.removeErrorListeners()
        counter = Counter()
        parser.addErrorListener(counter)
        parser.addErrorListener(recorder)
        # ANTLR's Python target escapes a rule named like a reserved word
        # (input_).
        tree = getattr(parser, start + "_" if hasattr(parser, start + "_") else start)()
        return tree.toStringTree(recog=parser), counter, recorder, tree

    def clear_next_tokens():
        # Undo the runtime's leak (see the module's docstring).
        for st in parser_cls.atn.states:
            st.nextTokenWithinRule = None

    def fresh_parse(text):
        """antlr_parse as in a fresh process: with empty DFAs and caches,
        which are put back after."""
        saved = parser_cls.decisionsToDFA, parser_cls.sharedContextCache
        parser_cls.decisionsToDFA = [DFA(ds, i) for i, ds in enumerate(parser_cls.atn.decisionToState)]
        parser_cls.sharedContextCache = PredictionContextCache()
        clear_next_tokens()
        try:
            return antlr_parse(text)
        finally:
            parser_cls.decisionsToDFA, parser_cls.sharedContextCache = saved
            clear_next_tokens()

    problems = []
    times = [0.0, 0.0]
    valid = 0
    api_nodes = 0

    def check_api(name, text, ctx, root, what):
        nonlocal api_nodes
        problem, n = api_problem(native, grammar, ctx, root)
        api_nodes += n
        if problem is not None:
            problems.append("%s %r: the typed API%s differs: %s" % (name, text[:80], what, problem))
    for name, text in inputs:
        t0 = time.perf_counter()
        want, counter, recorder, ctx = antlr_parse(text)
        t1 = time.perf_counter()
        try:
            root = parse(native_lexer.lex(text))
            got = root.to_string_tree()
            error = None
        except native.ParseError as e:
            got, error = None, e
        times[0] += t1 - t0
        times[1] += time.perf_counter() - t1
        if not recorder.errors:
            valid += 1
            if got != want:
                problems.append("%s %r:\n  ANTLR %s\n  galop %s" % (name, text[:80], want, got if error is None else error))
            else:
                check_api(name, text, ctx, root, "")
            continue
        clear_next_tokens()
        want, counter, recorder, ctx = fresh_parse(text)
        if counter.errors == 0:
            if got != want:
                problems.append("%s %r:\n  ANTLR %s\n  galop %s" % (name, text[:80], want, got if error is None else error))
        elif error is None:
            problems.append("%s %r: ANTLR reports %d syntax errors, galop none:\n  galop %s" % (name, text[:80], counter.errors, got))
        elif (error.line, error.column, error.msg) != counter.first:
            problems.append("%s %r: different first errors:\n  ANTLR %d:%d %s\n  galop %d:%d %s"
                            % ((name, text[:80]) + counter.first + (error.line, error.column, error.msg)))
        tokens = native_lexer.lex(text)
        root, errors = recover(tokens)
        got_errors = [(e.line, e.column, e.msg) for e in native.merge_errors(tokens, root, errors)]
        if root.to_string_tree() != want:
            problems.append("%s %r: different recovered trees:\n  ANTLR %s\n  galop %s" % (name, text[:80], want, root.to_string_tree()))
        elif got_errors != recorder.errors:
            problems.append("%s %r: different errors:\n  ANTLR %s\n  galop %s" % (name, text[:80], recorder.errors, got_errors))
        else:
            check_api(name, text, ctx, root, " of the recovered tree")
    print("%d inputs (%d valid), %d problems; ANTLR %.2fs, galop %.2fs; the typed API compared on %d nodes"
          % (len(inputs), valid, len(problems), times[0], times[1], api_nodes))
    for p in problems[:10]:
        print(p)
    if len(problems) > 10:
        print("... %d in all" % len(problems))
    missed = valid > 0 or len(inputs) < 50 if none_valid else valid == 0
    return 1 if problems or missed else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
