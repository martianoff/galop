package workload

import "testing"

// TestInput checks the performance gate's input: every program parses, one in
// four runs actions, and the native parser runs as many as ANTLR's.
func TestInput(t *testing.T) {
	ran := 0
	for i, src := range Input(Files, Statements) {
		errs, actions := Native(src)
		wantErrs, want := SLLFirst(src)
		if errs != 0 || wantErrs != 0 || actions != want {
			t.Fatalf("program %d: galop %d errors, %d actions; ANTLR %d errors, %d actions\n%s", i, errs, actions, wantErrs, want, src)
		}
		if actions > 0 {
			ran++
		}
	}
	if ran < Files/5 || ran > Files/4 {
		t.Errorf("%d of %d programs run actions", ran, Files)
	}
}
