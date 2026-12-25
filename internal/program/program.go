// Package program starts one of the programs a binary holds, by the name it
// was called with. The platform's programs share most of their code, so the
// image holds them in three binaries, with one link per program (E-1111).
package program

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	_ "github.com/eigen-hq/eigen-platform/internal/memlimit" // every program keeps inside its memory
)

// Start runs the program named like the running command: /api, a link to
// the binary, runs programs["api"].
func Start(programs map[string]func()) {
	run, ok := programs[filepath.Base(os.Args[0])]
	if !ok {
		fmt.Fprintf(os.Stderr, "%s starts by a link named like one of its programs: %s\n", os.Args[0], strings.Join(slices.Sorted(maps.Keys(programs)), ", "))
		os.Exit(2)
	}
	run()
}
