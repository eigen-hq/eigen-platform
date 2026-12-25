// Command platform holds the operator and the platform API.
package main

import (
	"github.com/eigen-hq/eigen-platform/internal/program"
	"github.com/eigen-hq/eigen-platform/internal/program/api"
	"github.com/eigen-hq/eigen-platform/internal/program/operator"
)

func main() {
	program.Start(map[string]func(){"operator": operator.Main, "api": api.Main})
}
