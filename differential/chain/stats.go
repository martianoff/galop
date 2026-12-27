package chain

// Files and Statements size the performance gate's input (see Input): about
// 35,000 tokens, past which galop's prediction caches used to start over
// (both of them, on this input), and within the bounds of both now.
const (
	Files      = 10
	Statements = 20
)

// Stats is the work one parse did, as the generated parser counts it.
type Stats = chainGalopStats

// Parse lexes and parses src as prog, as ParseProg does, and reports the
// parse's work.
func Parse(src string) (Stats, error) {
	ts := ChainLex(src)
	if len(ts.Errors) > 0 {
		return Stats{}, &ts.Errors[0]
	}
	p := newchainGalopParser(ts)
	rule := ChainRULE_prog
	_, _, err := p.run(chainGalopRuleFuncs[rule], chainGalopRuleStartState[rule], chainGalopRuleRepairs[rule])
	return p.stats, err
}

// Caches is the state of the process's prediction caches: for the SLL DFA
// and the full-context cache, the states and contexts of the current
// generation and how many times the cache started over.
type Caches struct {
	SLLStates, SLLContexts, SLLResets    int
	FullStates, FullContexts, FullResets int
}

// CachesNow reports the prediction caches.
func CachesNow() Caches {
	var c Caches
	c.SLLStates, _, c.SLLResets = chainGalopDFAStats()
	c.FullStates, _, c.FullResets = chainGalopFullStats()
	chainGalopDFA.mu.Lock()
	c.SLLContexts = len(chainGalopDFA.gen.Load().pr.pool.kind)
	chainGalopDFA.mu.Unlock()
	chainGalopFull.mu.RLock()
	c.FullContexts = len(chainGalopFull.gen.Load().pr.pool.kind)
	chainGalopFull.mu.RUnlock()
	return c
}
