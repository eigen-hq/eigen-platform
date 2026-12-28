package api

import (
	"cmp"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"html"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// getUpdateSettings answers the cell's update window (E-380) and its time
// zone (E-416).
func (s *Server) getUpdateSettings(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	win, err := cell.ReadUpdateWindow(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, win)
	return nil
}

// setUpdateSettings moves the window, sets the cell's time zone (E-416) and
// says whether updates from a followed source apply themselves (E-385); the
// next pass of the operator, within 5 minutes, goes by it.
func (s *Server) setUpdateSettings(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	// What the call leaves out stays as it is.
	win, err := cell.ReadUpdateWindow(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	if err := readJSON(r, &win); err != nil {
		return err
	}
	if why := win.Valid(); why != "" {
		return unfit(errors.New(why))
	}
	if err := s.patchConfig(r.Context(), cell.Updates, map[string]string{"start": strconv.Itoa(win.Start), "hours": strconv.Itoa(win.Hours), "timeZone": win.TimeZone, "sourceUpdates": win.SourceUpdates}); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, win)
	return nil
}

// pendingUpdate is the catalog's newer version of an app's image and when
// it comes (E-562).
type pendingUpdate struct {
	App   string `json:"app"`
	Title string `json:"title"`
	From  string `json:"from"`
	To    string `json:"to"`
	// State: window (it takes it by itself in the update window), postponed
	// (an admin moved it), holds (the app holds its version), wentBack (this
	// version rolled back or a person undid it, so it waits for one) or noBackup (it
	// comes by itself once the cell has a place for backups, E-910).
	State string `json:"state"`
	// RunsAt is when the operator may start it, for window and postponed:
	// now while the window is open.
	RunsAt    *time.Time         `json:"runsAt,omitempty"`
	Postponed *cell.Postponement `json:"postponed,omitempty"`
}

// pendingUpdates lists the apps the catalog has a newer version for, as the
// operator's Updater sees them (E-380), also the ones that hold theirs.
func (s *Server) pendingUpdates(ctx context.Context, now time.Time, only string) ([]pendingUpdate, error) {
	var (
		apps      cellv1.AppList
		changes   cellv1.ChangeRequestList
		deploys   cellv1.DeployList
		entries   []cellv1.App
		win       cell.UpdateWindow
		postponed map[string]cell.Postponement
		backups   cell.BackupTarget
	)
	if err := sideBySide(ctx,
		func(ctx context.Context) error { return s.Kube.List(ctx, &apps) },
		func(ctx context.Context) error { return s.Kube.List(ctx, &deploys) },
		func(ctx context.Context) error { return s.Kube.List(ctx, &changes) },
		func(ctx context.Context) (err error) { entries, _, err = s.updatesFrom(ctx, now); return },
		func(ctx context.Context) (err error) { win, err = cell.ReadUpdateWindow(ctx, s.Kube); return },
		func(ctx context.Context) (err error) { postponed, err = cell.ReadPostponed(ctx, s.Kube); return },
		func(ctx context.Context) (err error) { backups, err = s.backupTarget(ctx); return },
	); err != nil {
		return nil, err
	}
	out := []pendingUpdate{}
	for i := range apps.Items {
		if !listed(&apps.Items[i], only) {
			continue
		}
		a := apps.Items[i].DeepCopy()
		held := !a.Spec.AutoUpdate
		// The entry it would take if it asked for it and were healthy.
		a.Spec.AutoUpdate, a.Status.Phase = true, cellv1.PhaseReady
		e := cell.CatalogUpdate(a, deploys.Items, entries)
		if e == nil {
			continue
		}
		u := pendingUpdate{App: a.Name, Title: cmp.Or(a.Spec.Title, a.Name), From: cmp.Or(apps.Items[i].Status.Version, a.Spec.Version), To: e.Spec.Version}
		switch p, moved := postponed[a.Name]; {
		case held:
			u.State = "holds"
		case !cell.UpdateDue(a, e.Spec.Version, changes.Items):
			if !cell.WentBack(a, e.Spec.Version, changes.Items) {
				continue // another change is under way; the changes show it
			}
			u.State = "wentBack"
		case !backups.Configured && a.Backed():
			u.State = "noBackup"
		case moved && now.Before(p.Until):
			u.State, u.Postponed = "postponed", &p
			t := win.NextOpen(p.Until)
			u.RunsAt = &t
		default:
			u.State = "window"
			t := win.NextOpen(now)
			u.RunsAt = &t
		}
		out = append(out, u)
	}
	slices.SortFunc(out, func(a, b pendingUpdate) int { return strings.Compare(a.App, b.App) })
	return out, nil
}

// listUpdates answers which updates wait and when each runs (E-562).
func (s *Server) listUpdates(w http.ResponseWriter, r *http.Request, c *Caller) error {
	only := ""
	if err := agentApp(r.Context(), &only); err != nil {
		return err
	}
	list, err := s.pendingUpdates(r.Context(), time.Now(), only)
	if err != nil {
		return err
	}
	for i := range list {
		// Who moved it and why is the admins' business (E-63).
		if p := list[i].Postponed; p != nil && (forViewer(c) || c.Role == RoleAgent) {
			list[i].Postponed = &cell.Postponement{Until: p.Until}
		}
	}
	writeJSON(w, http.StatusOK, list)
	return nil
}

type postponeRequest struct {
	Windows int    `json:"windows"`
	Reason  string `json:"reason"`
}

// postponeUpdate moves the app's update past the next windows (E-562).
func (s *Server) postponeUpdate(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var in postponeRequest
	if err := readJSON(r, &in); err != nil {
		return err
	}
	in.Reason = strings.TrimSpace(in.Reason)
	if in.Windows < 1 || in.Windows > 30 || len([]rune(in.Reason)) > 200 {
		return errorf(http.StatusBadRequest, "The update cannot wait like this | It waits for 30 nights at most, and the reason has at most 200 characters. | Choose fewer nights, or shorten the reason.")
	}
	now := time.Now()
	name := r.PathValue("name")
	list, err := s.pendingUpdates(r.Context(), now, "")
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(u pendingUpdate) bool { return u.App == name })
	if i < 0 || list[i].RunsAt == nil {
		return errorf(http.StatusConflict, "No update waits here | %q is up to date, or its update runs already. | Nothing to do here (listUpdates)", name)
	}
	win, err := cell.ReadUpdateWindow(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	// From where it would run: a postponed one moves further on.
	until := win.SkipWindows(*list[i].RunsAt, in.Windows)
	if err := s.setPostponed(r.Context(), name, &cell.Postponement{Until: until, By: c.Username, Reason: in.Reason}, now); err != nil {
		return err
	}
	list, err = s.pendingUpdates(r.Context(), now, "")
	if err != nil {
		return err
	}
	if i = slices.IndexFunc(list, func(u pendingUpdate) bool { return u.App == name }); i < 0 {
		return errorf(http.StatusConflict, "This update is not there any more | %q got it already, or a newer one took its place. | See what waits now (listUpdates)", name)
	}
	writeJSON(w, http.StatusOK, list[i])
	return nil
}

// resumeUpdate takes a postponement back: the next window takes the update.
func (s *Server) resumeUpdate(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if err := s.setPostponed(r.Context(), r.PathValue("name"), nil, time.Now()); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// setPostponed writes p for app, or removes it for nil, and drops the
// postponements that ended.
func (s *Server) setPostponed(ctx context.Context, app string, p *cell.Postponement, now time.Time) error {
	all, err := cell.ReadPostponed(ctx, s.Kube)
	if err != nil {
		return err
	}
	for k, v := range all {
		if !now.Before(v.Until) {
			delete(all, k)
		}
	}
	if p == nil {
		delete(all, app)
	} else {
		all[app] = *p
	}
	raw, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return s.patchConfig(ctx, cell.Updates, map[string]string{"postponed": string(raw)})
}

// updateNotes are what the project says its new version brings (E-562):
// its release notes from the project's own releases feed (Atom, which
// GitHub, Forgejo and Gitea serve at <source>/releases.atom), never a
// summary of ours. Available false says why there are none.
type updateNotes struct {
	App       string   `json:"app,omitempty"` // empty for the platform itself
	Version   string   `json:"version"`
	Available bool     `json:"available"`
	Why       string   `json:"why,omitempty" said:"platform"`
	Title     string   `json:"title,omitempty"`
	URL       string   `json:"url,omitempty"`
	Lines     []string `json:"lines"`
}

type atomFeed struct {
	Entries []struct {
		Title string `xml:"title"`
		Link  struct {
			Href string `xml:"href,attr"`
		} `xml:"link"`
		Content string `xml:"content"`
	} `xml:"entry"`
}

// getUpdateNotes answers the release notes of the version that waits for
// the app. The cell asks the project's host only when someone opens them.
func (s *Server) getUpdateNotes(w http.ResponseWriter, r *http.Request, c *Caller) error {
	name, version := r.PathValue("name"), r.URL.Query().Get("version")
	if err := agentApp(r.Context(), &name); err != nil {
		return err
	}
	if version == "" {
		list, err := s.pendingUpdates(r.Context(), time.Now(), name)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(list, func(u pendingUpdate) bool { return u.App == name })
		if i < 0 {
			return errorf(http.StatusNotFound, "No update of this app waits | It was installed meanwhile. | Load the page again. | raw: %q; name the version to read its notes", name)
		}
		version = list[i].To
	}
	if len(version) > 40 {
		return errorf(http.StatusBadRequest, "This is no version | It has 40 characters at most, like 1.4.0. | Check it for a typo.")
	}
	n := updateNotes{App: name, Version: version, Lines: []string{}}
	entry, err := s.notesEntry(r.Context(), name)
	if err != nil {
		return err
	}
	if entry == nil {
		n.Why = "This app does not come from the catalog, so I do not know where its project publishes its releases."
		writeJSON(w, http.StatusOK, n)
		return nil
	}
	src := strings.TrimSuffix(entry.Annotations[cellv1.AnnotationSource], "/")
	if !strings.HasPrefix(src, "https://") {
		n.Why = "The catalog does not say where this project publishes its releases."
		writeJSON(w, http.StatusOK, n)
		return nil
	}
	if err := readNotes(r.Context(), &n, src+"/releases"); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, n)
	return nil
}

// notesEntry is the catalog entry whose project makes app name: the one the
// app takes its versions from, whatever it is called here (E-636), nil when
// it takes them from elsewhere, and for a name no app has the entry of it.
func (s *Server) notesEntry(ctx context.Context, name string) (*cellv1.App, error) {
	var app cellv1.App
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &app); apierrors.IsNotFound(err) {
		return s.catalogEntry(name)
	} else if err != nil {
		return nil, err
	}
	var deploys cellv1.DeployList
	if err := s.Kube.List(ctx, &deploys); err != nil {
		return nil, err
	}
	entries, err := s.catalog()
	if err != nil {
		return nil, err
	}
	return cell.CatalogOf(&app, deploys.Items, entries), nil
}

// readNotes fills n with the notes of its version from the feed of the
// releases page (without .atom), or says why there are none.
func readNotes(ctx context.Context, n *updateNotes, releases string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releases+".atom", nil)
	if err != nil {
		return err
	}
	res, err := oci.SafeClient().Do(req)
	if err != nil {
		return upstream(http.StatusBadGateway, err, "I could not reach the project's release page")
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		n.Why = "The project publishes no release feed I can read."
		return nil
	}
	var feed atomFeed
	if err := xml.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&feed); err != nil {
		n.Why = "The project's release feed is not readable."
		return nil
	}
	for _, e := range feed.Entries {
		if !hasVersion(e.Title, n.Version) && !hasVersion(e.Link.Href, n.Version) {
			continue
		}
		n.Available, n.Title, n.URL, n.Lines = true, strings.TrimSpace(e.Title), e.Link.Href, plainLines(e.Content)
		if !strings.HasPrefix(n.URL, "https://") {
			n.URL = ""
		}
		break
	}
	if !n.Available {
		n.Why = "The project has no release notes for version " + n.Version + "."
	}
	return nil
}

// hasVersion says whether s names version v as a whole number: 34.0.6 is in
// "v34.0.6" and not in "34.0.60" or "134.0.6".
func hasVersion(s, v string) bool {
	for from := 0; ; {
		i := strings.Index(s[from:], v)
		if i < 0 {
			return false
		}
		i += from
		end := i + len(v)
		before := i == 0 || !unicode.IsDigit(rune(s[i-1])) && s[i-1] != '.'
		after := end == len(s) || !unicode.IsDigit(rune(s[end])) && (s[end] != '.' || end+1 == len(s) || !unicode.IsDigit(rune(s[end+1])))
		if before && after {
			return true
		}
		from = i + 1
	}
}

var (
	breaks = regexp.MustCompile(`(?i)</?(p|div|br|h[1-6]|ul|ol|tr)\b[^>]*>|</li>`)
	items  = regexp.MustCompile(`(?i)<li\b[^>]*>`)
	tags   = regexp.MustCompile(`<[^>]*>`)
)

// plainLines turns a feed entry's HTML into at most 40 short lines of text.
func plainLines(h string) []string {
	h = items.ReplaceAllString(breaks.ReplaceAllString(h, "\n"), "\n- ")
	h = html.UnescapeString(tags.ReplaceAllString(h, ""))
	out := []string{}
	for _, l := range strings.Split(h, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" && len(out) < 40 {
			if r := []rune(l); len(r) > 300 {
				l = string(r[:300]) + "..."
			}
			out = append(out, l)
		}
	}
	return out
}
