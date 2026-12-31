package antlr

import (
	"fmt"

	"github.com/antlr4-go/antlr/v4"
)

// textAhead is the text of the current token and the four after it.
func (p *ReadsParser) textAhead() string {
	ts := p.GetTokenStream()
	return ts.GetTextFromInterval(antlr.NewInterval(ts.Index(), ts.Index()+4))
}

// hiddenAhead counts the off-channel tokens after the current one.
func (p *ReadsParser) hiddenAhead() string {
	ts := p.GetTokenStream().(*antlr.CommonTokenStream)
	return fmt.Sprint(len(ts.GetHiddenTokensToRight(ts.Index(), -1)))
}
