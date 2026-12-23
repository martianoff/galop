// A test grammar whose only code is semantic predicates, in TypeScript: the
// native parser walks in SLL mode first, and again in LL mode where that
// pass fails (see sllCode in galop's typescript/code_emit.gala). The
// predicates read the input, a token's attribute and the parser's members,
// in a rule, in prediction and in a left-recursive rule, one with a fail
// option. e's decision is an SLL conflict that only the caller settles: the
// SLL pass takes its first alternative on `c x b ;` and fails, and LL mode
// takes the second. gcc's is one that full-context prediction settles with
// its predicate.
grammar TsPreds;

@members {
  // short says whether text is a name of fewer than three letters.
  short(text: string | undefined): boolean {
    return text !== undefined && text.length < 3;
  }
}

prog : stat* EOF ;

stat
    : 'a' e 'b' ';'
    | 'c' e ';'
    | {this.short(this._input.LT(1)?.text)}? ID '=' expr ';'
    | ID '=' expr ';'
    | 'n' INT {Number($INT.text) < 100}?<fail='too big'> ';'
    | gcc ';'
    ;

e : {this._input.LT(2)?.text !== 'y'}? 'x' | 'x' 'b' ;

gcc : {this._input.LT(1)?.text !== 'q'}? ID | ID 'e' ;

expr
    : expr {this._input.LT(1)?.text === '+'}? '+' expr
    | expr '*' expr
    | {this.short(this._input.LT(1)?.text)}? ID
    | ID
    | INT
    | '(' expr ')'
    ;

ID : [a-z]+ ;
INT : [0-9]+ ;
WS : [ \t\r\n]+ -> skip ;
