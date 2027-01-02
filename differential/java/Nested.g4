// A predicate that parses with its own parser's class (see NestedTest.java). The
// decision after an inner stat is ambiguous, so prediction goes on with full
// context, whose start state evaluates the predicate: the parse it makes builds
// states of the same prediction caches in the middle of that.
grammar Nested;

@lexer::members {
/** unused is code that is not Go, as the grammars left out for the Go target have. */
boolean unused;
}

@parser::members {
/** inner is what the predicate asks. */
public java.util.function.BooleanSupplier inner = () -> true;
}

// The action keeps the parser from walking in SLL mode first.
prog  : stat EOF {inner = () -> true;} ;
stat  : IF stat ( {inner.getAsBoolean()}? ELSE stat | ) | X ;
// The same without a predicate, so its full-context prediction is cached.
plain : IF plain ( ELSE plain | ) | X ;
IF    : 'if' ;
ELSE  : 'else' ;
X     : 'x' ;
WS    : ' '+ -> skip ;
