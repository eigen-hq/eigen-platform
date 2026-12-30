package api

import (
	"cmp"
	"context"
	"crypto/rand"
	_ "embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	appcatalog "github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// The page at the address of an app that does not answer (E-1061): what is
// going on with it, in words for whoever wanted to work in it, and since
// when. It lets them in by itself once the app is back. The operator leads
// the address here for as long as nothing of the app answers
// (internal/controller/door.go).

//go:embed door.html
var doorHTML string

var doorPage = template.Must(template.New("door").Parse(doorHTML))

// How an app is that people cannot use right now, the same here and in
// their list of apps (MyApp.state).
const (
	appStarting   = "starting"   // its first start
	appUpdating   = "updating"   // a change of it runs
	appRestoring  = "restoring"  // its data comes from a backup
	appRestarting = "restarting" // it ran, and is started again
	appDown       = "down"       // it did not come back by itself
	appPaused     = "paused"     // an admin switched it off
	appResting    = "resting"    // a person's assistant that has nothing to do
	appMoving     = "moving"     // the whole cell goes to a new server (E-1862)
)

// awayState says how an app is that people cannot use, "" for one that runs.
func awayState(a *cellv1.App) string {
	switch {
	case a.Spec.Paused || a.Status.Phase == cellv1.PhasePaused:
		return appPaused
	case isDown(a):
		return appDown
	case a.Status.Away == nil:
		return ""
	}
	if c := apimeta.FindStatusCondition(a.Status.Conditions, "Ready"); c != nil && c.Reason == cell.AssistantRests {
		return appResting
	}
	switch a.Status.Phase {
	case cellv1.PhaseInstalling, "":
		return appStarting
	case cellv1.PhaseUpdating, cellv1.PhaseRollingBack:
		return appUpdating
	case cellv1.PhaseRestoring:
		return appRestoring
	}
	return appRestarting
}

// What the page says; %s is the app. Who opens it reads it in their language
// (E-1134).
var (
	doorTitle = map[string]string{
		appStarting: "%s is getting ready", appUpdating: "%s is being updated", appRestoring: "%s is coming back from a backup",
		appRestarting: "%s is starting again", appDown: "%s is not working right now", appPaused: "%s is switched off", appResting: "%s is resting",
		appMoving: "%s is moving to a new server",
	}
	doorWhy = map[string]string{
		appStarting:   "It is new here, and its first start takes a few minutes.",
		appUpdating:   "What you saved in it stays as it is.",
		appRestoring:  "The more there is in it, the longer that takes.",
		appRestarting: "It had stopped answering. The platform noticed and is starting it again.",
		appDown:       "It did not come back by itself. Whoever looks after your IT knows about it, and the platform keeps trying.",
		appPaused:     "Someone who looks after your IT paused it. What is in it stays.",
		appResting:    "It does nothing for now and answers no mail. What it has learned stays.",
		appMoving:     "Everything you saved comes along. You sign in there as before.",
	}
)

// doorView is the page as door.html takes it.
type doorView struct {
	Lang, Nonce, Face string
	// Product is what the app is called beside the word people know it by.
	Title, Why, Product    string
	Text                   []string
	SinceWord, Since, Took string
	OthersWord, Others     string
	// Mark is what the page asks for: it loads again once that is another.
	Mark string
	// Again: the address was opened, not a form sent there.
	Again bool
	// Asks is where the page looks whether it is back.
	Asks string
}

// Door answers for an app that does not (E-1061): a page to a browser that
// opens it, and to everything else that it is away for a while. It needs the
// cluster alone, so it is there before the rest of the API.
type Door struct {
	Kube client.Client
	Log  *slog.Logger
	// Start is the host of the page with everyone's apps, "" without one.
	Start string
	// Console is the host of the console, where people look after their
	// assistant.
	Console string
	// SignIn is the host of the cell's sign-in.
	SignIn string
	// Catalog has the words apps are known by in other languages.
	Catalog fs.FS
	Now     func() time.Time
	// looked is when the page last looked at each address (release).
	looked sync.Map
}

func (d *Door) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := context.WithValue(r.Context(), looksOver{}, true)
	host := onHost(r)
	if d.SignIn != "" && host == d.SignIn {
		d.release(ctx, host, nil)
		en := signInDoor("en")
		d.answer(w, r, appRestarting, signInDoor(doorLanguage(r)), errorf(http.StatusServiceUnavailable, "%s | %s | Try again in a minute.", en.Title, en.Why))
		return
	}
	app := d.appOn(ctx, host)
	if app != nil {
		d.release(ctx, host, app)
	}
	state, slow, took := appRestarting, false, 0
	var running *cellv1.ChangeRequest
	if app != nil {
		// "" is the moment in which it came back.
		state = cmp.Or(awayState(app), appRestarting)
		if at, err := cell.MovingOut(ctx, d.Kube); err == nil && !at.IsZero() && state != appPaused && state != appResting {
			state = appMoving
		}
		running, took = d.pace(ctx, app, state)
		if away := app.Status.Away; away != nil && state == appUpdating {
			slow = d.Now().Sub(away.Time) > max(10*time.Minute, 2*time.Duration(took)*time.Minute)
		}
	}
	mark := state
	if slow {
		mark += "-slow"
	}
	en := d.view(app, state, slow, took, running != nil, "en")
	d.answer(w, r, mark, d.view(app, state, slow, took, running != nil, doorLanguage(r)),
		errorf(http.StatusServiceUnavailable, "%s | %s | %s | raw: state %s", en.Title, en.Why, cmp.Or(doorAgain[state], "Try again in a minute."), mark))
}

// answer writes the page v to a browser that opens the address, and said to
// everything else.
func (d *Door) answer(w http.ResponseWriter, r *http.Request, mark string, v doorView, said *Error) {
	h := w.Header()
	h.Set("Cell-Door", mark)
	h.Set("Cache-Control", "no-store")
	h.Set("Retry-After", "30")
	h.Set("X-Content-Type-Options", "nosniff")
	if !opensPage(r) {
		writeError(w, said)
		return
	}
	v.Nonce, v.Mark, v.Again, v.Asks = rand.Text(), mark, r.Method != http.MethodPost, cmp.Or(v.Asks, "/")
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'nonce-"+v.Nonce+"'; script-src 'nonce-"+v.Nonce+"'; connect-src 'self'; base-uri 'none'; form-action 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(http.StatusServiceUnavailable)
	if r.Method == http.MethodHead {
		return
	}
	if err := doorPage.Execute(w, v); err != nil {
		d.Log.Info("the page of an app that does not answer", "error", err)
	}
}

// signInDoor is the page at the sign-in's address. The root there is
// nothing's: what is asked is the realm.
func signInDoor(lang string) doorView {
	in := func(words string) string { return say.In(lang, words) }
	return doorView{Lang: lang, Face: "think", Asks: "/realms/cell",
		Title: in("Signing in works again in a moment"), Why: in("The sign-in is starting again, after an update for example. Nothing is lost."),
		Text: []string{in("You don't have to do anything: this page goes on by itself."), in("If it takes longer than ten minutes, talk to whoever looks after your IT.")}}
}

// doorLook is how often at most the page looks whether it still belongs
// where it stands.
const doorLook = 2 * time.Second

// release takes the page away once everything answers there again: the
// operator does it within a second, but not while it is updated or down
// itself, and what runs must not stay behind the page for that.
func (d *Door) release(ctx context.Context, host string, app *cellv1.App) {
	now := d.Now()
	if at, ok := d.looked.Load(host); ok && now.Sub(at.(time.Time)) < doorLook {
		return
	}
	d.looked.Store(host, now)
	route := &unstructured.Unstructured{}
	route.SetGroupVersionKind(schema.GroupVersionKind{Group: "traefik.io", Version: "v1alpha1", Kind: "IngressRoute"})
	route.SetNamespace(cell.SystemNamespace)
	if app == nil {
		up, err := cell.Answering(ctx, d.Kube, cell.SystemNamespace)
		if err != nil || !up[cell.SignInService] {
			d.unseen(host, err)
			return
		}
		route.SetName(cell.SignInDoor)
	} else {
		silent, _, err := cell.SilentHosts(ctx, d.Kube, "app-"+app.Name, app)
		if err != nil || len(silent) > 0 {
			d.unseen(host, err)
			return
		}
		route.SetName(cell.AppDoor(app.Name))
	}
	d.unseen(host, client.IgnoreNotFound(d.Kube.Delete(ctx, route)))
}

func (d *Door) unseen(host string, err error) {
	if err != nil {
		d.Log.Info("the page at an address where nothing answers: whether something does again", "host", host, "error", err)
	}
}

// doorAgain is what a program is told to do where trying again in a minute
// changes nothing.
var doorAgain = map[string]string{
	appDown:    "Try again later.",
	appPaused:  "Someone who looks after your IT can start it again.",
	appResting: "Its person can start it again on their assistant's page.",
	appMoving:  "Try again in an hour.",
}

// opensPage tells a person who opens an address from a program that asks it.
func opensPage(r *http.Request) bool {
	if mode := r.Header.Get("Sec-Fetch-Mode"); mode != "" && mode != "navigate" {
		return false
	}
	return slices.Contains([]string{http.MethodGet, http.MethodHead, http.MethodPost}, r.Method) && strings.Contains(r.Header.Get("Accept"), "text/html")
}

// doorLanguage is the language of who opens the app: as they chose it in the
// platform's pages, before that their browser's.
func doorLanguage(r *http.Request) string {
	if c, err := r.Cookie("cell_lang"); err == nil && (c.Value == "en" || say.Speaks(c.Value)) {
		return c.Value
	}
	return cmp.Or(cell.LanguageOf(r.Header.Get("Accept-Language")), "en")
}

// words are the catalog's: without them an app has its own.
func (d *Door) words() appWords {
	if d.Catalog == nil {
		return nil
	}
	entries, err := appcatalog.Entries(d.Catalog)
	if err != nil {
		d.Log.Info("the page of an app that does not answer: the catalog's words", "error", err)
	}
	return entries
}

func (d *Door) view(app *cellv1.App, state string, slow bool, took int, asked bool, lang string) doorView {
	in := func(words string) string { return say.In(lang, words) }
	v := doorView{Lang: lang, Face: "think"}
	switch state {
	case appDown:
		v.Face = "sorry"
	case appPaused, appResting:
		v.Face = "sleep"
	}
	// What visitors read of an app without a sign-in, such as the company's
	// own website: they know neither the app nor anyone who works here.
	if app == nil || app.Spec.Open() {
		if state == appDown || state == appPaused {
			v.Title, v.Why = in("This page is not available right now"), in("Please come back later.")
			return v
		}
		v.Title, v.Why = in("This page is back in a moment"), in("It is being worked on right now.")
		v.Text = []string{in("You don't have to do anything: it opens here by itself.")}
		return v
	}
	// By the name on its tile, for that is what they pressed (E-1335).
	name := cmp.Or(app.Spec.Title, app.Name)
	if word := d.words().tile(app, lang); word != "" {
		name, v.Product = in("The app "+word), name
	}
	v.Title = in(fmt.Sprintf(doorTitle[state], name))
	v.Why = in(doorWhy[state])
	if state == appRestarting && asked {
		v.Why = in("That usually takes a minute or two.")
	}
	// What to do meanwhile.
	back := in("You don't have to do anything: this page opens it as soon as it is back.")
	switch state {
	case appStarting: // It was never there before.
		v.Text = []string{in("You don't have to do anything: this page opens it as soon as it is ready.")}
	case appPaused:
		v.Text = []string{in("If you need it, ask them to start it again. This page then opens it by itself.")}
	case appResting:
		v.Text = []string{in("Is it yours? Your assistant's page says why it rests and how it goes on.")}
	case appMoving: // The page goes with this server: it opens nothing by itself.
		v.Text = []string{in("That takes about an hour. Open the address again then.")}
	case appDown:
		v.Text = []string{back, in("If it cannot wait, talk to whoever looks after your IT.")}
	default:
		v.Text = []string{back}
	}
	if slow {
		v.Text = append(v.Text, in("It takes longer than usual. If the new version does not start, the platform goes back to the one before by itself."))
	}
	if at := app.Status.Away; at != nil && state != appPaused && state != appResting {
		v.SinceWord, v.Since = in("Since"), at.UTC().Format(time.RFC3339)
	}
	if took > 0 && !slow {
		v.Took = in("Last time it took about a minute.")
		if took > 1 {
			v.Took = in(fmt.Sprintf("Last time it took about %d minutes.", took))
		}
	}
	if state == appResting && d.Console != "" {
		v.OthersWord, v.Others = in("Open your assistant"), "https://"+d.Console+"/assistant"
	} else if d.Start != "" {
		v.OthersWord, v.Others = in("Open your other apps"), "https://"+d.Start+"/"
	}
	return v
}

// pace is the change that keeps the app from people now, and how many
// minutes the last one like it did, 0 when nobody can say.
func (d *Door) pace(ctx context.Context, app *cellv1.App, state string) (running *cellv1.ChangeRequest, minutes int) {
	var took time.Duration
	var at time.Time
	note := func(from, until time.Time) {
		if until.After(at) {
			at, took = until, until.Sub(from)
		}
	}
	if state == appRestoring {
		var restores cellv1.RestoreList
		if err := d.Kube.List(ctx, &restores); err != nil {
			return nil, 0
		}
		for _, x := range restores.Items {
			if x.Spec.App == app.Name && x.Status.AppUID == string(app.UID) && x.Status.Phase == cellv1.RunCompleted && x.Status.StartedAt != nil && x.Status.CompletedAt != nil {
				note(x.Status.StartedAt.Time, x.Status.CompletedAt.Time)
			}
		}
	}
	var changes cellv1.ChangeRequestList
	if err := d.Kube.List(ctx, &changes); err != nil {
		return nil, 0
	}
	for i := range changes.Items {
		if c := &changes.Items[i]; c.Spec.App == app.Name && c.Status.Phase == cellv1.RunRunning {
			running = c
		}
	}
	if running != nil && state != appRestoring {
		for _, c := range changes.Items {
			if c.Spec.App == app.Name && c.Status.AppUID == string(app.UID) && c.Spec.Action == running.Spec.Action && c.Status.Phase == cellv1.RunSucceeded && c.Status.AppliedAt != nil && c.Status.CheckedFrom != nil {
				note(c.Status.AppliedAt.Time, c.Status.CheckedFrom.Time)
			}
		}
	}
	return running, int(math.Ceil(took.Minutes()))
}

// appOn is the app people reach at host, nil for none.
func (d *Door) appOn(ctx context.Context, host string) *cellv1.App {
	var apps cellv1.AppList
	if err := d.Kube.List(ctx, &apps); err != nil {
		d.Log.Info("the page of an app that does not answer", "error", err)
		return nil
	}
	for i := range apps.Items {
		if slices.Contains(hostsOf(&apps.Items[i]), host) {
			return &apps.Items[i]
		}
	}
	return nil
}

// hostsOf are the names an app is served at.
func hostsOf(a *cellv1.App) []string {
	var hosts []string
	if u, err := url.Parse(a.Status.URL); err == nil && u.Host != "" {
		hosts = append(hosts, u.Host)
	}
	if own := a.Status.Domain; own != nil {
		hosts = append(hosts, own.Name)
	}
	for _, h := range a.Status.Hosts {
		hosts = append(hosts, h.Address)
		if h.Domain != nil {
			hosts = append(hosts, h.Domain.Name)
		}
	}
	return hosts
}
