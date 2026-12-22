// Package postgres measures galop's antlr flavor on grammars-v4's
// PostgreSQL grammar, whose parser has a superclass, an action and a
// semantic predicate that ends every expression, on PostgreSQL's regression
// test scripts (upstream/examples). It parses them as a drop-in for ANTLR's
// generated parser does (Galop), by ANTLR's fastest route (SLLFirst) and as
// ANTLR's parser does out of the box (LL), each with a fresh lexer and parser
// per script.
package postgres

import (
	"embed"
	"io/fs"
	"slices"

	"github.com/antlr4-go/antlr/v4"

	pg "github.com/martianoff/galop/differential/postgres/parser"
)

//go:embed upstream/examples/*.sql
var examples embed.FS

// Input is the scripts the performance gate parses, in name order.
func Input() []string {
	names, err := fs.Glob(examples, "upstream/examples/*.sql")
	if err != nil {
		panic(err)
	}
	slices.Sort(names)
	srcs := make([]string, len(names))
	for i, name := range names {
		b, err := examples.ReadFile(name)
		if err != nil {
			panic(err)
		}
		srcs[i] = string(b)
	}
	return srcs
}

// errorCount counts the syntax errors reported to it.
type errorCount struct {
	*antlr.DefaultErrorListener
	n int
}

func (c *errorCount) SyntaxError(antlr.Recognizer, any, int, int, string, antlr.RecognitionException) {
	c.n++
}

// Galop parses src with galop's antlr flavor, lexer and parser, used as
// ANTLR's generated ones are out of the box, and reports whether it parsed.
func Galop(src string) bool {
	errs := &errorCount{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := pg.NewPostgreSQLGalopLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := pg.NewPostgreSQLGalopParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	p.Root()
	return errs.n == 0
}

// SLLFirst parses src with ANTLR's lexer and parser by ANTLR's fastest
// route: SLL prediction first, and LL again from the start only after an
// SLL syntax error. It reports whether src parsed.
func SLLFirst(src string) bool {
	errs := &errorCount{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := pg.NewPostgreSQLLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	tokens := antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel)
	p := pg.NewPostgreSQLParser(tokens)
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	interp := p.GetInterpreter()
	interp.SetPredictionMode(antlr.PredictionModeSLL)
	p.Root()
	if errs.n > 0 {
		errs.n = 0
		tokens.Seek(0)
		p.SetInputStream(tokens)
		interp.SetPredictionMode(antlr.PredictionModeLL)
		p.Root()
	}
	return errs.n == 0
}

// LL parses src with ANTLR's lexer and parser in its default LL mode, as a
// generated parser is used out of the box, and reports whether it parsed.
func LL(src string) bool {
	errs := &errorCount{DefaultErrorListener: antlr.NewDefaultErrorListener()}
	lexer := pg.NewPostgreSQLLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := pg.NewPostgreSQLParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	p.Root()
	return errs.n == 0
}

// Lex lexes src with galop's lexer, as Galop does.
func Lex(src string) {
	lexer := pg.NewPostgreSQLGalopLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel).Fill()
}
