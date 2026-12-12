package nativegala

// SetItems turns on or off (it is on by default) the generated parser's
// search item by item, which retries a failed item of sourceFile's loops on
// its own rather than the whole file: off, the first pass and its search go
// over the whole input, as galop's parsers did before. For tests that compare
// the two; it changes the whole process, so such a test must not run in
// parallel with others.
func SetItems(on bool) { galaGalopItemsOff = !on }
