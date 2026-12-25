// Package apptools holds what real apps offer an AI (MCP's tools/list), as
// each of them answered it to a person who may do everything there. The
// platform treats every app alike; these are here because a search that is
// right for ten made-up tools says nothing about four hundred real ones.
//
// They are taken from the apps' own answers: run the app's demo, ask its MCP
// endpoint for tools/list, and write one tool a line.
package apptools

import (
	"embed"
	"encoding/json"
	"io/fs"
	"slices"
	"strings"
)

//go:embed *.json
var lists embed.FS

// Apps are the apps there is a list of, by their names in the catalog.
func Apps() []string {
	files, err := fs.Glob(lists, "*.json")
	if err != nil {
		panic(err) // the pattern is right
	}
	var out []string
	for _, f := range files {
		out = append(out, strings.TrimSuffix(f, ".json"))
	}
	slices.Sort(out)
	return out
}

// Of is what app offers, nil without a list.
func Of(app string) []json.RawMessage {
	raw, err := lists.ReadFile(app + ".json")
	if err != nil {
		return nil
	}
	var out []json.RawMessage
	if err := json.Unmarshal(raw, &out); err != nil {
		panic("test/apptools/" + app + ".json: " + err.Error())
	}
	return out
}
