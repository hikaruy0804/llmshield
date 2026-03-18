package main

import (
	"fmt"
	"os"

	"github.com/hikaruy/llmshield/internal/cli"
)

func main() {
	// The CLI package owns argument parsing and command dispatch.
	if err := cli.Run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
