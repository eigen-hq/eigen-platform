package main

import (
	"cmp"
	"context"
	"crypto/sha1" //nolint:gosec // what the tool that copies asks for
	"crypto/sha256"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"sync"

	"golang.org/x/net/webdav"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// drive is what people keep in a played app that takes files, calendars and
// address books over WebDAV, CalDAV and CardDAV, laid out as Nextcloud does
// it (its annotation cell.internal/dav). Everybody reaches only what is
// theirs.
type drive struct {
	webdav.Handler
	mu    sync.Mutex
	given map[string][]string // the folders others let a person work in
}

const (
	davRoot  = "/remote.php/dav"
	davShare = "/ocs/v2.php/apps/files_sharing/api/v1/shares"
)

// drives are the played apps' files, by the app: one that was removed and
// comes again starts empty.
type drives struct {
	mu sync.Mutex
	of map[types.UID]*drive
}

// at is what is kept in app: nil as long as nobody put anything into it,
// unless it begins now.
func (d *drives) at(app *cellv1.App, begin bool) *drive {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.of == nil {
		d.of = map[types.UID]*drive{}
	}
	if d.of[app.UID] == nil && begin {
		d.of[app.UID] = &drive{Handler: webdav.Handler{Prefix: davRoot, FileSystem: webdav.NewMemFS(), LockSystem: webdav.NewMemLS()}, given: map[string][]string{}}
	}
	return d.of[app.UID]
}

// files is how programs reach what people keep in a played app. It tells
// whether the request was for that.
func (a *apps) files(w http.ResponseWriter, r *http.Request, name string) bool {
	known := r.URL.Path == "/.well-known/caldav" || r.URL.Path == "/.well-known/carddav"
	if !known && r.URL.Path != davShare && !strings.HasPrefix(r.URL.Path, davRoot+"/") {
		return false
	}
	var app cellv1.App
	if a.kube.Get(r.Context(), client.ObjectKey{Name: name}, &app) != nil {
		return false
	}
	who, err := a.signedIn(r, &app)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return true
	}
	d := a.drives.at(&app, true)
	folders := []string{"/files/" + who, "/calendars/" + who, "/addressbooks/users/" + who}
	at := path.Clean("/" + strings.TrimPrefix(r.URL.Path, davRoot))
	switch {
	case known:
		http.Redirect(w, r, davRoot+"/", http.StatusMovedPermanently)
	case r.URL.Path == davShare:
		d.mu.Lock()
		d.given[r.FormValue("shareWith")] = append(d.given[r.FormValue("shareWith")], folders[0]+r.FormValue("path"))
		d.mu.Unlock()
	case at == "/" || at == "/principals/users/"+who:
		w.WriteHeader(http.StatusMultiStatus)
		_, _ = fmt.Fprintf(w, `<d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav" xmlns:a="urn:ietf:params:xml:ns:carddav"><d:response><d:href>%[1]s/</d:href><d:propstat><d:prop>`+
			`<d:current-user-principal><d:href>%[1]s/principals/users/%[2]s/</d:href></d:current-user-principal><c:calendar-home-set><d:href>%[1]s/calendars/%[2]s/</d:href></c:calendar-home-set>`+
			`<a:addressbook-home-set><d:href>%[1]s/addressbooks/users/%[2]s/</d:href></a:addressbook-home-set></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response></d:multistatus>`, davRoot, url.PathEscape(who))
	case !slices.ContainsFunc(folders, func(f string) bool { return at == f || strings.HasPrefix(at, f+"/") }):
		http.Error(w, "this is not "+who+"'s", http.StatusForbidden)
	default:
		for _, f := range append([]string{"/files", "/calendars", "/addressbooks", "/addressbooks/users"}, folders...) {
			_ = d.FileSystem.Mkdir(r.Context(), f, 0o700)
		}
		if strings.HasPrefix(r.Method, "MK") { // what kind of folder it is stands in where it is
			r.Method, r.Body, r.ContentLength = "MKCOL", http.NoBody, 0
		}
		switch {
		case r.Method == "REPORT":
			d.report(w, r, at)
		case r.Method == http.MethodPatch && r.Header.Get("X-Recalculate-Hash") == "sha1":
			d.sum(w, r, at)
		default:
			d.ServeHTTP(w, r)
		}
	}
	return true
}

// sum answers what Nextcloud says of a file whose checksum it is asked for.
func (d *drive) sum(w http.ResponseWriter, r *http.Request, at string) {
	f, err := d.FileSystem.OpenFile(r.Context(), at, os.O_RDONLY, 0)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer func() { _ = f.Close() }()
	h := sha1.New() //nolint:gosec // what the tool that copies asks for
	if _, err := io.Copy(h, f); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("OC-Checksum", fmt.Sprintf("SHA1:%x", h.Sum(nil)))
	w.WriteHeader(http.StatusNoContent)
}

// report answers what is in a calendar or an address book. Whoever asks for a
// part of it gets all: they look for what they know.
func (d *drive) report(w http.ResponseWriter, r *http.Request, at string) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	w.WriteHeader(http.StatusMultiStatus)
	_, _ = io.WriteString(w, `<d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav" xmlns:a="urn:ietf:params:xml:ns:carddav">`)
	d.walk(at, func(at string, data []byte) {
		what, tag := html.EscapeString(string(data)), "c:calendar-data"
		if strings.HasPrefix(at, "/addressbooks/") {
			tag = "a:address-data"
		}
		_, _ = fmt.Fprintf(w, `<d:response><d:href>%s</d:href><d:propstat><d:prop><d:getetag>"%x"</d:getetag><%[3]s>%[4]s</%[3]s></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>`,
			davRoot+(&url.URL{Path: at}).EscapedPath(), sha256.Sum256(data), tag, what)
	})
	_, _ = io.WriteString(w, `</d:multistatus>`)
}

// signedIn is the person an app's token names.
func (a *apps) signedIn(r *http.Request, app *cellv1.App) (string, error) {
	id, secret, err := a.login(r.Context(), app)
	if err != nil {
		return "", err
	}
	token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	var got struct {
		Active bool   `json:"active"`
		Name   string `json:"username"`
	}
	if err := a.introspect(r.Context(), url.Values{"token": {token}, "client_id": {id}, "client_secret": {secret}}, &got); err != nil {
		return "", err
	}
	if !got.Active || got.Name == "" {
		return "", fmt.Errorf("this token is not for %s", app.Name)
	}
	return got.Name, nil
}

// entryName is what an appointment or a contact is called.
var entryName = regexp.MustCompile(`(?m)^(?:SUMMARY|FN)[^:\r\n]*:([^\r\n]*)`)

// shows is what a person finds in the app: files by where they lie,
// appointments and contacts by what they are called.
func (d *drive) shows(who string) string {
	d.mu.Lock()
	defer d.mu.Unlock()
	var says strings.Builder
	for _, k := range []struct {
		what string
		in   []string
	}{{"Files", append([]string{"/files/" + who}, d.given[who]...)}, {"Appointments", []string{"/calendars/" + who}}, {"Contacts", []string{"/addressbooks/users/" + who}}} {
		var all []string
		for _, folder := range k.in {
			d.walk(folder, func(at string, data []byte) {
				if k.what == "Files" {
					all = append(all, strings.TrimPrefix(at, cmp.Or(strings.TrimSuffix(folder, "/"+path.Base(folder)), "/")))
				} else if m := entryName.FindSubmatch(data); m != nil {
					all = append(all, string(m[1]))
				}
			})
		}
		slices.Sort(all)
		fmt.Fprintf(&says, ". %s: %s", k.what, cmp.Or(strings.Join(slices.Compact(all), ", "), "none"))
	}
	return says.String()
}

func (d *drive) walk(at string, see func(at string, data []byte)) {
	f, err := d.FileSystem.OpenFile(context.Background(), at, os.O_RDONLY, 0)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	if s, err := f.Stat(); err != nil || !s.IsDir() {
		data, _ := io.ReadAll(f)
		see(at, data)
		return
	}
	in, _ := f.Readdir(-1)
	for _, i := range in {
		d.walk(path.Join(at, i.Name()), see)
	}
}
