// Code after decisions that no lookahead of a few tokens settles: each
// alternative starts with an expression, which nests, so after `(` or `[` the
// decision is left to runtime prediction whatever comes next, and galop tests no
// further token before that (see DecisionPlan.WithoutIdleTests in analysis/).
// Reading a token ahead reports the lexer's errors before it. Each alternative's
// action reports an error of its own, so the order of the errors shows how far
// the parser had read when it chose, which must be as far as ANTLR's. A program that
// starts with `!` has none of these reports, so that some have no error.
grammar Idle;

@header {
/** trace is the alternatives chosen, in order. */
export const trace: string[] = [];
}

@parser::members {
  quiet = false;

  /** seen records what, with the next token, and reports it unless quiet. */
  seen(what: string): void {
    trace.push(what + " " + this.getCurrentToken().text);
    if (!this.quiet) {
      this.notifyErrorListeners("seen " + what, this.getCurrentToken(), undefined);
    }
  }
}

prog : ('!' {this.quiet = true;})? stat* EOF ;
stat : {this.seen("plain");} e ';'
     | {this.seen("assign");} e '=' e ';'
     | {this.seen("field");} e '.' ID ';'
     | {this.seen("bang");} '[' e ']' '!' ;
e : ID | '(' e ')' | '[' e ']' | '-' e ;
ID : [a-z]+ ;
WS : [ \n]+ -> skip ;
