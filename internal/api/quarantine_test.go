package api

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// found reports a find as the scanner does.
func (h *harness) found(key string, f cell.ScanFind, content string) (int, map[string]any) {
	h.t.Helper()
	f.Size = int64(len(content))
	meta, _ := json.Marshal(f)
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	_ = mw.WriteField("find", string(meta))
	if content != "" {
		w, _ := mw.CreateFormFile("file", "content")
		_, _ = io.WriteString(w, content)
	}
	_ = mw.Close()
	body := b.Bytes()
	req, _ := http.NewRequest("POST", h.srv.URL+"/v0/quarantine", bytes.NewReader(body))
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+key)
	resp, err := h.srv.Client().Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	h.validate(req, body, resp, raw)
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp.StatusCode, out
}

// mailSink is a mail server that keeps what it is sent.
func mailSink(t *testing.T) (string, func() string) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	said := make(chan string, 1)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			var all strings.Builder
			_, _ = io.WriteString(c, "220 mail\r\n")
			data := false
			for sc := bufio.NewScanner(c); sc.Scan(); {
				line := sc.Text()
				all.WriteString(line + "\n")
				switch {
				case data && line == ".":
					data = false
					_, _ = io.WriteString(c, "250 taken\r\n")
				case data:
				case line == "DATA":
					data = true
					_, _ = io.WriteString(c, "354 go\r\n")
				case line == "QUIT":
					_, _ = io.WriteString(c, "221 bye\r\n")
				default:
					_, _ = io.WriteString(c, "250 ok\r\n")
				}
			}
			_ = c.Close()
			said <- all.String()
		}
	}()
	return ln.Addr().String(), func() string {
		select {
		case s := <-said:
			return s
		case <-time.After(5 * time.Second):
			return ""
		}
	}
}

func TestQuarantine(t *testing.T) {
	state, _ := json.Marshal(cell.ScanState{Phase: cell.ScanPhaseOn, Armed: true, Mail: true, Apps: []string{"notes", "cloud"},
		ScanStatus: cell.ScanStatus{Engine: "ClamAV 1.5.5", Signatures: "28208", SignaturesAt: time.Date(2026, 11, 19, 6, 0, 0, 0, time.UTC)}})
	app := func(name, title string) *cellv1.App {
		return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.AppSpec{Title: title, Needs: cellv1.Needs{MalwareScan: true}}}
	}
	h := newHarness(t, app("notes", "Notes"), app("cloud", "Nextcloud"),
		&corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-cloud", Name: "cloud-1"}, Status: corev1.PodStatus{PodIP: "10.42.0.9", PodIPs: []corev1.PodIP{{IP: "10.42.0.9"}, {IP: "fd42::9"}}}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.ScanStateMap}, Data: map[string]string{cell.ScanStateKey: string(state)}},
		&corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Scan}},
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Scan}, Data: map[string][]byte{"key": []byte("scanner-key")}})
	h.server.Finds = &store.Memory{}
	h.server.Identity.(*fakeIdentity).users["anna"] = keycloak.User{Username: "anna", Active: true}
	var sent func() string
	h.server.MailAddress, sent = mailSink(t)

	file := cell.ScanFind{Kind: cell.ScanFile, Source: "fd42::9", Path: "anna/Offers/offer.pdf", Files: []cell.ScannedFile{{SHA256: "h1", Threat: "Test.Bad"}}}
	if code, _ := h.found("wrong", file, "bad"); code != http.StatusUnauthorized {
		t.Fatalf("with another key: %d", code)
	}
	if code, out := h.found("scanner-key", file, "bad"); code != http.StatusOK || out["released"] != false || out["kept"] != true {
		t.Fatalf("a file: %d %v", code, out)
	}
	post := "Subject: Hello\r\n\r\n.bad\r\n"
	if code, out := h.found("scanner-key", cell.ScanFind{Kind: cell.ScanMail, Source: "10.42.0.3", From: "eve@out.test", To: []string{"anna@corp.test", "ben@corp.test"}, Subject: "Hello",
		Files: []cell.ScannedFile{{Name: "x.zip", SHA256: "h2", Threat: "Test.Bad"}}}, post); code != http.StatusOK || out["kept"] != true {
		t.Fatalf("a mail: %d %v", code, out)
	}
	list := func(token string) []any {
		t.Helper()
		code, out := h.do("GET", "/v0/quarantine", token, nil)
		if code != http.StatusOK {
			t.Fatalf("%s: %d %v", token, code, out)
		}
		return out.(map[string]any)["finds"].([]any)
	}
	finds := list("admin")
	m, f := finds[0].(map[string]any), finds[1].(map[string]any)
	if f["app"] != "cloud" || f["title"] != "Nextcloud" || f["user"] != "anna" || f["path"] != "Offers/offer.pdf" || m["from"] != "eve@out.test" || m["subject"] != "Hello" {
		t.Errorf("the finds: %v %v", f, m)
	}
	if name := f["files"].([]any)[0].(map[string]any)["name"]; name != "offer.pdf" {
		t.Errorf("the file's name: %v", name)
	}
	// An assistant reads no people, an agent only what its task is about.
	for _, x := range list("assistant") {
		if raw := fmt.Sprint(x); strings.Contains(raw, "anna") || strings.Contains(raw, "Hello") {
			t.Errorf("for an assistant: %s", raw)
		}
	}
	if got := list("agent"); len(got) != 0 {
		t.Errorf("for the agent of another app's task: %v", got)
	}
	if got := list("auditor"); len(got) != 2 {
		t.Errorf("for an auditor: %v", got)
	}
	if code, _ := h.do("GET", "/v0/quarantine", "viewer", nil); code != http.StatusForbidden {
		t.Errorf("for a viewer: %d", code)
	}

	fileAt, mailAt := "/v0/quarantine/"+f["id"].(string), "/v0/quarantine/"+m["id"].(string)
	for _, token := range []string{"agent", "assistant", "auditor", "app:cloud"} {
		if code, _ := h.do("POST", fileAt+"/release", token, nil); code != http.StatusForbidden {
			t.Errorf("%s releases: %d", token, code)
		}
		if code, _ := h.do("DELETE", mailAt, token, nil); code != http.StatusForbidden {
			t.Errorf("%s deletes: %d", token, code)
		}
	}
	// Nobody downloads what is not released.
	if code, _ := h.do("GET", fileAt+"/content", "admin", nil); code != http.StatusConflict {
		t.Errorf("content of a held file: %d", code)
	}
	if code, out := h.do("POST", fileAt+"/release", "admin", nil); code != http.StatusOK || field(out, "delivered") != false || field(out, "find", "by") != "admin-user" {
		t.Errorf("release: %d %v", code, out)
	}
	if code, out := h.do("GET", fileAt+"/content", "admin", nil); code != http.StatusOK || out != "bad" {
		t.Errorf("content: %d %v", code, out)
	}
	if _, out := h.found("scanner-key", file, "bad"); out["released"] != true {
		t.Errorf("the released file again: %v", out)
	}
	// A released mail goes on as it came.
	if code, out := h.do("POST", mailAt+"/release", "admin", nil); code != http.StatusOK || field(out, "delivered") != true || field(out, "find", "kept") != false {
		t.Errorf("release of a mail: %d %v", code, out)
	}
	if got := sent(); !strings.Contains(got, "MAIL FROM:<eve@out.test>") || !strings.Contains(got, "RCPT TO:<anna@corp.test>\nRCPT TO:<ben@corp.test>\n") || !strings.Contains(got, "Subject: Hello\n\n..bad\n.\n") {
		t.Errorf("the mail server got %q", got)
	}
	if code, out := h.do("DELETE", fileAt, "admin", nil); code != http.StatusOK || field(out, "find", "state") != "deleted" {
		t.Errorf("delete: %d %v", code, out)
	}
	if _, out := h.found("scanner-key", file, "bad"); out["released"] != false {
		t.Errorf("the deleted file again: %v", out)
	}
	if code, _ := h.do("DELETE", "/v0/quarantine/nope", "admin", nil); code != http.StatusNotFound {
		t.Errorf("unknown: %d", code)
	}

	if code, _ := h.do("PUT", "/v0/malware/scanner", "assistant", map[string]any{"mode": "off"}); code != http.StatusForbidden {
		t.Errorf("an assistant switches it off: %d", code)
	}
	if code, out := h.do("PUT", "/v0/malware/scanner", "admin", map[string]any{"mode": "off"}); code != http.StatusOK || field(out, "scanner", "mode") != "off" {
		t.Errorf("off: %d %v", code, out)
	}
	var cm corev1.ConfigMap
	if err := h.kube.Get(t.Context(), client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Scan}, &cm); err != nil || cm.Data[cell.ScanKey] != cell.ScanOff {
		t.Errorf("the setting: %v %v", cm.Data, err)
	}
}
