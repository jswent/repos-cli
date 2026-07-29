// Command repos clones and manages git repositories under a standard directory layout.
package main

import (
	"os"

	"github.com/jswent/repos-cli/internal/cli"
)

func main() {
	os.Exit(cli.Main())
}
