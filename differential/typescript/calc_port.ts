// A visitor and a listener written against ANTLR's generated contexts for
// Calc.g4, ported to galop's typed API: classes renamed (AssignContext to
// AssignNode), list getters renamed (expr_list() to expr()), and the rest as
// it was. It is compiled with tsc --strict against galop's calc_parser.ts,
// and port_test.mjs checks that it gives what the same code gives on ANTLR's
// trees (antlrRender there).

import {
  AssignNode, BlockNode, CalcListener, CalcVisitor, ExprNode, FactorNode, IfNode, Node, PrimaryNode, PrintNode,
  ProgNode, TermNode, parseProg, walk,
} from "./calc_parser.js";

// Printer writes a Calc program with its operators' grouping made explicit.
class Printer extends CalcVisitor<string> {
  protected defaultResult(): string {
    return "";
  }

  visitProg(ctx: ProgNode): string {
    return ctx.stat().map((s) => this.visit(s)).join("\n");
  }

  visitAssign(ctx: AssignNode): string {
    return ctx._target!.text + " := " + this.visit(ctx._value!);
  }

  visitPrint(ctx: PrintNode): string {
    return "print(" + ctx._args.map((a) => this.visit(a)).join(", ") + ")";
  }

  visitBlock(ctx: BlockNode): string {
    return "{ " + ctx._body.map((s) => this.visit(s)).join("; ") + " }";
  }

  visitIf(ctx: IfNode): string {
    const otherwise = ctx._otherwise;
    return "if " + this.visit(ctx._cond!) + " then " + this.visit(ctx._then!) +
      (otherwise !== null ? " else " + this.visit(otherwise) : "");
  }

  visitExpr(ctx: ExprNode): string {
    let acc = this.visit(ctx._left!);
    const ops = ctx._ops;
    const rights = ctx._rights;
    for (let i = 0; i < ops.length; i++) {
      acc = "(" + acc + " " + ops[i].text + " " + this.visit(rights[i]) + ")";
    }
    return acc;
  }

  // term labels its operators op, which keeps the last one only, so this
  // reads the operators between the factors from the children.
  visitTerm(ctx: TermNode): string {
    let acc = this.visit(ctx.factor(0)!);
    for (let i = 1; i < ctx.childCount; i += 2) {
      acc = "(" + acc + " " + ctx.getChild(i)!.getText() + " " + this.visit(ctx.getChild(i + 1)!) + ")";
    }
    return acc;
  }

  visitFactor(ctx: FactorNode): string {
    return ctx._inner !== null ? "-" + this.visit(ctx._inner) : this.visit(ctx._atom!);
  }

  visitPrimary(ctx: PrimaryNode): string {
    if (ctx._name !== null) {
      return ctx._name.text + "(" + ctx._args.map((a) => this.visit(a)).join(", ") + ")";
    }
    const literal = ctx.INT() ?? ctx.ID();
    return literal !== null ? literal.getText() : "[" + this.visit(ctx.expr(0)!) + "]";
  }
}

// Targets lists the names assigned to, in the order a walk meets them, and
// how deep in blocks each is.
class Targets extends CalcListener {
  depth = 0;
  out: string[] = [];

  enterBlock(): void {
    this.depth++;
  }

  exitBlock(): void {
    this.depth--;
  }

  enterAssign(ctx: AssignNode): void {
    this.out.push(ctx._target!.text + "@" + this.depth);
  }
}

/** render prints text's program and the names it assigns to. */
export function render(text: string): string {
  const tree: Node = parseProg(text);
  const targets = new Targets();
  walk(targets, tree);
  return new Printer().visit(tree) + "\nassigns " + targets.out.join(" ");
}
