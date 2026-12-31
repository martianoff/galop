package antlr

import "github.com/antlr4-go/antlr/v4"

// ListenBase is the superclass of SuperListenLexer, whose tokens it makes
// through BaseLexer's token loop.
type ListenBase struct {
	*antlr.BaseLexer
	// Interpreter hides BaseLexer's (see //differential/superclass): the
	// lexer's constructor sets it, and NextToken hands it to BaseLexer when
	// BaseLexer's is nil.
	Interpreter *antlr.LexerATNSimulator
}

// CountFrom makes the lexer count its lines from line.
func (l *ListenBase) CountFrom(line int) { l.Interpreter.Line = line }

func (l *ListenBase) NextToken() antlr.Token {
	if l.BaseLexer.Interpreter == nil {
		l.BaseLexer.Interpreter = l.Interpreter
	}
	return l.BaseLexer.NextToken()
}
