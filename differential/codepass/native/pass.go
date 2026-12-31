package native

// Skips reports whether most parses that start at prog go without a first
// pass now, since the passes before were wasted.
func Skips() bool { return passGalopPassed[PassRULE_prog].wasted.Load() >= passGalopWasted }

// Skip makes the next parses that start at prog go without a first pass, as
// after many wasted ones.
func Skip() {
	c := &passGalopPassed[PassRULE_prog]
	c.wasted.Store(passGalopWasted)
	c.skipped.Store(0)
}

// Reset forgets how the passes went.
func Reset() { passGalopPassed[PassRULE_prog].wasted.Store(0) }

// TreeRead is how far the parse that built r's tree had read.
func TreeRead(r PassNodeRef) int { return r.t.Read }
