// Command autonovel is a local, file-backed workflow engine for long-form
// fiction, and an MCP server for AI hosts. It is a Go port of NovelForge.
package main

import (
	"fmt"
	"os"

	"github.com/quocnguyen/autonovel/internal/cli"
)

func main() {
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if err := cli.Run(os.Args[1:], cwd, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		os.Exit(1)
	}
}
