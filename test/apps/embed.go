// Package apps holds the reference apps the tests install, one manifest per
// directory: <app>/manifest.yaml. The catalog people see is package catalog.
package apps

import "embed"

// FS holds the manifests.
//
//go:embed */manifest.yaml
var FS embed.FS
