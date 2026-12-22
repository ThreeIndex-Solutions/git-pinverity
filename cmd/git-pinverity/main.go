package main

import (
	"fmt"
	"os"

	"github.com/ThreeIndex-Solutions/git-pinverity/internal/cli"
)

func main() {
	if err := cli.Execute(); err != nil {
		code := cli.ExitCode(err)
		if ee, ok := err.(*cli.ExitError); ok && ee.Err == nil {
			os.Exit(code)
		}
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(code)
	}
}
