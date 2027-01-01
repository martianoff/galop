// Semantic predicates, for galop's antlr flavor against ANTLR's Go target
// (see preds_test.go): predicates that decide alternatives, in the
// decision's own rule and in rules it calls, before and after the
// decision's first token, past an action, reading the rule's attributes or
// the tokens around them, inside a loop and a left-recursive rule, with and
// without a fail option (a string's escapes kept as text, as ANTLR writes
// them), in SLL and in full-context prediction (reading the next token, which
// it reads where the decision starts), with an action ending a binary
// alternative of a left-recursive rule. Actions change what the predicates
// read as the parse goes, and record what they saw in Trace.
grammar Preds;

@parser::members {
// Trace records what the grammar's actions saw, in order.
var Trace []string

// Keywords are the identifiers the `kw` statements declared so far.
var Keywords = map[string]bool{}

// Plus says whether `+` may join expressions; a `plus` statement flips it.
var Plus = true

func tr(format string, args ...interface{}) {
	Trace = append(Trace, fmt.Sprintf(format, args...))
}

// la is the text of the token i ahead, or behind for i < 0.
func (p *PredsParser) la(i int) string {
	t := p.GetTokenStream().LT(i)
	if t == nil {
		return ""
	}
	return t.GetText()
}

// adjacent says the token before the current one ends where it starts.
func (p *PredsParser) adjacent() bool {
	a, b := p.GetTokenStream().LT(-1), p.GetTokenStream().LT(1)
	return a != nil && b != nil && a.GetStop()+1 == b.GetStart()
}
}

prog : (s=stmt { tr("stmt %s", $s.text) })* EOF ;

stmt
    : 'kw' ID ';' { Keywords[$ID.text] = true }                                  # Kw
    | 'plus' ';' { Plus = !Plus }                                                # Flip
    | {Keywords[p.la(1)]}? ID expr? ';' { tr("cmd %s", $ID.text) }               # Cmd
    | expr ';' { tr("expr %s", $expr.text) }                                     # ExprStmt
    | 'if' expr stmt ('else' stmt)?                                              # If
    | '{' stmt* '}'                                                              # Block
    | 'n' n=INT {$n.int > 2}?<fail='too\tsmall \'n\' \u00e9 \\'> ';'                              # Small
    | 'm' m=INT {$m.int % 2 == 0}?<fail={fmt.Sprintf("odd %s", $m.text)}> ';'    # Even
    | 'w' ({p.la(1) != "stop"}? ID | INT)+ ID? ';'                               # Words
    | 'g' tag[1] tag[0] ';'                                                      # Tags
    | 'a' { tr("before") } {Plus}? ID ';'                                        # After
    | ID '.' {p.adjacent()}? ID ';'                                              # Dot
    | ID '.' ID ID ';'                                                           # Spaced
    | 'p' list { tr("list") } ';'                                                # PList
    | 'p' list {Plus}? ID ';'                                                    # PItem
    | 'c' cc ';'                                                                 # COne
    | 'd' cc 'e' ';'                                                             # DTwo
    | 'c3' cd ';'                                                                # CThree
    | 'd4' cd 'e' ';'                                                            # DFour
    | 'c5' ce ';'                                                                # CFive
    | 'd6' ce 'e' ';'                                                            # DSix
    | 'h7' held[1] held[0] ';'                                                   # HeldTwo
    ;

// cc's decision is an SLL conflict that full-context prediction settles,
// with the predicate evaluated there.
cc : {Plus}? ID | ID 'e' ;

// cd's predicate reads the next token: full-context prediction evaluates it
// with the input where the decision starts.
cd : {p.la(1) != "e"}? ID | ID 'e' ;

// ce's conflict shows tokens past where it starts.
ce : {p.la(1) != ";"}? ID ID | ID ID 'e' ;

tag[int k]
    : {$k > 0}? ID
    | ID INT
    | INT
    ;

// held's predicate reads an attribute after a call: ANTLR's Go runtime counts
// the call after its return too, and so does not evaluate the predicate in
// prediction. It takes the first alternative, where the predicate then fails.
held[int k]
    : nothing {$k > 0}? ID
    | ID
    ;

nothing : ;

list : ID (',' ID)* ;

expr
    : expr op=('*' | '/') expr { tr("muldiv %s", $op.text) }
    | expr '+' {Plus}? expr
    | {!Keywords[p.la(1)]}? ID
    | INT
    | '(' expr ')'
    ;

INT : [0-9]+ ;
ID : [a-z]+ ;
WS : [ \t\r\n]+ -> skip ;
