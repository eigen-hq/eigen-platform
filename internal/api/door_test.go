package api

import (
	"context"
	"encoding/json"
	"html"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	discoveryv1 "k8s.io/api/discovery/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The page at the address of an app that does not answer (E-1061) says in the
// reader's language what is going on, and never more than that.
func TestDoor(t *testing.T) {
	now := time.Date(2026, 12, 25, 9, 30, 0, 0, time.UTC)
	away := &metav1.Time{Time: now.Add(-4 * time.Minute)}
	app := func(phase cellv1.Phase, change ...func(*cellv1.App)) *cellv1.App {
		a := &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes", UID: "n"},
			Spec:   cellv1.AppSpec{Title: "Notes", UsedFor: "Writing down", Source: cellv1.Source{Image: &cellv1.ImageSource{Repository: "ghcr.io/x/notes"}}, Access: cellv1.Access{Auth: cellv1.Auth{Mode: "oidc"}}},
			Status: cellv1.AppStatus{Phase: phase, URL: "https://notes.x", Away: away}}
		for _, f := range change {
			f(a)
		}
		return a
	}
	run := func(name string, phase cellv1.RunPhase, at time.Time, took time.Duration) *cellv1.ChangeRequest {
		c := &cellv1.ChangeRequest{ObjectMeta: metav1.ObjectMeta{Name: name}, Spec: cellv1.ChangeRequestSpec{App: "notes", Action: "update"},
			Status: cellv1.ChangeRequestStatus{Phase: phase, AppUID: "n"}}
		if took > 0 {
			c.Status.AppliedAt, c.Status.CheckedFrom = &metav1.Time{Time: at}, &metav1.Time{Time: at.Add(took)}
		}
		return c
	}
	updating := []client.Object{run("c1", cellv1.RunSucceeded, now.Add(-90*time.Hour), 9*time.Minute),
		run("c2", cellv1.RunSucceeded, now.Add(-50*time.Hour), 150*time.Second), run("c3", cellv1.RunRunning, now, 0)}
	words := fstest.MapFS{"notes/manifest.yaml": {Data: []byte(`{apiVersion: cell.internal/v1alpha1, kind: App, metadata: {name: notes},
		spec: {title: Notes, usedFor: Writing down, words: {de: {usedFor: Mitschreiben}}, version: "1", source: {image: {repository: ghcr.io/x/notes}}}}`)}}
	open := func(a *cellv1.App) { a.Spec.Access.Auth.Mode = "none" }
	for name, c := range map[string]struct {
		app        *cellv1.App
		has        []client.Object
		mark, lang string
		says, not  []string
	}{
		"an update":              {app: app(cellv1.PhaseUpdating), has: updating, mark: "updating", says: []string{"The app Writing down is being updated", `<p class="for">Notes</p>`, "What you saved in it stays", "Last time it took about 3 minutes", `datetime="2026-12-25T09:26:00Z"`, "https://start.x/"}},
		"in German":              {app: app(cellv1.PhaseUpdating), has: updating, mark: "updating", lang: "de-DE,de;q=0.9,en;q=0.5", says: []string{`lang="de"`, "Die App Mitschreiben wird gerade aktualisiert", `<p class="for">Notes</p>`, "Beim letzten Mal hat es etwa 3 Minuten gedauert"}},
		"in no language of ours": {app: app(cellv1.PhaseUpdating), mark: "updating", lang: "fr", says: []string{`lang="en"`}},
		"an app the company named": {app: app(cellv1.PhaseReady, func(a *cellv1.App) { a.Annotations = map[string]string{cellv1.AnnotationChosen: `["title"]`} }), mark: "restarting",
			says: []string{"<h1>Notes is starting again"}, not: []string{"Writing"}},
		"an app nobody said what it is for": {app: app(cellv1.PhaseReady, func(a *cellv1.App) { a.Spec.UsedFor = "" }), mark: "restarting", says: []string{"<h1>Notes is starting again"}, not: []string{`class="for"`}},
		"an update that hangs": {app: app(cellv1.PhaseUpdating, func(a *cellv1.App) { a.Status.Away = &metav1.Time{Time: now.Add(-11 * time.Minute)} }), has: updating, mark: "updating-slow",
			says: []string{"goes back to the one before by itself"}, not: []string{"Last time"}},
		"its first start": {app: app(cellv1.PhaseInstalling), mark: "starting", says: []string{"The app Writing down is getting ready", "as soon as it is ready"}},
		"a restore":       {app: app(cellv1.PhaseRestoring), mark: "restoring", says: []string{"coming back from a backup"}},
		"a crash":         {app: app(cellv1.PhaseReady), mark: "restarting", says: []string{"The app Writing down is starting again", "The platform noticed"}, not: []string{"Last time"}},
		"a restart somebody asked for": {app: app(cellv1.PhaseReady), has: []client.Object{run("c3", cellv1.RunRunning, now, 0)}, mark: "restarting",
			says: []string{"usually takes a minute or two"}, not: []string{"noticed"}},
		"down":   {app: app(cellv1.PhaseNeedsAttention), mark: "down", says: []string{"The app Writing down is not working right now", "knows about it", "cannot wait"}},
		"paused": {app: app(cellv1.PhasePaused, func(a *cellv1.App) { a.Status.Away = nil }), mark: "paused", says: []string{"The app Writing down is switched off", "ask them to start it again"}, not: []string{"<time"}},
		"an assistant that rests": {app: app(cellv1.PhaseReady, func(a *cellv1.App) {
			a.Spec.Title, a.Spec.UsedFor, a.Spec.Owner = "Ada's assistant", "", "ada"
			a.Status.Conditions = []metav1.Condition{{Type: "Ready", Status: metav1.ConditionTrue, Reason: cell.AssistantRests}}
		}), mark: "resting", says: []string{"assistant is resting", "answers no mail", "https://console.x/assistant"}, not: []string{"<time", "starting", "start.x"}},
		// Visitors of a page without a sign-in: nothing about the company.
		"the company's website":      {app: app(cellv1.PhaseUpdating, open), has: updating, mark: "updating", says: []string{"This page is back in a moment"}, not: []string{"Notes", "Writing", "Since", "IT", "start.x", "Last time"}},
		"the company's website down": {app: app(cellv1.PhaseNeedsAttention, open), mark: "down", says: []string{"not available right now", "come back later"}, not: []string{"Notes", "IT", "start.x"}},
		"no app at this address":     {app: app(cellv1.PhaseReady, func(a *cellv1.App) { a.Status.URL = "https://other.x" }), mark: "restarting", says: []string{"This page is back in a moment"}, not: []string{"Notes"}},
		"a second address": {app: app(cellv1.PhaseReady, func(a *cellv1.App) {
			a.Status.URL, a.Status.Hosts = "https://other.x", []cellv1.HostStatus{{Address: "notes.x"}}
		}), mark: "restarting", says: []string{"The app Writing down is starting again"}},
	} {
		// Nothing answers behind the app's address.
		silent := &networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: "notes", Namespace: "app-notes"}, Spec: networkingv1.IngressSpec{Rules: []networkingv1.IngressRule{leads("notes.x", "notes")}}}
		d := &Door{Kube: asTheAPI(t, fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(append(c.has, c.app, silent)...).Build()), Log: slog.New(slog.DiscardHandler), Start: "start.x", Console: "console.x", Catalog: words, Now: func() time.Time { return now }}
		ask := func(method, accept string, more ...string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(method, "https://notes.x/some/page?of=it", nil)
			r.Header.Set("Accept", accept)
			r.Header.Set("Accept-Language", c.lang)
			for i := 0; i < len(more); i += 2 {
				r.Header.Set(more[i], more[i+1])
			}
			w := httptest.NewRecorder()
			d.ServeHTTP(w, r)
			if w.Code != http.StatusServiceUnavailable || w.Header().Get("Cell-Door") != c.mark || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Retry-After") == "" {
				t.Errorf("%s: %d %v", name, w.Code, w.Header())
			}
			return w
		}
		page := ask("GET", "text/html,*/*;q=0.8", "Sec-Fetch-Mode", "navigate").Body.String()
		for _, s := range c.says {
			if !strings.Contains(page, s) {
				t.Errorf("%s: the page lacks %q:\n%s", name, s, page[strings.Index(page, "<h1>"):strings.Index(page, "<script")])
			}
		}
		for _, s := range c.not {
			if strings.Contains(page[strings.Index(page, "<body>"):strings.Index(page, "<script")], s) {
				t.Errorf("%s: the page says %q", name, s)
			}
		}
		if strings.Contains(page, "some/page") {
			t.Errorf("%s: the page repeats what it was asked for", name)
		}
		// A program gets words it can read, not a page: the app's own page
		// that is still open, a sync, a picture.
		for _, w := range []*httptest.ResponseRecorder{ask("GET", "application/json"), ask("GET", "text/html", "Sec-Fetch-Mode", "cors"), ask("PUT", "text/html")} {
			var said Error
			if err := json.Unmarshal(w.Body.Bytes(), &said); err != nil || !strings.Contains(html.UnescapeString(page), said.Msg+"</h1>") || len(said.Next) != 1 {
				t.Errorf("%s: a program gets %s %v", name, w.Body, err)
			}
		}
		if w := ask("HEAD", "text/html"); w.Body.Len() > 0 {
			t.Errorf("%s: an answer to HEAD has a body", name)
		}
	}
	for _, state := range []string{appStarting, appUpdating, appRestoring, appRestarting, appDown, appPaused, appResting} {
		if doorTitle[state] == "" || doorWhy[state] == "" {
			t.Errorf("no words for %s", state)
		}
	}
}

func leads(host, service string) networkingv1.IngressRule {
	return networkingv1.IngressRule{Host: host, IngressRuleValue: networkingv1.IngressRuleValue{HTTP: &networkingv1.HTTPIngressRuleValue{
		Paths: []networkingv1.HTTPIngressPath{{Backend: networkingv1.IngressBackend{Service: &networkingv1.IngressServiceBackend{Name: service}}}}}}}
}

// The page at the sign-in's address says that signing in works again soon.
// It goes, there and at an app's, once something answers behind it, also
// while the operator that put it there is away.
func TestDoorGoesWhenSomethingAnswers(t *testing.T) {
	now := time.Date(2026, 12, 25, 9, 30, 0, 0, time.UTC)
	route := func(name string) *unstructured.Unstructured {
		return &unstructured.Unstructured{Object: map[string]any{"apiVersion": "traefik.io/v1alpha1", "kind": "IngressRoute",
			"metadata": map[string]any{"name": name, "namespace": cell.SystemNamespace}}}
	}
	behind := func(ns, service string, ready bool) *discoveryv1.EndpointSlice {
		return &discoveryv1.EndpointSlice{ObjectMeta: metav1.ObjectMeta{Name: service + "-1", Namespace: ns, Labels: map[string]string{discoveryv1.LabelServiceName: service}},
			Endpoints: []discoveryv1.Endpoint{{Addresses: []string{"10.42.0.9"}, Conditions: discoveryv1.EndpointConditions{Ready: &ready}}}}
	}
	kube := fake.NewClientBuilder().WithScheme(newScheme()).WithObjects(
		&cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: "notes"}, Status: cellv1.AppStatus{Phase: cellv1.PhaseReady, URL: "https://notes.x", Hosts: []cellv1.HostStatus{{Address: "files.x"}}}},
		&networkingv1.Ingress{ObjectMeta: metav1.ObjectMeta{Name: "notes", Namespace: "app-notes"},
			Spec: networkingv1.IngressSpec{Rules: []networkingv1.IngressRule{leads("notes.x", "notes"), leads("files.x", "notes-files")}}},
		behind("app-notes", "notes", true), behind("app-notes", "notes-files", false), behind(cell.SystemNamespace, cell.SignInService, false),
		route(cell.AppDoor("notes")), route(cell.SignInDoor)).Build()
	d := &Door{Kube: asTheAPI(t, kube), Log: slog.New(slog.DiscardHandler), SignIn: "auth.x", Now: func() time.Time { return now }}
	ask := func(address string) string {
		r := httptest.NewRequest("GET", address, nil)
		r.Header.Set("Accept", "text/html")
		w := httptest.NewRecorder()
		d.ServeHTTP(w, r)
		return w.Body.String()
	}
	stands := func(name string, want bool) {
		t.Helper()
		err := kube.Get(context.Background(), client.ObjectKeyFromObject(route(name)), route(name))
		if client.IgnoreNotFound(err) != nil {
			t.Fatal(err)
		}
		if apierrors.IsNotFound(err) == want {
			t.Errorf("%s stands: %v", name, !want)
		}
	}
	if page := ask("https://auth.x/realms/cell/protocol/openid-connect/auth?client_id=notes"); !strings.Contains(page, "<h1>"+signInDoor("en").Title) || !strings.Contains(page, `fetch("/realms/cell"`) || strings.Contains(page, "client_id") {
		t.Errorf("the page of the sign-in: %s", page)
	}
	ask("https://notes.x/")
	stands(cell.SignInDoor, true)
	stands(cell.AppDoor("notes"), true) // its files are not there yet
	for _, s := range []*discoveryv1.EndpointSlice{behind("app-notes", "notes-files", false), behind(cell.SystemNamespace, cell.SignInService, false)} {
		if err := kube.Get(context.Background(), client.ObjectKeyFromObject(s), s); err != nil {
			t.Fatal(err)
		}
		*s.Endpoints[0].Conditions.Ready = true
		if err := kube.Update(context.Background(), s); err != nil {
			t.Fatal(err)
		}
	}
	ask("https://auth.x/realms/cell")
	stands(cell.SignInDoor, true) // it looked a moment ago
	now = now.Add(doorLook)
	ask("https://auth.x/realms/cell")
	ask("https://notes.x/")
	stands(cell.SignInDoor, false)
	stands(cell.AppDoor("notes"), false)
}
