// Command light holds the programs that need no cluster client, and so take
// a few megabytes of memory: the sensor runs on every machine.
package main

import (
	"github.com/eigen-hq/eigen-platform/internal/program"
	"github.com/eigen-hq/eigen-platform/internal/program/mover"
	"github.com/eigen-hq/eigen-platform/internal/program/names"
	"github.com/eigen-hq/eigen-platform/internal/program/sensor"
)

func main() {
	program.Start(map[string]func(){"mover": mover.Main, "names": names.Main, "sensor": sensor.Main})
}
