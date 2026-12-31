package antlr

import "github.com/antlr4-go/antlr/v4"

// GalopStats is the work of p's last parse.
func (p *PrefixGalopParser) GalopStats() PrefixGalopStats { return p.stats }

// Parser is ANTLR's parser or galop's antlr flavor.
type Parser interface {
	antlr.Parser
	Stat() IStatContext
	Again() IAgainContext
}
