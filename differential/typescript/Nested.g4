// A predicate that parses with its own parser's module (see nested_test.mjs). The
// decision after an inner stat is ambiguous, so prediction goes on with full
// context, whose start state evaluates the predicate: the parse it makes builds
// states of the same prediction caches in the middle of that.
grammar Nested;

@header {
/** inner is what the predicate asks. */
export const inner: { holds: () => boolean } = { holds: () => true };
}

// The action keeps the parser from walking in SLL mode first.
prog  : stat EOF {inner.holds = () => true;} ;
stat  : IF stat ( {inner.holds()}? ELSE stat | ) | X ;
// The same without a predicate, so its full-context prediction is cached.
plain : IF plain ( ELSE plain | ) | X ;
// With an action after an ambiguity no predicate settles.
acts  : plain EOF {inner.holds = () => true;} ;
IF    : 'if' ;
ELSE  : 'else' ;
X     : 'x' ;
WS    : ' '+ -> skip ;
