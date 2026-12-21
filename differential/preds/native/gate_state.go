package native

// Gate, Closed and Small are what Gate.g4's predicates read; the antlr
// package has the same.

// Gate opens the predicates {Gate}? and closes {!Gate}? and {Closed()}?.
var Gate bool

// Closed is !Gate.
func Closed() bool { return !Gate }

// Small fails, with the fail option's message.
func Small() bool { return false }
