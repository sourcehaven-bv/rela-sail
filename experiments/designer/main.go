//go:build sqlite

// Validate synthetic plans in disposable documents through Sail's actual builder.
// Input is one JSON array of changes per line. No paths come from the model.
package main

import (
	"bufio"
	"encoding/json"
	"os"

	"github.com/Sourcehaven-BV/rela-sail/internal/designer"
)

func main() {
	sc := bufio.NewScanner(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	for sc.Scan() {
		_, err := designer.Build(designer.Request{Body: sc.Bytes()})
		result := ""
		if err != nil {
			result = err.Error()
		}
		if err := enc.Encode(result); err != nil {
			panic(err)
		}
	}
	if err := sc.Err(); err != nil {
		panic(err)
	}
}
