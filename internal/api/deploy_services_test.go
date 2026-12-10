package api

import (
	"encoding/json"
	"testing"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// eigen Office's repository as the scan reads it: a top Dockerfile the
// platform builds, its Compose file in deploy/ with optional services, and
// further Compose files of other things (a website, a proxy).
func officeDeploy(kind, path string) *cellv1.Deploy {
	svc := func(file, name, image, build string, deps []string, profiles ...string) cellv1.ScanService {
		return cellv1.ScanService{File: file, Name: name, Image: image, Build: build, DependsOn: deps, Profiles: profiles}
	}
	const base, img, site = "deploy/docker-compose.yml", "deploy/docker-compose.image.yml", "deploy/docker-compose.website.yml"
	d := &cellv1.Deploy{}
	d.Status.Detected = &cellv1.DeployDetected{Kind: kind, Path: path, Scan: &cellv1.DeployScan{Services: []cellv1.ScanService{
		svc(base, "caddy", "caddy:2", "", []string{"slider"}),
		svc(base, "livekit", "livekit/livekit-server:v1.13.11", "", []string{"slider"}, "call"),
		svc(base, "postgres", "postgres:17-bookworm", "", nil),
		svc(base, "rembg", "slider-rembg:local", "deploy/rembg", nil, "rembg"),
		svc(base, "rspamd", "rspamd/rspamd:4.2.3", "", []string{"rspamd-dns", "rspamd-redis"}, "spam"),
		svc(base, "rspamd-dns", "slider-rspamd-dns:local", "deploy/rspamd/dns", nil, "spam"),
		svc(base, "rspamd-redis", "redis:8.8.4-alpine", "", nil, "spam"),
		svc(base, "slider", "${OFFICE_IMAGE:-${SLIDER_IMAGE:-slider:local}}", ".", []string{"postgres"}),
		svc(img, "postgres", "postgres:17-bookworm", "", nil),
		svc(img, "slider", "ghcr.io/eigen-hq/eigen-office:${OFFICE_VERSION:-latest}", "", []string{"postgres"}),
		svc(site, "caddy", "caddy:2", "", []string{"website"}),
		svc(site, "website", "slider-website:local", "", nil),
	}}}
	return d
}

func TestAppServices(t *testing.T) {
	built := `{"source":{"image":{"repository":"registry.cell-system/apps/office"}},"needs":{"database":{"engine":"postgres"},"turn":true,"cache":{}},"access":{"auth":{"mode":"oidc"}}}`
	cases := []struct {
		name, kind, path, manifest string
		want                       map[string]string // service: runs/by/of
		blocked                    string
	}{
		{"a build keeps out the optional services, the helpers with them", "dockerfile", "Dockerfile", built, map[string]string{
			"slider": "app", "postgres": "cell/database", "caddy": "cell/entrance",
			"livekit": "out", "rembg": "out", "rspamd": "out", "rspamd-dns": "out/rspamd", "rspamd-redis": "out/rspamd",
		}, ""},
		{"a published image matches the service of another Compose file", "compose", "deploy/docker-compose.yml",
			`{"source":{"image":{"repository":"ghcr.io/eigen-hq/eigen-office","containers":[{"name":"rspamd","repository":"rspamd/rspamd","tag":"4.2.3"},{"name":"rspamd-dns"}]}},"needs":{"database":{"engine":"postgres"}}}`,
			map[string]string{
				"slider": "app", "postgres": "cell/database", "caddy": "cell/entrance", "rspamd": "app", "rspamd-dns": "app",
				"livekit": "out", "rembg": "out", "rspamd-redis": "out",
			}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := officeDeploy(c.kind, c.path)
			got := appServices(d, json.RawMessage(c.manifest))
			if len(got) != len(c.want) {
				t.Fatalf("got %d services, want %d: %+v", len(got), len(c.want), got)
			}
			for _, s := range got {
				g := s.Runs
				if s.By != "" {
					g += "/" + s.By
				}
				if s.Of != "" {
					g += "/" + s.Of
				}
				if g != c.want[s.Name] {
					t.Errorf("%s: got %s, want %s", s.Name, g, c.want[s.Name])
				}
				if (s.Blocked != "") != (s.Name == c.blocked) {
					t.Errorf("%s: blocked %q", s.Name, s.Blocked)
				}
				if s.Runs == "out" && s.Of == "" && s.Loses == "" {
					t.Errorf("%s: left out without what people go without", s.Name)
				}
			}
		})
	}
	if appServices(officeDeploy("dockerfile", "Dockerfile"), nil) != nil {
		t.Error("services without a manifest")
	}
	// An image for the app no service names: the app's own service is not
	// known, so nothing is called left out.
	if got := appServices(officeDeploy("compose", "deploy/docker-compose.yml"), json.RawMessage(`{"source":{"image":{"repository":"ghcr.io/someone/else"}}}`)); got != nil {
		t.Errorf("services without the app's own: %+v", got)
	}
	// The console mock's eigen Office (console/mock/office.ts): a Compose
	// file whose built services also name their published images.
	m := &cellv1.Deploy{}
	svc := func(name, image, build string, deps ...string) cellv1.ScanService {
		return cellv1.ScanService{File: "compose.yaml", Name: name, Image: image, Build: build, DependsOn: deps}
	}
	m.Status.Detected = &cellv1.DeployDetected{Kind: "compose", Path: "compose.yaml", Scan: &cellv1.DeployScan{Services: []cellv1.ScanService{
		svc("web", "ghcr.io/eigen-hq/office-web:2.4.0", "apps/web", "api", "collab"),
		svc("api", "ghcr.io/eigen-hq/office-api:2.4.0", "apps/api", "postgres", "valkey", "minio", "mail", "livekit"),
		svc("collab", "ghcr.io/eigen-hq/office-collab:2.4.0", "apps/collab", "valkey"),
		svc("postgres", "postgres:17-alpine", ""), svc("valkey", "valkey/valkey:8-alpine", ""), svc("minio", "minio/minio:RELEASE.2025-09-07T16-13-09Z", ""),
		svc("mail", "stalwartlabs/stalwart:v0.13", ""), svc("livekit", "livekit/livekit-server:v1.9.1", ""),
		svc("rembg", "", "rembg"), svc("rspamd", "rspamd/rspamd:4.2.3", "", "rspamd-redis"), svc("rspamd-redis", "redis:8.8.4-alpine", ""),
		svc("caddy", "caddy:2.10-alpine", "", "web", "api"),
	}}}
	want := "web:app api:app collab:app postgres:cell/database valkey:cell/cache minio:cell/bucket mail:app livekit:cell/sfu rembg:out rspamd:out rspamd-redis:out/rspamd caddy:cell/entrance "
	got := ""
	for _, s := range appServices(m, json.RawMessage(`{"source":{"image":{"repository":"ghcr.io/eigen-hq/office-web","tag":"2.4.0","containers":[{"name":"api","repository":"ghcr.io/eigen-hq/office-api","tag":"2.4.0"},{"name":"collab","repository":"ghcr.io/eigen-hq/office-collab","tag":"2.4.0"},{"name":"mail","repository":"stalwartlabs/stalwart","tag":"v0.13"}]}},"needs":{"database":{"engine":"postgres"},"cache":{},"bucket":true,"turn":true,"sfu":{}}}`)) {
		got += s.Name + ":" + s.Runs
		if s.By+s.Of != "" {
			got += "/" + s.By + s.Of
		}
		got += " "
	}
	if got != want {
		t.Errorf("the mock's office:\n got %s\nwant %s", got, want)
	}

	// A namespace says nothing of what the cell replaces.
	d := officeDeploy("compose", "deploy/docker-compose.yml")
	d.Status.Detected.Scan.Services = append(d.Status.Detected.Scan.Services, cellv1.ScanService{File: "deploy/docker-compose.yml", Name: "insight", Image: "redis/redisinsight:2"})
	for _, s := range appServices(d, json.RawMessage(`{"source":{"image":{"repository":"ghcr.io/eigen-hq/eigen-office"}},"needs":{"cache":{}}}`)) {
		if s.Name == "insight" && s.Runs != "out" {
			t.Errorf("insight: got %s/%s, want out", s.Runs, s.By)
		}
	}
}
