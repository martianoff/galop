package native

// ActionsBase is the superclass of the native Actions lexer. A native
// lexer's superclass has no ANTLR lexer to build on: it adds members the
// grammar's code may use, here a count of the lexers made.
type ActionsBase struct {
	Made int
}
