package api

import "testing"

// Every call an AI can make takes what its path names. One of them, the way
// to take back a rule that lets commands run by themselves (E-531), took no
// number: "n" without quotes is a no in YAML.
func TestAnAICanNameWhatAPathNames(t *testing.T) {
	for op := range theOperations(t) {
		path, _ := op.takes["path"].(map[string]any)
		takes, _ := path["properties"].(map[string]any)
		for _, name := range pathName.FindAllStringSubmatch(op.Path, -1) {
			if takes[name[1]] == nil {
				t.Errorf("%s takes no %s: it knows %v", op.ID, name[1], takes)
			}
		}
	}
}
