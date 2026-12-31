package cypher

import "github.com/antlr4-go/antlr/v4"

// errorCount counts syntax errors.
type errorCount struct {
	*antlr.DefaultErrorListener
	n int
}

func (c *errorCount) SyntaxError(antlr.Recognizer, any, int, int, string, antlr.RecognitionException) {
	c.n++
}

// LL parses q with a fresh ANTLR parser in its default LL mode, as a
// generated parser is used out of the box, and reports whether it parsed.
func LL(q string) bool {
	errs := &errorCount{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := NewCypherLexer(antlr.NewInputStream(q))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := NewCypherParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	p.OC_Cypher()
	return errs.n == 0
}

// Galop parses q with galop's antlr flavor, used as ANTLR's generated parser
// is out of the box (a fresh lexer and parser per query), and reports
// whether it parsed.
func Galop(q string) bool {
	errs := &errorCount{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := NewCypherGalopLexer(antlr.NewInputStream(q))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := NewCypherGalopParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	p.OC_Cypher()
	return errs.n == 0
}

// Lex runs galop's lexer alone over q, to its end.
func Lex(q string) {
	lexer := NewCypherGalopLexer(antlr.NewInputStream(q))
	lexer.RemoveErrorListeners()
	antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel).Fill()
}

// Stats is the work one parse of the antlr flavor did, as the generated
// parser counts it.
type Stats = CypherGalopStats

// GalopWithStats parses q with galop's antlr flavor, as Galop does without
// error listeners, and reports the first pass's work and whether q parsed.
func GalopWithStats(q string) (Stats, bool) {
	lexer := NewCypherGalopLexer(antlr.NewInputStream(q))
	lexer.RemoveErrorListeners()
	p := NewCypherGalopParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.read()
	rule := CypherParserRULE_oC_Cypher
	_, err := p.parse(p.ruleOC_Cypher, CypherGalopRuleStartState[rule], CypherGalopRuleRepairs[rule])
	return p.stats, err == nil
}
