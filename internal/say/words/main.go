// Command words keeps the words files of internal/say in step with the Go
// source (E-1134): it writes what is new as "?", moves what moved, takes out
// what is gone, and tells how much waits for its German.
//
//	go run ./internal/say/words
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/eigen-hq/eigen-platform/internal/say"
	"github.com/eigen-hq/eigen-platform/internal/say/source"
)

func main() {
	root := flag.String("root", ".", "the repository")
	flag.Parse()
	if err := run(*root); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(root string) error {
	tree, err := source.Load(root)
	if err != nil {
		return err
	}
	texts := tree.Texts()
	for _, lang := range say.Languages() {
		dir := filepath.Join(root, "internal", "say", lang)
		had, err := read(dir)
		if err != nil {
			return err
		}
		now := source.Files(texts, had)
		open, all := 0, 0
		for name, f := range now {
			for _, e := range f.Entries {
				all++
				if e.Text == say.Open {
					open++
				}
			}
			p := filepath.Join(dir, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(p, []byte(f.String()), 0o644); err != nil {
				return err
			}
		}
		for name := range had {
			if _, ok := now[name]; !ok {
				if err := os.Remove(filepath.Join(dir, filepath.FromSlash(name))); err != nil {
					return err
				}
			}
		}
		fmt.Printf("%s: %d sentences in %d files, %d wait for their words\n", lang, all, len(now), open)
	}
	return nil
}

// read gives the words files below a folder as they are on the disk.
func read(dir string) (map[string]string, error) {
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(p) != ".txt" {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(b)
		return err
	})
	return out, err
}
