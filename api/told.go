package api

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"

	"sigs.k8s.io/yaml"

	"github.com/eigen-hq/eigen-platform/internal/modeltext"
)

// Brief is what an AI gets of each entry of a list whose entries hold far
// more than a look over them needs (x-brief, E-1201), and the operation that
// has all of one.
type Brief struct {
	Keep  []string `json:"keep"`
	Whole string   `json:"whole"`
}

// briefs are the lists with x-brief, by their path and by the path that
// calls them by name.
var briefs = sync.OnceValue(func() map[string]*Brief {
	var doc struct {
		Paths map[string]struct {
			Get struct {
				ID    string `json:"operationId"`
				Brief *Brief `json:"x-brief"`
			} `json:"get"`
		} `json:"paths"`
	}
	out := map[string]*Brief{}
	if yaml.Unmarshal(OpenAPI, &doc) != nil {
		return out // the contract's tests say what is wrong
	}
	for path, item := range doc.Paths {
		if item.Get.Brief != nil {
			out[path], out["/v0/operations/"+item.Get.ID] = item.Get.Brief, item.Get.Brief
		}
	}
	return out
})

// Told is what the API answered at path as a model reads it, about n bytes
// at most: the same for the cell's agents and for people's own assistants.
func Told(path string, body []byte, n int) string {
	said := modeltext.None(path, body)
	at, _, _ := strings.Cut(path, "?")
	if b := briefs()[at]; b != nil {
		if short, ok := b.of(body); ok {
			said, body = said+fmt.Sprintf("[in short, without what is empty or no: %s has all of one]\n", b.Whole), short
		}
	}
	return said + modeltext.Answer(body, n)
}

// of is a list with what b keeps of each entry, without what is empty.
func (b *Brief) of(body []byte) ([]byte, bool) {
	var list []map[string]json.RawMessage
	if json.Unmarshal(body, &list) != nil || len(list) == 0 {
		return nil, false
	}
	for _, entry := range list {
		for k, v := range entry {
			if !slices.Contains(b.Keep, k) || slices.Contains([]string{"null", "[]", "{}", `""`, "false"}, string(v)) {
				delete(entry, k)
			}
		}
	}
	short, err := json.Marshal(list)
	return short, err == nil
}
