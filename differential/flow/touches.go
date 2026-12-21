package flow

import "github.com/antlr4-go/antlr/v4"

// Touches says whether the next tokens are a name (an ID, or IDs joined by
// dots) whose '(' follows it with nothing between: a call, where `f (x)` is
// the name f and then (x). It is Flow.g4's predicate on calls and names, for
// ANTLR's parser and galop's antlr flavor alike (which evaluates it with
// ANTLR's parser, its token stream where ANTLR's parse has it).
func (p *FlowParser) Touches() bool {
	s := p.GetTokenStream()
	if s.LA(1) != FlowParserID {
		return false
	}
	k := 1
	for s.LA(k+1) == FlowParserDOT && s.LA(k+2) == FlowParserID {
		k += 2
	}
	return s.LA(k+1) == FlowParserLPAREN && adjacent(s.LT(k), s.LT(k+1))
}

// Adjacent says whether the last token read and the next one touch: a
// number's unit (2s).
func (p *FlowParser) Adjacent() bool {
	s := p.GetTokenStream()
	return adjacent(s.LT(-1), s.LT(1))
}

// adjacent says whether token b starts where token a ends.
func adjacent(a, b antlr.Token) bool {
	return a != nil && b != nil && a.GetStop()+1 == b.GetStart()
}
