package controller

import (
	"io/fs"
	"strings"
	"testing"

	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Every catalog entry's source renders with the values the operator hands
// it, leaving no placeholder behind (Helm's tpl would read one).
func TestCatalogRenders(t *testing.T) {
	files, err := fs.Glob(catalog.FS, "*/manifest.yaml")
	if err != nil || len(files) == 0 {
		t.Fatalf("manifests %v: %v", files, err)
	}
	for _, f := range files {
		raw, err := fs.ReadFile(catalog.FS, f)
		if err != nil {
			t.Fatal(err)
		}
		var app cellv1.App
		if err := yaml.UnmarshalStrict(raw, &app); err != nil {
			t.Fatal(err)
		}
		secrets := map[string]any{}
		for _, s := range app.Spec.Needs.Secrets {
			secrets[s] = "secret-" + s
		}
		data := map[string]any{
			"app":      map[string]any{"name": app.Name, "version": app.Spec.Version, "digest": "sha256:x", "namespace": Namespace(app.Name)},
			"cell":     map[string]any{"domain": "cell.test", "caConfigMap": caConfigMap, "address": "1.2.3.4", "company": "", "language": "", "timeZone": "UTC"},
			"access":   map[string]any{"host": "x.cell.test", "url": "https://x.cell.test", "hosts": map[string]any{}},
			"secrets":  secrets,
			"database": map[string]any{"host": "db", "port": "5432", "name": "d", "user": "u", "secretName": "s", "scheme": "postgresql"},
			"bucket":   map[string]any{"url": bucketURL, "host": bucketHost, "port": "3900", "name": "b", "region": "us-east-1", "secretName": bucketSecret, "publicUrl": "https://s3.cell.test"},
			"auth": map[string]any{"issuer": "i", "discoveryUrl": "d", "authorizeUrl": "a", "tokenUrl": "t", "userinfoUrl": "u", "clientId": "c", "gatewayClientId": keycloak.GatewayClient, "secretName": oidcSecret,
				"platformApi": map[string]any{"url": "https://api.cell.test", "audience": "a", "scope": "s"}, "appTools": map[string]any{"url": "", "scope": ""}},
			"cache":  map[string]any{"host": "cache", "port": "6379", "secretName": "cache"},
			"mail":   map[string]any{"host": "mail", "port": "465", "imapHost": "mail.cell.test", "imapPort": "993", "username": "x@cell.test", "from": "x@cell.test", "secretName": "mail"},
			"models": map[string]any{"names": map[string]any{"assistant": "m", "default": "m", "create": "m", "fast": "m"}, "openaiUrl": "http://models/v1", "secretName": "models"},
			"speech": map[string]any{"url": "http://models/v1", "secretName": "models", "transcriptionModel": cell.TranscriptionModel, "speechModel": cell.SpeechModel},
			"assistant": map[string]any{"name": "Ada", "client": "c", "mcpUrl": "https://mcp.cell.test/mcp", "person": "p@cell.test", "allowed": "p@cell.test", "personName": "P", "language": "de",
				"quietFrom": "20:00", "quietTo": "07:00", "briefCron": "0 7 * * 1-5", "dayCron": "0 11,14 * * 1-5", "timeZone": "UTC"},
			"malwareScan": map[string]any{"host": "scan", "icapPort": "1344"},
			"context":     map[string]any{"url": "http://context", "secretName": "context"},
			"mailboxes":   map[string]any{"imapHost": "mail.cell.test", "imapPort": "993", "smtpHost": "mail.cell.test", "smtpPort": "465", "domain": "cell.test", "scope": "mail"},
			"turn":        map[string]any{"host": "turn", "port": "3478", "tlsHost": "turn.cell.test", "iceServers": "[]", "secretName": "turn"},
			"firstSignIn": signInData(&app, "cell.test"),
			"adminKey":    map[string]any{"secretName": cell.AppAdminKeySecret},
			"computer":    map[string]any{"host": "computer", "port": "2222", "user": "10000", "home": "/opt/data", "secretName": "computer"},
			"traces":      map[string]any{"secretName": cell.AppTracesSecret},
		}
		out, err := cell.Render(app.Spec.Source, data)
		if err != nil {
			t.Errorf("%s: %v", f, err)
			continue
		}
		rendered, _ := yaml.Marshal(out)
		if strings.Contains(string(rendered), "{{") {
			t.Errorf("%s: a placeholder is left", f)
		}
	}
}
