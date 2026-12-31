package native

// Parsed is what a parse gave: the tree as ToStringTree prints it, the
// index of the token it stopped at, and the work it did.
type Parsed struct {
	Tree  string
	Next  int
	Stats prefixGalopStats
}

// ParseWithStats parses src as stat, as ParseStat does, and counts the work.
func ParseWithStats(src string) (Parsed, error) {
	return parse(src, (*prefixGalopParser).ruleStat, PrefixRULE_stat, false)
}

// ParseAgainWithStats parses src as again, as ParseAgain does, and counts the
// work.
func ParseAgainWithStats(src string) (Parsed, error) {
	return parse(src, (*prefixGalopParser).ruleAgain, PrefixRULE_again, false)
}

// ParseLL parses src as stat in LL mode from the first token, as every parse
// of an entry rule that does not end with EOF once did.
func ParseLL(src string) (Parsed, error) {
	return parse(src, (*prefixGalopParser).ruleStat, PrefixRULE_stat, true)
}

func parse(src string, rule func(*prefixGalopParser) int32, index int, ll bool) (Parsed, error) {
	p := newprefixGalopParser(PrefixLex(src))
	var root int32
	var err error
	if ll {
		p.ll = true
		root, err = p.attempt(rule)
	} else {
		_, root, err = p.run(rule, prefixGalopRuleStartState[index], false)
	}
	if err != nil {
		return Parsed{Stats: p.stats}, err
	}
	return Parsed{Tree: PrefixNodeRef{p.tree, root}.ToStringTree(), Next: p.pos, Stats: p.stats}, nil
}
