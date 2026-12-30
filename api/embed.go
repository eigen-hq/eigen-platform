// Package api holds the platform API contract (openapi.yaml) and, in
// v1alpha1, the cell's own resources.
package api

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"sync"

	"sigs.k8s.io/yaml"
)

// OpenAPI is the contract of the platform API.
//
//go:embed openapi.yaml
var OpenAPI []byte

// asJSON is the contract as JSON. YAML takes four times as long to read, and
// each reader wants something else of it.
var asJSON = sync.OnceValues(func() ([]byte, error) { return yaml.YAMLToJSON(OpenAPI) })

// JSON is the contract as JSON, for programs that read it from the cell.
func JSON() ([]byte, error) { return asJSON() }

// Contract reads into out what it has fields for: a map holds all of it.
func Contract(out any) error {
	doc, err := asJSON()
	if err == nil {
		err = json.Unmarshal(doc, out)
	}
	if err != nil {
		return fmt.Errorf("openapi.yaml: %w", err)
	}
	return nil
}
