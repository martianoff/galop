package antlr

// Kept is for how many error strategies p keeps the state, and MaxKept the most
// it keeps.
func Kept(p *CallsGalopParser) int { return len(p.kept) }

const MaxKept = CallsGalopMaxKept
