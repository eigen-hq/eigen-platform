//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

const optionalApp = `apiVersion: cell.internal/v1alpha1
kind: App
metadata:
  name: t-optional
spec:
  title: Optional needs test
  version: "1.76.0"
  source:
    image:
      repository: rclone/rclone
      args: ["serve", "http", "/tmp", "--addr", ":8080"]
      env:
        - {name: SMTP_HOST, value: "{{ .mail.host }}"}
        - {name: SMTP_FROM, value: "{{ .mail.from }}"}
        - name: SMTP_PASSWORD
          valueFrom: {secretKeyRef: {name: "{{ .mail.secretName }}", key: password}}
        - {name: ICE_SERVERS, value: "{{ .turn.iceServers }}"}
        - name: TURN_KEY
          valueFrom: {secretKeyRef: {name: "{{ .turn.secretName }}", key: secret}}
  needs:
    mail: true
    turn: true
    optional: [mail, turn]
    credentials:
      - {name: PHOTO_KEY, description: "Key of a photo service", optional: true, without: No stock photos}
  access:
    subdomain: t-optional
    port: 8080
    auth: {mode: proxy}
  health:
    path: /
    timeoutSeconds: 300
`

// An app runs at once without its optional key, and without mail and TURN
// on a cell that has none (E-444): it reads empty values and its page says
// what it goes without. A key entered, replaced and taken away on its page
// restarts it with the value it has now, which the API never shows.
func TestOptionalNeeds(t *testing.T) {
	tc := newTestCell(t)
	admin := tc.adminAPI(t)
	const app, path = "t-optional", "/v0/apps/t-optional"
	admin.testApp(t, app, optionalApp, 10*time.Minute)

	has := func(o client.Object, name string) bool {
		t.Helper()
		err := tc.kube.Get(context.Background(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: name}, o)
		if client.IgnoreNotFound(err) != nil {
			t.Fatal(err)
		}
		return err == nil
	}
	mail := has(&corev1.ConfigMap{}, cell.OwnMail)
	turn := has(&corev1.Secret{}, cell.TurnSecret) && tc.cfg.PublicAddress != ""

	// expect waits until the app's page and its running pod agree on key.
	expect := func(step, key string) {
		t.Helper()
		start := time.Now()
		var want []string
		if key == "" {
			want = append(want, "PHOTO_KEY")
		}
		if !turn {
			want = append(want, "turn")
		}
		if !mail {
			want = append(want, "mail")
		}
		waitFor(t, 3*time.Minute, func() error {
			v := admin.do(t, http.MethodGet, path, nil, http.StatusOK)
			raw, _ := json.Marshal(v)
			if key != "" && strings.Contains(string(raw), key) {
				t.Fatal("the API shows the key's value")
			}
			var got []string
			list, _ := field(v, "without").([]any)
			for _, w := range list {
				if n, _ := field(w, "name").(string); n != "" {
					got = append(got, n)
				} else {
					got = append(got, fmt.Sprint(field(w, "need")))
				}
			}
			if strings.Join(got, " ") != strings.Join(want, " ") {
				return fmt.Errorf("%s: runs without %v, want %v", step, got, want)
			}
			creds, _ := field(v, "credentials").([]any)
			if len(creds) != 1 || field(creds[0], "set") != (key != "") {
				return fmt.Errorf("%s: credentials %v", step, creds)
			}
			if p := field(v, "phase"); p != "Ready" {
				return fmt.Errorf("%s: phase %v", step, p)
			}
			out, err := exec.Command(filepath.Join(repoRoot(), "bin", "kubectl"), "-n", "app-"+app, "exec", "deploy/"+app, "-c", "app", "--", "sh", "-c",
				`echo "key=$PHOTO_KEY"; echo "mail=${SMTP_HOST:+host}${SMTP_FROM:+from}${SMTP_PASSWORD:+password}"; echo "turn=${ICE_SERVERS:+ice}${TURN_KEY:+key}"`).Output()
			if err != nil {
				return fmt.Errorf("%s: the app's environment: %w", step, err)
			}
			env := map[bool][2]string{true: {"hostfrompassword", "icekey"}, false: {}}
			if w := "key=" + key + "\nmail=" + env[mail][0] + "\nturn=" + env[turn][1]; strings.TrimSpace(string(out)) != strings.TrimSpace(w) {
				return fmt.Errorf("%s: the app reads %q, want %q", step, out, w)
			}
			return nil
		})
		t.Logf("%s: right after %s, runs without %v", step, time.Since(start).Round(time.Second), want)
	}
	set := func(value string, want int) {
		t.Helper()
		admin.do(t, http.MethodPut, path+"/credentials", map[string]any{"values": map[string]string{"PHOTO_KEY": value}}, want)
	}

	expect("installed", "")
	set("e2e-photo-1", http.StatusNoContent)
	expect("key entered", "e2e-photo-1")
	set("e2e-photo-2", http.StatusNoContent)
	expect("key replaced", "e2e-photo-2")
	set("", http.StatusNoContent)
	expect("key taken away", "")
}
