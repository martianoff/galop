"""Checks a port of ANTLR visitor and listener code to galop's typed API.

Usage: port_test.py <samples>

Printer and Targets below are written against galop's native Calc parser
(calc_parser), ported from the same code written against the contexts ANTLR
generates for Calc.g4 (antlr_render): the context classes renamed (AssignContext
to AssignNode), getText to get_text, and the rest as it was. On every
galop-sample sentence in <samples> that ANTLR parses without an error, both
must give the same text.
"""

import sys

import calc_parser
from antlr4 import CommonTokenStream, InputStream
from antlr4.tree.Tree import ParseTreeListener, ParseTreeWalker
from CalcLexer import CalcLexer
from CalcParser import CalcParser
from python.runfiles import runfiles

from differential.python.parser_test import samples


class Printer(calc_parser.CalcVisitor):
    """Writes a Calc program with its operators' grouping made explicit."""

    def visitProg(self, ctx):
        return "\n".join(self.visit(s) for s in ctx.stat())

    def visitAssign(self, ctx):
        return ctx.target.text + " := " + self.visit(ctx.value)

    def visitPrint(self, ctx):
        return "print(" + ", ".join(self.visit(a) for a in ctx.args) + ")"

    def visitBlock(self, ctx):
        return "{ " + "; ".join(self.visit(s) for s in ctx.body) + " }"

    def visitIf(self, ctx):
        out = "if " + self.visit(ctx.cond) + " then " + self.visit(ctx.then)
        return out + (" else " + self.visit(ctx.otherwise) if ctx.otherwise is not None else "")

    def visitExpr(self, ctx):
        acc = self.visit(ctx.left)
        for op, right in zip(ctx.ops, ctx.rights):
            acc = "(%s %s %s)" % (acc, op.text, self.visit(right))
        return acc

    def visitTerm(self, ctx):
        # term labels its operators op, which keeps the last one only, so
        # this reads the operators between the factors from the children.
        acc = self.visit(ctx.factor(0))
        for i in range(1, ctx.child_count, 2):
            acc = "(%s %s %s)" % (acc, ctx.get_child(i).get_text(), self.visit(ctx.get_child(i + 1)))
        return acc

    def visitFactor(self, ctx):
        return "-" + self.visit(ctx.inner) if ctx.inner is not None else self.visit(ctx.atom)

    def visitPrimary(self, ctx):
        if ctx.name is not None:
            return ctx.name.text + "(" + ", ".join(self.visit(a) for a in ctx.args) + ")"
        literal = ctx.INT() or ctx.ID()
        return literal.get_text() if literal is not None else "[" + self.visit(ctx.expr(0)) + "]"


class Targets(calc_parser.CalcListener):
    """Lists the names assigned to, in the order a walk meets them, and how
    deep in blocks each is."""

    def __init__(self):
        self.depth = 0
        self.out = []

    def enterBlock(self, ctx):
        self.depth += 1

    def exitBlock(self, ctx):
        self.depth -= 1

    def enterAssign(self, ctx):
        self.out.append("%s@%d" % (ctx.target.text, self.depth))


def render(text):
    """The port: text's program, and the names it assigns to."""
    tree = calc_parser.parse_prog(text)
    targets = Targets()
    calc_parser.walk(targets, tree)
    return Printer().visit(tree) + "\nassigns " + " ".join(targets.out)


def antlr_print(ctx):
    """Printer as written for ANTLR's contexts, the code the port started
    from."""
    name = type(ctx).__name__
    if name == "ProgContext":
        return "\n".join(antlr_print(s) for s in ctx.stat())
    if name == "AssignContext":
        return ctx.target.text + " := " + antlr_print(ctx.value)
    if name == "PrintContext":
        return "print(" + ", ".join(antlr_print(a) for a in ctx.args) + ")"
    if name == "BlockContext":
        return "{ " + "; ".join(antlr_print(s) for s in ctx.body) + " }"
    if name == "IfContext":
        out = "if " + antlr_print(ctx.cond) + " then " + antlr_print(ctx.then)
        return out + (" else " + antlr_print(ctx.otherwise) if ctx.otherwise is not None else "")
    if name == "ExprContext":
        acc = antlr_print(ctx.left)
        for op, right in zip(ctx.ops, ctx.rights):
            acc = "(%s %s %s)" % (acc, op.text, antlr_print(right))
        return acc
    if name == "TermContext":
        acc = antlr_print(ctx.factor(0))
        for i in range(1, ctx.getChildCount(), 2):
            acc = "(%s %s %s)" % (acc, ctx.getChild(i).getText(), antlr_print(ctx.getChild(i + 1)))
        return acc
    if name == "FactorContext":
        return "-" + antlr_print(ctx.inner) if ctx.inner is not None else antlr_print(ctx.atom)
    if name == "PrimaryContext":
        if ctx.name is not None:
            return ctx.name.text + "(" + ", ".join(antlr_print(a) for a in ctx.args) + ")"
        literal = ctx.INT() or ctx.ID()
        return literal.getText() if literal is not None else "[" + antlr_print(ctx.expr(0)) + "]"
    raise ValueError("no case for " + name)


class AntlrTargets(ParseTreeListener):
    """Targets as written for ANTLR's contexts."""

    def __init__(self):
        self.depth = 0
        self.out = []

    def enterEveryRule(self, ctx):
        if isinstance(ctx, CalcParser.BlockContext):
            self.depth += 1
        elif isinstance(ctx, CalcParser.AssignContext):
            self.out.append("%s@%d" % (ctx.target.text, self.depth))

    def exitEveryRule(self, ctx):
        if isinstance(ctx, CalcParser.BlockContext):
            self.depth -= 1


def antlr_render(text):
    """render on ANTLR's tree, or None when ANTLR reports an error."""
    parser = CalcParser(CommonTokenStream(CalcLexer(InputStream(text))))
    parser.removeErrorListeners()
    tree = parser.prog()
    if parser.getNumberOfSyntaxErrors() > 0:
        return None
    targets = AntlrTargets()
    ParseTreeWalker.DEFAULT.walk(targets, tree)
    return antlr_print(tree) + "\nassigns " + " ".join(targets.out)


def main(argv):
    problems, valid = [], 0
    for text in samples(runfiles.Create().Rlocation(argv[0])):
        want = antlr_render(text)
        if want is None:
            continue
        valid += 1
        got = render(text)
        if got != want:
            problems.append("%r:\n  ANTLR %s\n  galop %s" % (text[:80], want[:300], got[:300]))
    print("%d valid inputs, %d problems" % (valid, len(problems)))
    for p in problems[:10]:
        print(p)
    return 1 if problems or valid == 0 else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
