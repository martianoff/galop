// Package deferred parses two grammars with one plain action each, derived
// from corpus grammars (see BUILD.bazel), with galop's native flavor, whose
// first pass logs such actions and runs them once the parse has succeeded
// (docs/DESIGN.md, "Deferred actions"), and with ANTLR's parser. The
// performance gate times them (//differential/cmd/perfgate, inputs
// gala-actions and plan-actions); the test holds the actions run to ANTLR's.
//
// The actions count into package variables, so a parse here runs on one
// goroutine at a time.
package deferred

import (
	"github.com/antlr4-go/antlr/v4"

	ga "github.com/martianoff/galop/differential/deferred/gala/antlr"
	gn "github.com/martianoff/galop/differential/deferred/gala/native"
	pa "github.com/martianoff/galop/differential/deferred/plan/antlr"
	pn "github.com/martianoff/galop/differential/deferred/plan/native"
)

// errorCount counts the syntax errors reported to it.
type errorCount struct {
	*antlr.DefaultErrorListener
	n int
}

func (c *errorCount) SyntaxError(antlr.Recognizer, any, int, int, string, antlr.RecognitionException) {
	c.n++
}

func newErrorCount() *errorCount {
	return &errorCount{DefaultErrorListener: antlr.NewDefaultErrorListener()}
}

// GalaNative parses GALA source src as sourceFile with galop's native
// flavor, stopping at the first syntax error, and returns whether it parsed
// and how many actions ran.
func GalaNative(src string) (ok bool, actions int) {
	gn.Decls = 0
	_, err := gn.ParseSourceFile(gn.GalaActionsLex(src))
	return err == nil, gn.Decls
}

// GalaRecover parses src as GalaNative does but recovers from syntax errors
// as ANTLR does, and returns whether it found none and how many actions ran.
func GalaRecover(src string) (ok bool, actions int) {
	gn.Decls = 0
	_, errs := gn.ParseSourceFileWithRecovery(gn.GalaActionsLex(src))
	return len(errs) == 0, gn.Decls
}

// GalaLex runs galop's native lexer alone.
func GalaLex(src string) { gn.GalaActionsLex(src) }

// galaANTLR parses src with ANTLR's parser in prediction mode mode, and
// returns whether it parsed and how many actions ran.
func galaANTLR(src string, mode int) (ok bool, actions int) {
	ga.Decls = 0
	errs := newErrorCount()
	lexer := ga.NewGalaActionsLexer(antlr.NewInputStream(src))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := ga.NewGalaActionsParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.GetInterpreter().SetPredictionMode(mode)
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	p.SourceFile()
	return errs.n == 0, ga.Decls
}

// GalaLL parses src with ANTLR's parser as it is used out of the box, in
// LL mode: the parse that says which actions run, and how often.
func GalaLL(src string) (ok bool, actions int) { return galaANTLR(src, antlr.PredictionModeLL) }

// GalaSLLFirst parses src with ANTLR's fastest route, the GALA compiler's:
// SLL prediction, and LL again from the start after a syntax error (which
// runs the actions of the failed pass again).
func GalaSLLFirst(src string) (ok bool, actions int) {
	if ok, actions = galaANTLR(src, antlr.PredictionModeSLL); ok {
		return ok, actions
	}
	return GalaLL(src)
}

// PlanNative parses Milvus expression q as expr with galop's native
// flavor, stopping at the first syntax error, and returns whether it parsed
// and how many actions ran.
func PlanNative(q string) (ok bool, actions int) {
	pn.Names = 0
	_, err := pn.ParseExpr(pn.PlanActionsLex(q))
	return err == nil, pn.Names
}

// PlanRecover is GalaRecover for PlanActions.g4.
func PlanRecover(q string) (ok bool, actions int) {
	pn.Names = 0
	_, errs := pn.ParseExprWithRecovery(pn.PlanActionsLex(q))
	return len(errs) == 0, pn.Names
}

// PlanLex runs galop's native lexer alone.
func PlanLex(q string) { pn.PlanActionsLex(q) }

// planANTLR is galaANTLR for PlanActions.g4.
func planANTLR(q string, mode int) (ok bool, actions int) {
	pa.Names = 0
	errs := newErrorCount()
	lexer := pa.NewPlanActionsLexer(antlr.NewInputStream(q))
	lexer.RemoveErrorListeners()
	lexer.AddErrorListener(errs)
	p := pa.NewPlanActionsParser(antlr.NewCommonTokenStream(lexer, antlr.TokenDefaultChannel))
	p.GetInterpreter().SetPredictionMode(mode)
	p.RemoveErrorListeners()
	p.AddErrorListener(errs)
	p.Expr()
	return errs.n == 0, pa.Names
}

// PlanLL is GalaLL for PlanActions.g4.
func PlanLL(q string) (ok bool, actions int) { return planANTLR(q, antlr.PredictionModeLL) }

// PlanSLLFirst is GalaSLLFirst for PlanActions.g4.
func PlanSLLFirst(q string) (ok bool, actions int) {
	if ok, actions = planANTLR(q, antlr.PredictionModeSLL); ok {
		return ok, actions
	}
	return PlanLL(q)
}
