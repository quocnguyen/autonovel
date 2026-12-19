// Command autonovel is the Go port of NovelForge: a local, file-backed workflow
// engine for long-form fiction.
package main

import (
	"fmt"
	"os"
)

const version = "0.1.0-dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Println("autonovel", version)
		return
	}
	fmt.Fprintln(os.Stderr, "autonovel: no commands implemented yet (port in progress)")
	os.Exit(2)
}
