// Package plsql is ANTLR's Go lexer for grammars-v4's PlSqlLexer.g4, galop's
// antlr flavor next to it (galop's native flavor is in plsql/native) and
// their superclass; the input the performance gates lex with them is in
// plsql/input.
package plsql

import "github.com/antlr4-go/antlr/v4"

// PlSqlLexerBase is PlSqlLexer.g4's superclass for ANTLR's lexer and galop's
// antlr flavor: the two predicates the grammar's rules call.
type PlSqlLexerBase struct {
	*antlr.BaseLexer
}

// IsNewlineAtPos reports whether the code point pos places from the input's
// position (LA's offset) is a newline or out of the input.
func (l *PlSqlLexerBase) IsNewlineAtPos(pos int) bool {
	c := l.GetInputStream().LA(pos)
	return c == antlr.TokenEOF || c == '\n'
}

// IsQQuoteDelimiter reports whether a q'...' string's closing delimiter, the
// code point before the input's position, matches its opening one, the third
// of the token.
func (l *PlSqlLexerBase) IsQQuoteDelimiter() bool {
	input := l.GetInputStream()
	return closes(input.LA(l.TokenStartCharIndex+2-input.Index()), input.LA(-2))
}

// closes reports whether closing ends a q'...' string opened with opening:
// a bracket by its pair, any other code point by itself.
func closes(opening, closing int) bool {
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
