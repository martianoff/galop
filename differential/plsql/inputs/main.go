// Command inputs writes the performance gates' PL/SQL input (see
// input.Input) as a JSON array of strings, with the keywords of the
// PlSqlLexer.g4 its argument names.
package main

import (
	"encoding/json"
	"os"

	"github.com/martianoff/galop/differential/plsql/input"
)

func main() {
	grammar, err := os.ReadFile(os.Args[1])
	if err != nil {
		panic(err)
	}
	if err := json.NewEncoder(os.Stdout).Encode(input.Input(input.Keywords(string(grammar)), input.Files, input.Lines)); err != nil {
		panic(err)
	}
}
