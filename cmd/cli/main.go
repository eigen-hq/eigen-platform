// The command people work with in the terminal of their own computer
// (E-1890). It reaches a cell only through the platform API.
package main

import (
	"os"

	"github.com/eigen-hq/eigen-platform/internal/cli"
)

func main() { os.Exit(cli.Main(os.Args[1:])) }
