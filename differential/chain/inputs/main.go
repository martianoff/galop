// Command inputs writes the performance gates' Chain.g4 input (see
// input.Input) as a JSON array of strings.
package main

import (
	"encoding/json"
	"os"

	"github.com/martianoff/galop/differential/chain/input"
)

func main() {
	if err := json.NewEncoder(os.Stdout).Encode(input.Input(input.Files, input.Statements)); err != nil {
		panic(err)
	}
}
