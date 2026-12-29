package cell

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Updates is the ConfigMap in SystemNamespace with the cell's update window
// (E-380): keys "start", the hour it opens (0 to 23), and "hours", how long
// it stays open (1 to 24), both in the cell's time zone; "timeZone", where
// the company is (an IANA name, E-416; empty until an admin's console sets
// it, and UTC until then); "sourceUpdates", whether a company app's update
// from the commits or releases it follows applies itself (apply, the default;
// E-690) or waits for an admin (wait); "restarts", whether a machine whose
// system waits for a restart after an update gets it in the window (apply, the
// default; E-1674) or by hand (wait). It ships without data, so an
// update keeps what an admin set; the API writes it, the operator reads it.
const Updates = "cell-updates"

// UpdateWindow is when the operator updates apps from the catalog.
type UpdateWindow struct {
	Start         int    `json:"start"`
	Hours         int    `json:"hours"`
	TimeZone      string `json:"timeZone"`
	SourceUpdates string `json:"sourceUpdates"`
	Restarts      string `json:"restarts"`
}

// Whether updates from a followed source apply themselves (E-385), and the
// restarts of machines (E-1674).
const (
	SourceApply = "apply"
	SourceWait  = "wait"
)

// DefaultUpdateWindow is 01:00 to 05:00 in the cell's time zone; new
// builds of the company's own apps apply themselves at any time (E-690).
var DefaultUpdateWindow = UpdateWindow{Start: 1, Hours: 4, SourceUpdates: SourceApply, Restarts: SourceApply}

// Valid says what is wrong with w, "" for nothing.
func (w UpdateWindow) Valid() string {
	if w.Start < 0 || w.Start > 23 || w.Hours < 1 || w.Hours > 24 {
		return "This update window does not work | It starts at a full hour and is 1 to 24 hours long. | Choose it again."
	}
	if _, err := time.LoadLocation(w.TimeZone); err != nil || w.TimeZone == "Local" {
		return fmt.Sprintf("This time zone is not known | %q is none. | Choose one like Europe/Berlin or America/New_York.", w.TimeZone)
	}
	if w.SourceUpdates != SourceApply && w.SourceUpdates != SourceWait {
		return "How new versions come in is not chosen | They come in by themselves or wait for approval. | Choose one. | raw: sourceUpdates is apply or wait"
	}
	if w.Restarts != SourceApply && w.Restarts != SourceWait {
		return "How machines restart after an update is not chosen | They restart by themselves in the update window, or somebody does it by hand. | Choose one. | raw: restarts is apply or wait"
	}
	return ""
}

// Location is the cell's time zone, UTC while nobody set it.
func (w UpdateWindow) Location() *time.Location {
	l, err := time.LoadLocation(w.TimeZone)
	if err != nil {
		return time.UTC // ReadUpdateWindow refuses a name it does not know
	}
	return l
}

// Open says whether the window is open at t.
func (w UpdateWindow) Open(t time.Time) bool {
	return (t.In(w.Location()).Hour()-w.Start+24)%24 < w.Hours
}

// Data is w as the ConfigMap Updates keeps it.
func (w UpdateWindow) Data() map[string]string {
	return map[string]string{"start": strconv.Itoa(w.Start), "hours": strconv.Itoa(w.Hours), "timeZone": w.TimeZone, "sourceUpdates": w.SourceUpdates, "restarts": w.Restarts}
}

// Night is the day the window open at t opened on, in the cell's time zone
// (20061231): one try a night for the same update, also when the window spans midnight.
func (w UpdateWindow) Night(t time.Time) string {
	l := t.In(w.Location())
	if l.Hour() < w.Start {
		l = l.AddDate(0, 0, -1)
	}
	return l.Format("20060102")
}

// ReadUpdateWindow is the cell's update window, the default for what is not
// set.
func ReadUpdateWindow(ctx context.Context, c client.Reader) (UpdateWindow, error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: Updates}, &cm); err != nil && !apierrors.IsNotFound(err) {
		return UpdateWindow{}, err
	}
	d := cm.Data
	w := DefaultUpdateWindow
	w.TimeZone, w.SourceUpdates, w.Restarts = d["timeZone"], cmp.Or(d["sourceUpdates"], w.SourceUpdates), cmp.Or(d["restarts"], w.Restarts)
	var err error
	if d["start"] != "" {
		w.Start, err = strconv.Atoi(d["start"])
		if err == nil {
			w.Hours, err = strconv.Atoi(d["hours"])
		}
	}
	if err != nil || w.Valid() != "" {
		return UpdateWindow{}, fmt.Errorf("ConfigMap %s: start %q, hours %q, timeZone %q, sourceUpdates %q, restarts %q: %s", Updates, d["start"], d["hours"], d["timeZone"], d["sourceUpdates"], d["restarts"], w.Valid())
	}
	return w, nil
}

// NewerVersion says whether version a is newer than b, comparing their
// numbers in order ("15.0.12" > "15.0.9", "v2.10" > "v2.9"); versions whose
// letters differ ("1.2-rc1", "latest") are not compared: false.
func NewerVersion(a, b string) bool {
	na, la := versionParts(a)
	nb, lb := versionParts(b)
	if la != lb || len(na) == 0 || len(nb) == 0 {
		return false
	}
	for i := range max(len(na), len(nb)) {
		x, y := at(na, i), at(nb, i)
		if x != y {
			return x > y
		}
	}
	return false
}

func versionParts(v string) (nums []int, letters string) {
	isDigit := func(r rune) bool { return unicode.IsDigit(r) }
	for _, f := range strings.FieldsFunc(v, func(r rune) bool { return !isDigit(r) }) {
		n, err := strconv.Atoi(f)
		if err != nil {
			return nil, ""
		}
		nums = append(nums, n)
	}
	return nums, strings.Map(func(r rune) rune {
		if isDigit(r) || r == '.' {
			return -1
		}
		return r
	}, v)
}

func at(s []int, i int) int {
	if i < len(s) {
		return s[i]
	}
	return 0
}

// LabelUpdateTo names the version an update of the operator brings (E-380).
const LabelUpdateTo = "cell.internal/update-to"

// LabelUndone names the version a person went back from (E-1341): the
// operator does not bring it again, only a newer one.
const LabelUndone = "cell.internal/undone"

// LabelUpdateForm names what an update brings of the way the catalog's entry
// runs the app, beside its version (E-944, E-1170).
const LabelUpdateForm = "cell.internal/update-form"

// LabelNewRights marks the operator's question whether an app may do what its
// new version could do more (E-1170). It waits for an admin and holds up no
// update meanwhile.
const LabelNewRights = "cell.internal/new-rights"

// LastDeploy is the newest deploy of app that none ran again.
func LastDeploy(app *cellv1.App, deploys []cellv1.Deploy) *cellv1.Deploy {
	followed := map[string]bool{}
	for i := range deploys {
		if st := deploys[i].Spec.Start; st != nil && st.Follows != "" {
			followed[st.Follows] = true
		}
	}
	var last *cellv1.Deploy
	for i := range deploys {
		d := &deploys[i]
		if st := d.Spec.Start; st == nil || st.Name != app.Name || followed[d.Name] || cmp.Or(st.AppUID, d.Status.AppUID) != string(app.UID) {
			continue
		}
		if last == nil || last.CreationTimestamp.Before(&d.CreationTimestamp) {
			last = d
		}
	}
	return last
}

// fromCatalog says whether app has its versions from the catalog: it was
// installed from it, not from a repository, an image, a file or a manifest
// of its own, whose deploy decides its versions (E-636). A run that did not
// end well moved the app nowhere: the one before it counts.
func fromCatalog(app *cellv1.App, deploys []cellv1.Deploy) bool {
	d := LastDeploy(app, deploys)
	for range deploys {
		if d == nil || d.Status.Stage == cellv1.DeployReady || d.Spec.Start.Follows == "" {
			break
		}
		i := slices.IndexFunc(deploys, func(o cellv1.Deploy) bool { return o.Name == d.Spec.Start.Follows && o.Spec.Start != nil })
		if i < 0 {
			break
		}
		d = &deploys[i]
	}
	switch {
	case d == nil:
		return true
	case d.Spec.Start.Switch == cellv1.SwitchNow && d.Status.Stage != cellv1.DeployReady && d.Spec.Start.Follows == "":
		return true // its first run is a switch that has not gone through (E-641)
	case d.Spec.Adapts != nil:
		// Back on the published original (E-498).
		return d.Spec.Adapts.Off && (app.Spec.Source.Image == nil || !strings.HasPrefix(app.Spec.Source.Image.Repository, AppRegistry+"/"))
	}
	return d.Spec.Input.Kind == "catalog" || d.Spec.Input.Kind == "app"
}

// CatalogOf is the catalog entry app has its versions from, nil for an app
// from anywhere else (E-636): the same image tagged the same way, or the
// same chart, whatever the app is called; its own name first. An assistant is
// always from the catalog and takes its tag from there too (AssistantForm), so
// its image alone says which one it is.
func CatalogOf(app *cellv1.App, deploys []cellv1.Deploy, entries []cellv1.App) *cellv1.App {
	var found *cellv1.App
	for i := range entries {
		// The version picks the tag, so the tag's pattern must be the same,
		// except where the update brings the pattern along.
		s, e := app.Spec.Source, entries[i].Spec.Source
		same := s.Image != nil && e.Image != nil && s.Image.Repository == e.Image.Repository && (s.Image.Tag == e.Image.Tag || app.Spec.IsAssistant()) ||
			s.Helm != nil && e.Helm != nil && s.Helm.Repo == e.Helm.Repo && s.Helm.Chart == e.Helm.Chart
		if same && (found == nil || entries[i].Name == app.Name) {
			found = &entries[i]
		}
	}
	if found == nil || !fromCatalog(app, deploys) {
		return nil
	}
	return found
}

// CatalogUpdate is the catalog entry with a newer version of app's image,
// nil when app takes none (E-380): it asks for it (autoUpdate), runs Ready,
// is no personal app, copy or chart, comes from the catalog, and that has
// its image in a newer version with a digest.
func CatalogUpdate(app *cellv1.App, deploys []cellv1.Deploy, entries []cellv1.App) *cellv1.App {
	s := app.Spec
	if !s.AutoUpdate || s.OwnTrial() || s.CopyOf != nil || s.Source.Image == nil || !app.DeletionTimestamp.IsZero() || app.Status.Phase != cellv1.PhaseReady {
		return nil
	}
	e := CatalogOf(app, deploys, entries)
	if e == nil || e.Spec.Digests[e.Spec.Version] == "" || !NewerVersion(e.Spec.Version, s.Version) {
		return nil
	}
	return e
}

// AssistantForm is how the catalog's entry runs a person's assistant, as the
// patch of app's spec that brings it there, and its name; nil when app is no
// assistant or runs that way already (E-944). Nobody but the platform writes
// an assistant's command, settings and files, so it takes them as they
// become better, not only with a new version, and with them the computer they
// work on (E-1616). What its person set and what else it needs stay as they
// are.
func AssistantForm(app, entry *cellv1.App) (map[string]any, string) {
	if !app.Spec.IsAssistant() || app.Spec.Source.Image == nil || entry == nil || entry.Spec.Source.Image == nil {
		return nil, ""
	}
	// Its room only grows: more than the catalog says was given to it here.
	room := func(s *cellv1.AppSpec) map[string]any {
		is, asks := app.Spec.Source.Image.Resources, s.Source.Image.Resources
		more := func(has, wants corev1.ResourceList) map[string]any {
			out := map[string]any{"memory": "0"}
			for _, k := range []corev1.ResourceName{corev1.ResourceMemory, corev1.ResourceCPU} {
				h, w := has[k], wants[k]
				if w.Cmp(h) < 0 {
					w = h
				}
				if !w.IsZero() {
					out[string(k)] = w.String()
				}
			}
			return out
		}
		return map[string]any{"requests": more(is.Requests, asks.Requests), "limits": more(is.Limits, asks.Limits)}
	}
	form := func(s *cellv1.AppSpec) (map[string]any, []byte) {
		i, v := s.Source.Image, entry.Spec.Version
		m := map[string]any{
			"source": map[string]any{"image": map[string]any{"command": i.Command, "env": i.Env, "files": i.Files, "tag": i.Tag, "resources": room(s)}},
			"needs":  map[string]any{"computer": s.Needs.Computer},
		}
		if entry.Spec.Digests[v] != "" && app.Spec.Version == v {
			m["digests"] = map[string]any{v: s.Digests[v]}
		}
		raw, _ := json.Marshal(m) // plain fields: it cannot fail
		return m, raw
	}
	_, has := form(&app.Spec)
	want, raw := form(&entry.Spec)
	if bytes.Equal(has, raw) {
		return nil, ""
	}
	return want, fmt.Sprintf("%x", sha256.Sum256(raw))[:16]
}

// Form is what entry, the catalog's, brings app beside its version without
// asking anyone, as the patch of app's spec and its name; nil for nothing
// (E-1170). A person's assistant takes its form whole (AssistantForm), and
// an app that came in over Deploy takes none: who set it up there may have
// wanted it otherwise than the catalog has it.
func Form(app, entry *cellv1.App, deploys []cellv1.Deploy, changes []cellv1.ChangeRequest) (json.RawMessage, string) {
	if app.Spec.IsAssistant() {
		form, name := AssistantForm(app, entry)
		next := app.DeepCopy()
		if form == nil {
			return nil, ""
		}
		next.Spec.Source.Image, next.Spec.Needs.Computer = entry.Spec.Source.Image, entry.Spec.Needs.Computer
		if next.Unfilled() != "" {
			return nil, "" // it reads what this person's does not have (E-1171)
		}
		raw, _ := json.Marshal(form) // plain fields: it cannot fail
		return raw, name
	}
	if entry == nil || app.Spec.Source.Image == nil || LastDeploy(app, deploys) != nil {
		return nil, ""
	}
	form, _, err := cellv1.Brings(app, entry, Kept(app, changes))
	if err != nil || form == nil {
		return nil, "" // specs the cluster holds: they always read
	}
	return form, fmt.Sprintf("%x", sha256.Sum256(form))[:16]
}

// NewRights is what entry has that would let app do more than it may, as the
// patch of app's spec an admin says yes to; nil for nothing (E-1170).
func NewRights(app, entry *cellv1.App, deploys []cellv1.Deploy, changes []cellv1.ChangeRequest) json.RawMessage {
	if app.Spec.Source.Image == nil || LastDeploy(app, deploys) != nil {
		return nil
	}
	_, asks, err := cellv1.Brings(app, entry, Kept(app, changes))
	if err != nil {
		return nil // as in Form
	}
	return asks
}

// Kept are the settings of app that people and agents changed since it was
// installed: the catalog does not take them back.
func Kept(app *cellv1.App, changes []cellv1.ChangeRequest) []string {
	var keys []string
	for i := range changes {
		cr := &changes[i]
		if cr.Spec.App == app.Name && cr.Status.AppUID == string(app.UID) && cr.Spec.Requester.Kind != "Operator" && cr.Labels[LabelUpdateForm] == "" {
			keys = append(keys, cr.Sets()...)
		}
	}
	return keys
}

// FormUpdate is the catalog's entry at app's own version when app may take
// what that brings now (Form), else nil: it asks for updates, runs Ready,
// nothing else is under way for it, and that form never ran before. One that
// rolled back or that a person undid does not come back.
func FormUpdate(app *cellv1.App, deploys []cellv1.Deploy, entries []cellv1.App, changes []cellv1.ChangeRequest) *cellv1.App {
	s := app.Spec
	if !s.AutoUpdate || s.OwnTrial() || s.CopyOf != nil || !app.DeletionTimestamp.IsZero() || app.Status.Phase != cellv1.PhaseReady {
		return nil
	}
	e := CatalogOf(app, deploys, entries)
	// An entry for a newer version may bring what this one cannot read. An
	// app past its entry followed a release of the same form (E-640).
	if e == nil || NewerVersion(e.Spec.Version, s.Version) {
		return nil
	}
	if e.Spec.Version != s.Version {
		e = e.DeepCopy()
		e.Spec.Version = s.Version
	}
	form, name := Form(app, e, deploys, changes)
	if form == nil || slices.ContainsFunc(changes, func(cr cellv1.ChangeRequest) bool {
		return cr.Spec.App == app.Name && (underWay(&cr) ||
			cr.Labels[LabelUpdateForm] == name && cr.Status.Phase != cellv1.RunFailed &&
				// Together with a version it may have been that: it gets a try alone.
				(cr.Labels[LabelUpdateTo] == "" || cr.Status.Phase != cellv1.RunRolledBack))
	}) {
		return nil
	}
	return e
}

// NextUpdate is what app takes in its next update from the catalog, nil for
// nothing: the newest version its entry in followed (the entries with the
// releases they follow) lets it have, or, with none or one that went back, how
// the shipped entry runs the version it has (E-1606).
func NextUpdate(app *cellv1.App, deploys []cellv1.Deploy, followed, shipped []cellv1.App, changes []cellv1.ChangeRequest) *cellv1.App {
	if e := CatalogUpdate(app, deploys, followed); e != nil && UpdateDue(app, e.Spec.Version, changes) {
		return e
	}
	return FormUpdate(app, deploys, shipped, changes)
}

// UpdatePatch is the change that brings app to entry with form (nil: the
// version alone) of that name, and the labels it is known by; no patch when
// that is nothing.
func UpdatePatch(app, entry *cellv1.App, form json.RawMessage, name string) ([]byte, map[string]string, error) {
	what, labels := map[string]any{}, map[string]string{}
	if form != nil {
		if err := json.Unmarshal(form, &what); err != nil {
			return nil, nil, err
		}
		labels[LabelUpdateForm] = name
	}
	if v := entry.Spec.Version; v != app.Spec.Version {
		what["version"], what["digests"] = v, map[string]any{v: entry.Spec.Digests[v]}
		labels[LabelUpdateTo] = v
	}
	if len(what) == 0 {
		return nil, nil, nil
	}
	raw, err := json.Marshal(what)
	return raw, labels, err
}

// underWay tells whether cr holds up the next update of its app.
func underWay(cr *cellv1.ChangeRequest) bool {
	return !cr.Status.Phase.Ended() && (cr.Labels[LabelNewRights] == "" || cr.Spec.Approval.Decision != "")
}

// UpdateDue says whether app may take version now: nothing else under way
// for it, and version did not go back before.
func UpdateDue(app *cellv1.App, version string, changes []cellv1.ChangeRequest) bool {
	for _, cr := range changes {
		switch {
		case cr.Spec.App != app.Name:
		case underWay(&cr), wentBack(app, &cr, version):
			return false
		}
	}
	return true
}

// WentBack tells whether app had version and went back from it: it rolled
// back by itself, or a person undid it. A person decides then.
func WentBack(app *cellv1.App, version string, changes []cellv1.ChangeRequest) bool {
	return slices.ContainsFunc(changes, func(cr cellv1.ChangeRequest) bool { return cr.Spec.App == app.Name && wentBack(app, &cr, version) })
}

func wentBack(app *cellv1.App, cr *cellv1.ChangeRequest, version string) bool {
	if cr.Status.AppUID != "" && cr.Status.AppUID != string(app.UID) {
		return false // An app of the same name that was removed since.
	}
	return cr.Status.Phase == cellv1.RunRolledBack && cr.Labels[LabelUpdateTo] == version ||
		cr.Status.Phase == cellv1.RunSucceeded && cr.Labels[LabelUndone] == version
}

// Postponement is an admin's wish that an app's update waits: the operator
// takes none for the app before Until (E-562). The window after it takes
// the update as usual.
type Postponement struct {
	Until  time.Time `json:"until"`
	By     string    `json:"by"`
	Reason string    `json:"reason,omitempty"`
}

// ReadPostponed is the postponements in the Updates ConfigMap (key
// "postponed", a JSON object by app name); none while the key is empty.
func ReadPostponed(ctx context.Context, c client.Reader) (map[string]Postponement, error) {
	var cm corev1.ConfigMap
	if err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: Updates}, &cm); err != nil && !apierrors.IsNotFound(err) {
		return nil, err
	}
	out := map[string]Postponement{}
	if raw := cm.Data["postponed"]; raw != "" {
		if err := json.Unmarshal([]byte(raw), &out); err != nil {
			return nil, fmt.Errorf("ConfigMap %s: postponed: %w", Updates, err)
		}
	}
	return out, nil
}

// NextOpen is when the window next opens for an update that may run from t
// on: t itself while the window is open then. In UTC, as the API answers
// and stores times (E-426).
func (w UpdateWindow) NextOpen(t time.Time) time.Time {
	if w.Open(t) {
		return t.UTC()
	}
	// The window opens on a full hour of the cell's time zone.
	l := t.In(w.Location())
	h := time.Date(l.Year(), l.Month(), l.Day(), l.Hour()+1, 0, 0, 0, w.Location())
	for !w.Open(h) {
		h = h.Add(time.Hour)
	}
	return h.UTC()
}

// SkipWindows is when the n-th window from t on ends: the update that would
// run at t runs in the window after those. A window that never closes
// counts a day.
func (w UpdateWindow) SkipWindows(t time.Time, n int) time.Time {
	if w.Hours >= 24 {
		return t.AddDate(0, 0, n)
	}
	for range n {
		t = w.NextOpen(t)
		for w.Open(t) {
			t = t.Add(time.Hour)
		}
	}
	return t
}
