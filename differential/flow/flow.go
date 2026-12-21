package flow

import "github.com/antlr4-go/antlr/v4"

// errorCount counts the syntax errors reported to it.
type errorCount struct {
	*antlr.DefaultErrorListener
	n int
}

func (c *errorCount) SyntaxError(antlr.Recognizer, any, int, int, string, antlr.RecognitionException) {
	c.n++
}

// Galop parses src as a program with galop's antlr flavor, used as ANTLR's
// generated parser is out of the box, and reports whether it parsed.
func Galop(src string) bool {
	errs := &errorCount{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := NewFlowGalopLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := NewFlowGalopParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	p.Program()
	return errs.n == 0
}

// SLLFirst parses src as a program with ANTLR's parser by ANTLR's fastest
// route: SLL prediction first, and LL again from the start only after an
// SLL syntax error. It reports whether src parsed.
func SLLFirst(src string) bool {
	errs := &errorCount{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := NewFlowLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	tokens := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	p := NewFlowParser(tokens)
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	interp := p.GetInterpreter()
	interp.SetPredictionMode(antlr.PredictionModeSLL)
	p.Program()
	if errs.n > 0 {
		errs.n = 0
		tokens.Seek(0)
		p.SetInputStream(tokens)
		interp.SetPredictionMode(antlr.PredictionModeLL)
		p.Program()
	}
	return errs.n == 0
}

// Lex lexes src with galop's lexer, as Galop does.
func Lex(src string) {
	lexer := NewFlowGalopLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel).Fill()
}

// Stats is the work one parse did, as galop's parser counts it.
type Stats = FlowGalopStats

// ParseWithStats parses src as a program with galop's antlr flavor, as
// Galop does, and reports the parse's work and whether it parsed: a parse
// that took one pass was settled by its SLL walk (see codeParse in the
// generated parser).
func ParseWithStats(src string) (Stats, bool) {
	errs := &errorCount{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := NewFlowGalopLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := NewFlowGalopParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	p.Program()
	return p.stats, errs.n == 0
}
