package workload

import "testing"

// TestInputParses checks that the gate's input is valid and that both
// parsers run the same actions on it.
func TestInputParses(t *testing.T) {
	for i, src := range Input(Files, Statements) {
		nerrs, nacts := Native(src)
		aerrs, aacts := ANTLR(src)
		if nerrs != 0 || aerrs != 0 || nacts != aacts || nacts < Statements {
			t.Fatalf("file %d: native %d errors %d actions, ANTLR %d errors %d actions", i, nerrs, nacts, aerrs, aacts)
		}
	}
}
