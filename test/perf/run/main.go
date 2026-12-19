// The report of the performance tests (E-590), and their read-only run
// against a live cell:
//
//	go run ./test/perf/run report <folder>  what make perf measured
//	go run ./test/perf/run live <folder>    measures the cell at CELL_PERF_URL
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"time"

	"github.com/eigen-hq/eigen-platform/test/perf"
)

func main() {
	ok, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(2)
	}
	if !ok {
		os.Exit(1)
	}
}

func run(args []string) (bool, error) {
	if len(args) != 2 || args[0] != "report" && args[0] != "live" {
		return false, fmt.Errorf("usage: perf report|live <folder>")
	}
	dir := args[1]
	rows, err := measured(dir)
	name := "report.json"
	if args[0] == "live" {
		name = "live.json"
		rows, err = live()
	}
	if err != nil {
		return false, err
	}
	rep, err := perf.Judge(rows)
	if err != nil {
		return false, err
	}
	if err := rep.Print(os.Stdout); err != nil {
		return false, err
	}
	out := filepath.Join(dir, name)
	fmt.Println("As JSON:", out)
	return rep.OK, perf.Save(out, rep)
}

// measured reads the rows each part of make perf left.
func measured(dir string) ([]perf.Row, error) {
	var rows []perf.Row
	for _, name := range []string{"api.json", "console.json"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("nothing was measured: %w", err)
		}
		var part []perf.Row
		if err := json.Unmarshal(b, &part); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		rows = append(rows, part...)
	}
	return rows, nil
}

// live measures a running cell with GET alone. Address and token come from
// the environment and are written nowhere.
func live() ([]perf.Row, error) {
	base, token := os.Getenv("CELL_PERF_URL"), os.Getenv("CELL_PERF_TOKEN")
	if base == "" || token == "" {
		return nil, fmt.Errorf("set CELL_PERF_URL to the API's address (https://api.<domain>) and CELL_PERF_TOKEN to an admin's access token, both in the environment")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	reads, err := perf.Reads(".")
	if err != nil {
		return nil, err
	}
	c := perf.NewCell(base, token, 5)
	c.Pause = 100 * time.Millisecond // half the calls a second one caller may make
	return c.Routes(ctx, reads, "live", "livepages")
}
