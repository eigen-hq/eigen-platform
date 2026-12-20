package deploy

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The local cell builds its operator image again only when a source it
// names changed: it names every source the image is built from, or a
// change there keeps the old image.
func TestLocalUpHashesEveryOperatorSource(t *testing.T) {
	up, err := os.ReadFile("local-up.sh")
	if err != nil {
		t.Fatal(err)
	}
	line := regexp.MustCompile(`build_image cell-operator operator "\$root" "\$CELL_NAME" ([^)]*)\)`).FindSubmatch(up)
	if line == nil {
		t.Fatal("local-up.sh builds no operator image")
	}
	hashed := strings.Fields(string(line[1]))
	docker, err := os.ReadFile("../Dockerfile")
	if err != nil {
		t.Fatal(err)
	}
	var sources []string
	for _, m := range regexp.MustCompile(`(?m)^COPY (?:--[^ ]+ )*(.+) \S+$`).FindAllStringSubmatch(string(docker), -1) {
		if strings.Contains(m[0], "--from=") {
			continue
		}
		sources = append(sources, strings.Fields(m[1])...)
	}
	for _, m := range regexp.MustCompile(`\./(cmd/[a-z]+)`).FindAllStringSubmatch(string(docker), -1) {
		if m[1] != "cmd/bridge" {
			sources = append(sources, m[1])
		}
	}
	for _, s := range sources {
		if s == "./" || slices.ContainsFunc(hashed, func(h string) bool { return s == h || strings.HasPrefix(s, h+"/") }) {
			continue
		}
		if s != "cmd" { // the build copies all of cmd; the binaries it builds are checked one by one
			t.Errorf("the operator image is built from %s, which local-up.sh does not hash", s)
		}
	}
}
