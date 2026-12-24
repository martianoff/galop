// Semantic predicates whose values change from one statement to the next
// while full-context prediction meets them under the same call stack (see
// flip_test.go): galop's full-context cache keys such start states by the
// predicates' values. They read the parser's tokens and its rules'
// arguments, and one runs only past another; the only package state records
// where that one ran unguarded, so parsers on several goroutines at once each
// see their own values.
grammar Flip;

@parser::header {
import "sync/atomic"
}

@parser::members {
// la is the text of the token i ahead.
func (p *FlipParser) la(i int) string {
	t := p.GetTokenStream().LT(i)
	if t == nil {
		return ""
	}
	return t.GetText()
}

// Unguarded has bit i set where cg2's predicate ran at token i, below 64,
// while cg's, which guards it, failed: ANTLR's full-context closure reaches
// cg2's only past cg's.
var Unguarded atomic.Uint64

// guarded is cg2's predicate, recording where it runs unguarded.
func (p *FlipParser) guarded() bool {
	if t := p.GetTokenStream().LT(1); t != nil && t.GetText() != "a" && t.GetTokenIndex() < 64 {
		Unguarded.Or(1 << t.GetTokenIndex())
	}
	return true
}
}

prog : stmt* EOF ;

// Each rule below is called from two statements whose follows differ, so
// SLL prediction meets a conflict there and full-context prediction, under
// the statement's call stack, settles it.
stmt
    : 'c' cc 'e' ';'                         # CTok
    | 'h' cc ';'                             # HTok
    | 'f' x=ID cf[$x.text == "a"] 'e' ';'    # FArg
    | 'g' y=ID cf[$y.text != "a"] ';'        # GArg
    | 'k' cn 'e' ';'                         # KCall
    | 'm' cn ';'                             # MCall
    | 'q' cg 'e' ';'                         # QGuard
    | 'r' cg ';'                             # RGuard
    ;

// In each rule below, the first and the third alternative read the same
// tokens and their predicates never both hold: SLL prediction can't settle
// the conflict when either holds (two alternatives pass), and full-context
// prediction takes the first or the third by the predicates' values, under
// the same call stack. The third calls id3, so the trees tell them apart.

// Predicates on the token where the decision starts, which full-context
// prediction evaluates with the input there.
cc : {p.la(1) == "a"}? ID | ID 'e' | {p.la(1) == "b"}? id3 ;

// Predicates on the rule's argument (they refer to an attribute), which
// full-context prediction evaluates in the decision's own rule invocation.
cf[bool on] : {$on}? ID | ID 'e' | {!$on}? id3 ;

// Predicates in rules the decision's alternatives call.
cn : cp | ID 'e' | cq ;
cp : {p.la(1) != "z"}? ID ;
cq : {p.la(1) == "z"}? id3 ;

// A predicate past another on the same path, which ANTLR's full-context
// closure evaluates only where the first holds.
cg : {p.la(1) == "a"}? cg2 | ID 'e' | {p.la(1) == "b"}? id3 ;
cg2 : {p.guarded()}? ID ;

id3 : ID ;

ID : [a-z]+ ;
WS : [ \t\r\n]+ -> skip ;
