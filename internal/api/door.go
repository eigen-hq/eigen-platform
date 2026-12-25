package api

import (
	"cmp"
	"context"
	"crypto/rand"
	_ "embed"
	"fmt"
	"html/template"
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
	"github.com/eigen-hq/eigen-platform/internal/cell"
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

// doorWords are what the page says in one language. %s is the app.
type doorWords struct {
	title, why map[string]string
	// asked is why for a restart somebody asked for.
	asked string
	// What to do meanwhile: wait, begin for one that was never there before,
	// hurry when it is down, resume when it is switched off, wake for an
	// assistant that rests. slow says that an update takes longer than it
	// should.
	wait, begin, hurry, resume, wake, slow string
	since, others, assistant               string
	took                                   func(minutes int) string
	// What visitors read of an app without a sign-in, such as the company's
	// own website: they know neither the app nor anyone who works here.
	soon, gone [3]string
	// signIn is the page at the cell's sign-in while that restarts.
	signIn [4]string
}

var doorSays = map[string]doorWords{
	"en": {
		title: map[string]string{
			appStarting: "%s is getting ready", appUpdating: "%s is being updated", appRestoring: "%s is coming back from a backup",
			appRestarting: "%s is starting again", appDown: "%s is not working right now", appPaused: "%s is switched off", appResting: "%s is resting",
		},
		why: map[string]string{
			appStarting:   "It is new here, and its first start takes a few minutes.",
			appUpdating:   "What you saved in it stays as it is.",
			appRestoring:  "The more there is in it, the longer that takes.",
			appRestarting: "It had stopped answering. The platform noticed and is starting it again.",
			appDown:       "It did not come back by itself. Whoever looks after your IT knows about it, and the platform keeps trying.",
			appPaused:     "Someone who looks after your IT paused it. What is in it stays.",
			appResting:    "It does nothing for now and answers no mail. What it has learned stays.",
		},
		asked:  "That usually takes a minute or two.",
		wait:   "You don't have to do anything: this page opens it as soon as it is back.",
		begin:  "You don't have to do anything: this page opens it as soon as it is ready.",
		hurry:  "If it cannot wait, talk to whoever looks after your IT.",
		resume: "If you need it, ask them to start it again. This page then opens it by itself.",
		wake:   "Is it yours? Your assistant's page says why it rests and how it goes on.",
		slow:   "It takes longer than usual. If the new version does not start, the platform goes back to the one before by itself.",
		since:  "Since", others: "Open your other apps", assistant: "Open your assistant",
		took: func(m int) string {
			if m == 1 {
				return "Last time it took about a minute."
			}
			return fmt.Sprintf("Last time it took about %d minutes.", m)
		},
		soon: [3]string{"This page is back in a moment", "It is being worked on right now.", "You don't have to do anything: it opens here by itself."},
		gone: [3]string{"This page is not available right now", "Please come back later.", ""},
		signIn: [4]string{"Signing in works again in a moment", "The sign-in is starting again, after an update for example. Nothing is lost.",
			"You don't have to do anything: this page goes on by itself.", "If it takes longer than ten minutes, talk to whoever looks after your IT."},
	},
	"de": {
		title: map[string]string{
			appStarting: "%s wird gerade eingerichtet", appUpdating: "%s wird gerade aktualisiert", appRestoring: "%s kommt gerade aus einem Backup zurück",
			appRestarting: "%s startet gerade neu", appDown: "%s geht gerade nicht", appPaused: "%s ist ausgeschaltet", appResting: "%s ruht gerade",
		},
		why: map[string]string{
			appStarting:   "Es ist neu hier, und der erste Start dauert ein paar Minuten.",
			appUpdating:   "Was du darin gespeichert hast, bleibt, wie es ist.",
			appRestoring:  "Je mehr darin liegt, desto länger dauert das.",
			appRestarting: "Es hat nicht mehr geantwortet. Die Plattform hat das bemerkt und startet es neu.",
			appDown:       "Von selbst ist es nicht zurückgekommen. Wer sich um eure IT kümmert, weiß Bescheid, und die Plattform versucht es weiter.",
			appPaused:     "Jemand, der sich um eure IT kümmert, hat es angehalten. Was darin liegt, bleibt.",
			appResting:    "Dieser Assistent arbeitet zurzeit nicht und beantwortet keine Mails. Was er gelernt hat, bleibt.",
		},
		asked:  "Das dauert meist ein bis zwei Minuten.",
		wait:   "Du musst nichts tun: Sobald es wieder da ist, öffnet diese Seite es von selbst.",
		begin:  "Du musst nichts tun: Sobald es fertig ist, öffnet diese Seite es von selbst.",
		hurry:  "Wenn es nicht warten kann, sprich mit der Person, die sich um eure IT kümmert.",
		resume: "Wenn du es brauchst, bitte sie, es wieder einzuschalten. Diese Seite öffnet es dann von selbst.",
		wake:   "Ist es deiner? Auf der Seite deines Assistenten steht, warum er ruht und wie es weitergeht.",
		slow:   "Es dauert länger als sonst. Startet die neue Version nicht, geht die Plattform von selbst auf die vorige zurück.",
		since:  "Seit", others: "Deine anderen Apps öffnen", assistant: "Deinen Assistenten öffnen",
		took: func(m int) string {
			if m == 1 {
				return "Beim letzten Mal hat es etwa eine Minute gedauert."
			}
			return fmt.Sprintf("Beim letzten Mal hat es etwa %d Minuten gedauert.", m)
		},
		soon: [3]string{"Diese Seite ist gleich wieder da", "Gerade wird an ihr gearbeitet.", "Du musst nichts tun: Sie öffnet sich hier von selbst."},
		gone: [3]string{"Diese Seite ist gerade nicht erreichbar", "Schau später noch einmal vorbei.", ""},
		signIn: [4]string{"Die Anmeldung geht gleich wieder", "Sie startet gerade neu, zum Beispiel nach einem Update. Es geht nichts verloren.",
			"Du musst nichts tun: Hier geht es von selbst weiter.", "Dauert es länger als zehn Minuten, sprich mit der Person, die sich um eure IT kümmert."},
	},
}

// doorView is the page as door.html takes it.
type doorView struct {
	Lang, Nonce, Face      string
	Title, Why, For        string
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
	Now    func() time.Time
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
	says := doorSays[lang].signIn
	return doorView{Lang: lang, Face: "think", Title: says[0], Why: says[1], Text: says[2:], Asks: "/realms/cell"}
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
		silent, _, err := cell.SilentHosts(ctx, d.Kube, "app-"+app.Name, app.Name)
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
	appResting: "Its person can start it again on their assistant's page (updateMyAssistant)",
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
	if c, err := r.Cookie("cell_lang"); err == nil && doorSays[c.Value].title != nil {
		return c.Value
	}
	return cmp.Or(cell.LanguageOf(r.Header.Get("Accept-Language")), "en")
}

func (d *Door) view(app *cellv1.App, state string, slow bool, took int, asked bool, lang string) doorView {
	says := doorSays[lang]
	v := doorView{Lang: lang, Face: "think"}
	switch state {
	case appDown:
		v.Face = "sorry"
	case appPaused, appResting:
		v.Face = "sleep"
	}
	if app == nil || app.Spec.Open() {
		words := says.soon
		if state == appDown || state == appPaused {
			words = says.gone
		}
		v.Title, v.Why = words[0], words[1]
		if words[2] != "" {
			v.Text = []string{words[2]}
		}
		return v
	}
	v.Title = fmt.Sprintf(says.title[state], cmp.Or(app.Spec.Title, app.Name))
	if app.Spec.Owner == "" && app.Spec.UsedFor != app.Spec.Title {
		v.For = app.Spec.UsedFor
	}
	v.Why = says.why[state]
	switch state {
	case appStarting:
		v.Text = []string{says.begin}
	case appPaused:
		v.Text = []string{says.resume}
	case appResting:
		v.Text = []string{says.wake}
	case appDown:
		v.Text = []string{says.wait, says.hurry}
	default:
		v.Text = []string{says.wait}
	}
	if state == appRestarting && asked {
		v.Why = says.asked
	}
	if slow {
		v.Text = append(v.Text, says.slow)
	}
	if at := app.Status.Away; at != nil && state != appPaused && state != appResting {
		v.SinceWord, v.Since = says.since, at.UTC().Format(time.RFC3339)
	}
	if took > 0 && !slow {
		v.Took = says.took(took)
	}
	if state == appResting && d.Console != "" {
		v.OthersWord, v.Others = says.assistant, "https://"+d.Console+"/assistant"
	} else if d.Start != "" {
		v.OthersWord, v.Others = says.others, "https://"+d.Start+"/"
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
