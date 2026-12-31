package native

import "fmt"

// textAhead is the text of the current token and the four after it.
func (p *ReadsParser) textAhead() string {
	ts := p.GetTokenStream()
	return ts.GetTextFromInterval(ReadsInterval{Start: ts.Index(), Stop: ts.Index() + 4})
}

// hiddenAhead counts the off-channel tokens after the current one.
func (p *ReadsParser) hiddenAhead() string {
	ts := p.GetTokenStream()
	return fmt.Sprint(len(ts.GetHiddenTokensToRight(ts.Index(), -1)))
}
