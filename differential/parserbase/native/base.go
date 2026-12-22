package native

import (
	"fmt"
	"strings"
)

// PgParserBase is Pg.g4's superclass for galop's native parser: the port of
// ../antlr/base.go, which embeds galop's base parser in place of ANTLR's and
// has no constructor (NewPgParser sets the base). Its methods are the same.
type PgParserBase struct {
	*PgBaseParser
}

// ParseRoutineBody records the routine bodies of the statement being parsed
// and the token after them.
func (p *PgParserBase) ParseRoutineBody() {
	stmt, ok := p.GetParserRuleContext().(*StmtContext)
	if !ok {
		Trace = append(Trace, "not in a statement")
		return
	}
	for _, item := range stmt.AllCreatefunc_opt_item() {
		if s := item.Sconst(); s != nil {
			Trace = append(Trace, fmt.Sprintf("body %q", GetRoutineBodyString(s.(*SconstContext))))
		}
	}
	Trace = append(Trace, fmt.Sprintf("then %q at rule %d", p.GetTokenStream().LT(1).GetText(), p.GetParserRuleContext().GetRuleIndex()))
}

// OnlyAcceptableOps says whether the next token is an operator that may
// end an expression.
func (p *PgParserBase) OnlyAcceptableOps() bool {
	token := p.GetTokenStream().LT(1)
	if token == nil {
		return false
	}
	switch token.GetText() {
	case "!", "!!", "!=-":
		return true
	default:
		return false
	}
}

// TrimQuotes drops a constant's first character and its last two, as
// PostgreSQLParserBase's does.
func TrimQuotes(s string) string {
	if len(s) < 3 {
		return ""
	}
	return s[1 : len(s)-2]
}

func unquote(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		b.WriteByte(s[i])
		if s[i] == '\'' && i < len(s)-1 && s[i+1] == '\'' {
			i++
		}
	}
	return b.String()
}

// GetRoutineBodyString is the text of a routine body, as
// PostgreSQLParserBase's: it reads the constant through the contexts'
// getters.
func GetRoutineBodyString(rule *SconstContext) string {
	if rule == nil || rule.Anysconst() == nil {
		return ""
	}
	any := rule.Anysconst().(*AnysconstContext)
	if s := any.StringConstant(); s != nil {
		return unquote(TrimQuotes(s.GetText()))
	}
	if s := any.EscapeStringConstant(); s != nil {
		return TrimQuotes(s.GetText())
	}
	var b strings.Builder
	for _, node := range any.AllDollarText() {
		b.WriteString(node.GetText())
	}
	return b.String()
}
