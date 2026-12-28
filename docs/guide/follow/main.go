// Command follow notes in the guide's German pages which state of the English
// page they follow (E-1620). Run it at the root of the repo, once the German
// page says what the English one says now:
//
//	go run ./docs/guide/follow restore backups
package main

import (
	"fmt"
	"os"
	"regexp"

	"github.com/eigen-hq/eigen-platform/docs/guide"
)

var english = regexp.MustCompile(`(?m)^english: .*$`)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "follow: name the pages that follow their English one now, such as: go run ./docs/guide/follow restore")
		os.Exit(2)
	}
	for _, slug := range os.Args[1:] {
		if err := follow(slug); err != nil {
			fmt.Fprintln(os.Stderr, "follow:", err)
			os.Exit(1)
		}
	}
}

func follow(slug string) error {
	from, err := os.ReadFile("docs/guide/" + slug + ".md")
	if err != nil {
		return err
	}
	name := "docs/guide/de/" + slug + ".md"
	page, err := os.ReadFile(name)
	if err != nil {
		return err
	}
	at := english.FindIndex(page)
	if at == nil {
		return fmt.Errorf("%s has no line english: among its fields", name)
	}
	out := string(page[:at[0]]) + "english: " + guide.State(from) + string(page[at[1]:])
	return os.WriteFile(name, []byte(out), 0o644)
}
