package native

// PlSqlLexerBase is PlSqlLexer.g4's superclass for galop's native lexer,
// which embeds it; the lexer's predicates are its methods below, as the
// native lexer gives the grammar's code the members of ANTLR's lexer.
type PlSqlLexerBase struct{}

// IsNewlineAtPos reports whether the code point pos places from the input's
// position (LA's offset) is a newline or out of the input.
func (l *PlSqlLexer) IsNewlineAtPos(pos int) bool {
	c := l.GetInputStream().LA(pos)
	return c == -1 || c == '\n'
}

// IsQQuoteDelimiter reports whether a q'...' string's closing delimiter, the
// code point before the input's position, matches its opening one, the third
// of the token.
func (l *PlSqlLexer) IsQQuoteDelimiter() bool {
	input := l.GetInputStream()
	opening, closing := input.LA(l.TokenStartCharIndex+2-input.Index()), input.LA(-2)
	switch opening {
	case '[':
		return closing == ']'
	case '{':
		return closing == '}'
	case '<':
		return closing == '>'
	case '(':
		return closing == ')'
	}
	return closing == opening
}
