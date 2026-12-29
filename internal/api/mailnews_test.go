package api

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A mail that reached somebody's mailbox nudges their assistant and nobody
// else's; what the assistant wrote them itself does not (E-1654). The words
// are those of the real mail server.
func TestMailNews(t *testing.T) {
	h := newHarness(t, cellConfigured())
	heard := make(chan string, 10)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		heard <- r.Header.Get("Authorization") + " " + r.Method + " " + r.URL.Path
		w.WriteHeader(http.StatusAccepted)
	}))
	defer srv.Close()
	for _, who := range []string{"jane", "bob", "paul"} {
		app := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "assistant-" + who, UID: types.UID("u-" + who)}, Spec: cellv1.AppSpec{Owner: who, Assistant: &cellv1.AssistantSettings{Paused: who == "paul"}}}
		app.Status.Phase = cellv1.PhaseReady
		if err := h.kube.Create(context.Background(), app); err != nil {
			t.Fatal(err)
		}
		if err := h.kube.Create(context.Background(), &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: "app-" + app.Name, Name: cell.AssistantKeySecret}, Data: map[string][]byte{cell.AssistantKey: []byte("key-" + who)}}); err != nil {
			t.Fatal(err)
		}
	}
	s := &Server{Kube: h.kube, Log: slog.Default(), Apps: srv.URL}
	comes := func(from, to string) int {
		rec := httptest.NewRecorder()
		s.takeMailNews(rec, httptest.NewRequest(http.MethodPost, cell.MailNewsPath, strings.NewReader(`{"events":[{"id":"17985475851267","createdAt":"2026-12-29T12:33:05Z","type":"message-ingest.ham","data":{"spanId":348688400238247936,"accountId":2,"documentId":1,"id":"eaaaaab","mailboxId":[0],"changeId":1,"size":607,"elapsed":17,"queueName":"local","from":"`+from+`","to":["`+to+`"],"total":1}}]}`)))
		return rec.Code
	}
	for _, m := range [][2]string{{"assistant-bob@cell.test", "bob@cell.test"}, {"weber@outside.test", "paul@cell.test"}, {"weber@outside.test", "Bob@cell.test"}} {
		if code := comes(m[0], m[1]); code != http.StatusAccepted {
			t.Errorf("%v: %d", m, code)
		}
	}
	select {
	case got := <-heard:
		if got != "Bearer key-bob POST "+deskAt+"/news" {
			t.Errorf("heard: %s", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("nobody heard of the mail")
	}
	select {
	case got := <-heard:
		t.Errorf("and too much: %s", got)
	case <-time.After(300 * time.Millisecond):
	}
}
