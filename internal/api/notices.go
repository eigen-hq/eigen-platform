package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/say"
	"github.com/eigen-hq/eigen-platform/internal/store"
	"github.com/eigen-hq/eigen-platform/internal/webpush"
)

// What waits for a person reaches them while no page is open (E-1140): once
// in the morning, by the phone they connected or else by mail, and at once on
// the phone when it cannot wait. One word for all apps, from the list they
// read on the start page (E-1131).

// Notices keeps the browsers people connected and what each knows of already,
// in the platform database.
type Notices interface {
	ConnectBrowser(ctx context.Context, b store.NoticeBrowser) (store.NoticeBrowser, error)
	NoticeBrowsers(ctx context.Context, personID string) ([]store.NoticeBrowser, error)
	DisconnectBrowser(ctx context.Context, personID string, id int64) error
	BrowserHeard(ctx context.Context, id int64, at time.Time) error
	Heard(ctx context.Context) (map[string]store.Heard, error)
	SetHeard(ctx context.Context, personID string, h store.Heard) error
}

// noticesKey is the Secret in cell-system with the key the cell signs its
// messages to browsers with. It ships without data.
const noticesKey = "cell-notices"

const (
	// morningFrom is the hour the word goes out, or the first after somebody's
	// quiet hours; morningFor is for how many hours it still is one: a cell
	// that was off comes with nothing late in the afternoon.
	morningFrom, morningFor = 7, 4
	// noticeLines is how many things a mail names, the most pressing first.
	noticeLines = 5
	// toldAtOnce is for how many people the apps are asked at the same time.
	toldAtOnce = 4
)

// Ways the word in the morning comes.
const (
	byBrowsers  = "browsers"
	byMail      = "mail"
	byAssistant = "assistant"
	byNothing   = "nothing"
	byNobody    = "off"
)

// noticesView is how what waits reaches a person while no page is open.
type noticesView struct {
	// Key is what a browser connects to (applicationServerKey).
	Key string `json:"key"`
	// Morning is how the next word in the morning comes: browsers, mail, off
	// when they want none, or nothing when no way leads to them.
	Morning string `json:"morning"`
	// Hour is when it comes, where the cell is.
	Hour int `json:"hour"`
	// ConnectAt is the page on which a phone is connected, opened on it; on a
	// computer it shows a code to scan.
	ConnectAt string              `json:"connectAt,omitempty"`
	Browsers  []noticeBrowserView `json:"browsers"`
}

type noticeBrowserView struct {
	ID     int64      `json:"id,string"`
	Name   string     `json:"name"`
	Since  time.Time  `json:"since"`
	LastAt *time.Time `json:"lastAt,omitempty"`
}

func viewBrowser(b store.NoticeBrowser) noticeBrowserView {
	return noticeBrowserView{ID: b.ID, Name: b.Name, Since: b.At, LastAt: b.LastAt}
}

func (s *Server) notices() (Notices, error) {
	if s.Notices == nil {
		return nil, errorf(http.StatusServiceUnavailable, "I cannot tell you anything on your phone yet | The platform's database is not there. | Try again in a few minutes.")
	}
	return s.Notices, nil
}

// myNotices is what each of these calls starts with: a person, for themselves.
func (s *Server) myNotices(r *http.Request, c *Caller) (Notices, *keycloak.User, error) {
	if c.Via == ViaApp {
		return nil, nil, errorf(http.StatusForbidden, "An app cannot change this | How somebody hears of what waits is theirs to say. | Change it on your start page, under your initials.")
	}
	u, err := s.self(r, c)
	if err != nil {
		return nil, nil, err
	}
	n, err := s.notices()
	return n, u, err
}

func (s *Server) getMyNotices(w http.ResponseWriter, r *http.Request, c *Caller) error {
	n, u, err := s.myNotices(r, c)
	if err != nil {
		return err
	}
	k, err := s.noticeKey(r.Context())
	if err != nil {
		return err
	}
	wants := preferencesOf(u)
	v := noticesView{Hour: morningOf(wants), ConnectAt: s.phoneLink(), Browsers: []noticeBrowserView{}}
	if v.Key, err = k.Public(); err != nil {
		return err
	}
	all, err := n.NoticeBrowsers(r.Context(), u.UID)
	if err != nil {
		return err
	}
	for _, b := range all {
		v.Browsers = append(v.Browsers, viewBrowser(b))
	}
	mail, err := cell.LoadMail(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	brief, err := s.briefed(r.Context(), u.Username)
	if err != nil {
		return err
	}
	switch {
	case wants.Morning == cell.MorningOff:
		v.Morning = byNobody
	case len(all) > 0:
		v.Morning = byBrowsers
	case brief:
		v.Morning = byAssistant
	case mail != nil && u.Email != "":
		v.Morning = byMail
	default:
		v.Morning = byNothing
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// connectMyNotices keeps the browser that calls: only it can make the address
// the push service of its maker takes messages at for it.
func (s *Server) connectMyNotices(w http.ResponseWriter, r *http.Request, c *Caller) error {
	n, u, err := s.myNotices(r, c)
	if err != nil {
		return err
	}
	// A PushSubscription as the browser writes it, with a name.
	var in struct {
		Name           string   `json:"name"`
		Endpoint       string   `json:"endpoint"`
		ExpirationTime *float64 `json:"expirationTime"`
		Keys           struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if err := readJSON(r, &in); err != nil {
		return err
	}
	b := webpush.Browser{Endpoint: in.Endpoint, Key: in.Keys.P256dh, Auth: in.Keys.Auth}
	if err := b.Check(); err != nil {
		return errorf(http.StatusBadRequest, "I cannot reach this browser | What it gave me is not an address for messages. | Load the page again and press the button once more. | raw: %v", err)
	}
	// The address is looked at again each time something goes there
	// (pushClient); one that names a machine in here is refused now.
	if at, err := url.Parse(b.Endpoint); err == nil {
		if ip, err := netip.ParseAddr(at.Hostname()); err == nil && !oci.Public(ip) {
			return errorf(http.StatusBadRequest, "I cannot reach this browser | The address it gave me is not on the internet. | Load the page again and press the button once more. | raw: %s", at.Host)
		}
	}
	name := cut(strings.Join(strings.Fields(in.Name), " "), 60)
	out, err := n.ConnectBrowser(r.Context(), store.NoticeBrowser{PersonID: u.UID, Name: cmp.Or(name, "Browser"), Browser: b})
	if errors.Is(err, store.ErrNoticeBrowsers) {
		return errorf(http.StatusConflict, "This is one device too many | I tell you on up to %d, and you have that many. | Take one away that you no longer use (disconnectMyNotices).", store.MaxNoticeBrowsers)
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, viewBrowser(out))
	return nil
}

func (s *Server) disconnectMyNotices(w http.ResponseWriter, r *http.Request, c *Caller) error {
	n, u, err := s.myNotices(r, c)
	if err != nil {
		return err
	}
	b, err := myBrowser(r, n, u)
	if err != nil {
		return err
	}
	if err := n.DisconnectBrowser(r.Context(), u.UID, b.ID); err != nil && !errors.Is(err, store.ErrNoNoticeBrowser) {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func myBrowser(r *http.Request, n Notices, u *keycloak.User) (store.NoticeBrowser, error) {
	all, err := n.NoticeBrowsers(r.Context(), u.UID)
	if err != nil {
		return store.NoticeBrowser{}, err
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64)
	i := slices.IndexFunc(all, func(b store.NoticeBrowser) bool { return b.ID == id })
	if i < 0 {
		return store.NoticeBrowser{}, errorf(http.StatusNotFound, "This device is not connected any more | You took it away, or the browser on it did. | Connect it again on the device itself. | raw: browser %q", r.PathValue("id"))
	}
	return all[i], nil
}

// tryMyNotices has one of the caller's browsers show how it looks.
func (s *Server) tryMyNotices(w http.ResponseWriter, r *http.Request, c *Caller) error {
	n, u, err := s.myNotices(r, c)
	if err != nil {
		return err
	}
	b, err := myBrowser(r, n, u)
	if err != nil {
		return err
	}
	k, err := s.noticeKey(r.Context())
	if err != nil {
		return err
	}
	lang := preferencesOf(u).Language
	sent, err := s.toBrowsers(r.Context(), k, []store.NoticeBrowser{b}, notice{Title: say.In(lang, "This is how I tell you"),
		Body: say.In(lang, "Once in the morning, and at once when something cannot wait."), Navigate: s.startLink(waitingPage), Lang: lang, Tag: "try"}, true)
	switch {
	case sent:
		w.WriteHeader(http.StatusNoContent)
		return nil
	case err != nil:
		return errorf(http.StatusBadGateway, "%s did not take my message | The service that carries messages there did not answer. | Try again in a few minutes. | raw: %v", b.Name, err)
	}
	return errorf(http.StatusConflict, "%s takes no messages from me any more | The browser on it took that back. | Connect it again on the device itself.", b.Name)
}

// noticeKey is the key the cell signs its messages with, made at the first
// need. Two pods that need it at once end up with the same.
func (s *Server) noticeKey(ctx context.Context) (*webpush.Key, error) {
	for range 3 {
		var sec corev1.Secret
		if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: noticesKey}, &sec); err != nil {
			return nil, fmt.Errorf("the key for messages to browsers (secret %s): %w", noticesKey, err)
		}
		if raw := sec.Data["key"]; len(raw) > 0 {
			return webpush.ReadKey(raw)
		}
		k, err := webpush.NewKey()
		if err != nil {
			return nil, err
		}
		raw, err := k.Bytes()
		if err != nil {
			return nil, err
		}
		was := sec.DeepCopy()
		sec.Data = map[string][]byte{"key": raw}
		switch err := s.Kube.Patch(ctx, &sec, client.MergeFromWithOptions(was, client.MergeFromWithOptimisticLock{})); {
		case err == nil:
			return k, nil
		case !apierrors.IsConflict(err):
			return nil, fmt.Errorf("the key for messages to browsers (secret %s): %w", noticesKey, err)
		}
	}
	return nil, errors.New("the key for messages to browsers keeps changing")
}

// notice is a message as a browser shows it by itself (Declarative Web Push)
// or as the start page's service worker reads it.
type notice struct {
	Title string `json:"title"`
	Body  string `json:"body,omitempty"`
	// Navigate is the page a tap opens.
	Navigate string `json:"navigate"`
	Lang     string `json:"lang,omitempty"`
	// Tag replaces what still stands there with the same.
	Tag string `json:"tag,omitempty"`
	// Badge is the number on the page's icon.
	Badge string `json:"app_badge,omitempty"`
}

// toBrowsers sends n to each of a person's browsers and tells whether one
// took it. One that takes nothing any more is forgotten.
func (s *Server) toBrowsers(ctx context.Context, k *webpush.Key, to []store.NoticeBrowser, n notice, urgent bool) (bool, error) {
	n.Title, n.Body = begin(n.Title, 120), begin(n.Body, 400)
	raw, err := json.Marshal(map[string]any{"web_push": 8030, "notification": n})
	if err != nil {
		return false, err
	}
	sent := false
	var errs []error
	for _, b := range to {
		// Held until the evening for a phone that is off: tomorrow has its own.
		err := k.Send(ctx, pushClient, b.Browser, webpush.Message{Text: raw, Keep: 12 * time.Hour, Urgent: urgent, Topic: n.Tag}, s.startLink("/"), s.now())
		switch {
		case err == nil:
			sent = true
			err = s.Notices.BrowserHeard(ctx, b.ID, s.now())
		case errors.Is(err, webpush.ErrGone):
			if err = s.Notices.DisconnectBrowser(ctx, b.PersonID, b.ID); errors.Is(err, store.ErrNoNoticeBrowser) {
				err = nil
			}
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("message to browser %d: %w", b.ID, err))
		}
	}
	return sent, errors.Join(errs...)
}

// waitingPage is where the start page lists all that waits.
const waitingPage = "/waiting"

// phoneLink is where somebody has their phone tell them, opened on it; "" on a
// cell without a start page, which alone can.
func (s *Server) phoneLink() string {
	if s.start() == nil {
		return ""
	}
	return s.startLink("/phone")
}

// startLink is a page of the start page, or the console on a cell without one.
func (s *Server) startLink(page string) string {
	switch p := s.start(); {
	case p != nil:
		return "https://" + p.Host + page
	case s.Console != nil:
		return "https://" + s.Console.Host + "/"
	}
	return ""
}

// sees notes that c read the list themselves: what they saw is no news to them
// tomorrow. An assistant that looks for them says nothing about what they saw.
func (s *Server) sees(ctx context.Context, c *Caller, v inboxView) {
	if s.Notices == nil || c.ID == "" || c.Via != "" || c.Role == RoleAgent || c.Support != "" {
		return
	}
	saw := v.ids()
	if was, ok := s.lookedAt.Load(c.ID); ok && slices.Equal(was.([]string), saw) {
		return
	}
	s.lookedAt.Store(c.ID, saw)
	ctx, done := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	go func() {
		defer done()
		heard, err := s.Notices.Heard(ctx)
		if err == nil {
			knows := slices.Concat(saw, v.still(heard[c.ID].Items))
			slices.Sort(knows)
			err = s.Notices.SetHeard(ctx, c.ID, store.Heard{Items: slices.Compact(knows)})
		}
		if err != nil {
			s.lookedAt.Delete(c.ID)
			s.log().Warn("not noted what somebody saw", "user", c.Username, "error", err)
		}
	}()
}

// ids are what waits now, sorted.
func (v *inboxView) ids() []string {
	out := []string{}
	for _, it := range v.Items {
		out = append(out, it.ID)
	}
	slices.Sort(out)
	return out
}

// still is what somebody knew of and what waits on, as far as v can tell: an
// app that did not say may have it yet. What is settled or put off is not
// among it, so it is news again when it comes back.
func (v *inboxView) still(knew []string) []string {
	now := v.ids()
	return slices.DeleteFunc(slices.Clone(knew), func(id string) bool {
		_, found := slices.BinarySearch(now, id)
		return !found && !slices.ContainsFunc(v.Unreached, func(a quietApp) bool { return strings.HasPrefix(id, "app:"+a.App+":") })
	})
}

// tellWaiting tells people what waits for them: everybody once in the morning,
// and those with a phone connected at once what cannot wait.
func (s *Server) tellWaiting(ctx context.Context) error {
	if s.Notices == nil || s.Identity == nil {
		return nil
	}
	all, err := s.Notices.NoticeBrowsers(ctx, "")
	if err != nil {
		return err
	}
	heard, err := s.Notices.Heard(ctx)
	if err != nil {
		return err
	}
	loc, err := cell.Zone(ctx, s.Kube)
	if err != nil {
		return err
	}
	reach, err := s.adminReach(ctx)
	if err != nil {
		return err
	}
	browsers := map[string][]store.NoticeBrowser{}
	for _, b := range all {
		browsers[b.PersonID] = append(browsers[b.PersonID], b)
	}
	now := s.now().In(loc)
	var mu sync.Mutex
	var errs []error
	turns := make(chan struct{}, toldAtOnce)
	var wg sync.WaitGroup
	for i := range reach.users {
		u := &reach.users[i]
		t := teller{to: u, wants: preferencesOf(u), browsers: browsers[u.UID], heard: heard[u.UID], now: now, mail: reach.mail}
		if !t.listens() {
			continue
		}
		turns <- struct{}{}
		wg.Go(func() {
			defer func() { <-turns }()
			if err := s.tellOne(ctx, &t); err != nil {
				mu.Lock()
				defer mu.Unlock()
				errs = append(errs, fmt.Errorf("telling %s what waits: %w", u.Username, err))
			}
		})
	}
	wg.Wait()
	return errors.Join(errs...)
}

// teller is one person at one look: who they are and what may go to them now.
type teller struct {
	to       *keycloak.User
	wants    cell.Preferences
	browsers []store.NoticeBrowser
	heard    store.Heard
	// now is the moment, where the cell is.
	now  time.Time
	mail *cell.Mail
}

// briefed tells whether somebody's own assistant mails them on working days
// what waits (E-503): a second mail in the morning would say the same. One
// that is paused, signed out or used up its month says nothing, so for its
// person ours comes.
func (s *Server) briefed(ctx context.Context, username string) (bool, error) {
	a, err := s.assistantOf(ctx, username)
	if err != nil || a == nil || a.Status.Phase != cellv1.PhaseReady {
		return false, err
	}
	v, err := s.myAssistantView(ctx, username)
	return err == nil && v.State == "running" && !v.Reached, err
}

// listens tells whether anything may go to them now: a person who came by once
// and is not in their quiet hours, in the morning or with a phone that takes
// what is urgent.
func (t *teller) listens() bool {
	u := t.to
	if !u.Active || u.Removed != nil || u.Machine || u.Support != nil || u.LastLogin == nil && u.Preferences.Language == "" || t.wants.Quiet(t.now, t.now.Location()) {
		return false
	}
	return t.morning() || len(t.browsers) > 0
}

// morning tells whether the word of this day is still to be said.
func (t *teller) morning() bool {
	if t.wants.Morning == cell.MorningOff || t.heard.Morning == t.now.Format(time.DateOnly) || len(t.browsers) == 0 && (t.mail == nil || t.to.Email == "") {
		return false
	}
	from := morningOf(t.wants)
	return from <= t.now.Hour() && t.now.Hour() < from+morningFor
}

func (t *teller) weekend() bool {
	return t.now.Weekday() == time.Saturday || t.now.Weekday() == time.Sunday
}

// morningOf is the hour the morning of somebody who wants this starts.
func morningOf(wants cell.Preferences) int {
	from := morningFrom
	for range 24 {
		if !wants.QuietAt(from) {
			break
		}
		from = (from + 1) % 24
	}
	return from
}

// waitsFor tells whether the word of this morning waits for an app that did
// not say: the first look of a day often finds one that is slow, and the next
// has its answer. After half an hour it goes out without it.
func (t *teller) waitsFor(quiet []quietApp) bool {
	return t.morning() && len(quiet) > 0 && t.now.Hour() == morningOf(t.wants) && t.now.Minute() < 30
}

// says is what goes to them now, of what waits. In the morning it is all of
// it, once something is worth a word: what they have not seen, what is due
// today, and on Monday what is still there. At the weekend only what cannot
// wait or is due today is, and is said alone. At any other hour it is what
// cannot wait and is new.
func (t *teller) says(v *inboxView) []inboxItem {
	today, off := t.now.Format(time.DateOnly), t.weekend()
	worth := slices.DeleteFunc(slices.Clone(v.Items), func(it inboxItem) bool {
		fresh := !slices.Contains(t.heard.Items, it.ID)
		if !t.morning() {
			return !fresh || it.when() != 0
		}
		due := it.Due != nil && it.Due.In(t.now.Location()).Format(time.DateOnly) == today
		says := due || t.now.Weekday() == time.Monday || fresh && (!off || it.when() == 0)
		return !says
	})
	if len(worth) > 0 && t.morning() && !off {
		worth = v.Items
	}
	return pressing(worth)
}

// tellOne says to one person what is to say now, and keeps what they know.
func (s *Server) tellOne(ctx context.Context, t *teller) error {
	u := t.to
	if t.morning() && !t.weekend() {
		brief, err := s.briefed(ctx, u.Username)
		if err != nil {
			return err
		}
		if brief {
			t.mail = nil
		}
		if !t.listens() {
			return nil
		}
	}
	v, err := s.inbox(ctx, &Caller{ID: u.UID, Username: u.Username, Groups: u.Groups, Role: RoleOf(u.Groups)})
	if err != nil {
		return err
	}
	if t.waitsFor(v.Unreached) {
		return nil
	}
	says := t.says(&v)
	if len(says) > 0 {
		if err := s.tellThem(ctx, t, says); err != nil {
			return err
		}
	} else if !t.morning() {
		return nil
	}
	now := store.Heard{Items: v.still(t.heard.Items)}
	for _, it := range says {
		if !slices.Contains(now.Items, it.ID) {
			now.Items = append(now.Items, it.ID)
		}
	}
	if t.morning() {
		now.Morning = t.now.Format(time.DateOnly)
	}
	return s.Notices.SetHeard(ctx, u.UID, now)
}

// pressing is items as one names them: what cannot wait, then what is due
// soonest, then the newest.
func pressing(items []inboxItem) []inboxItem {
	out := slices.Clone(items)
	slices.SortStableFunc(out, func(a, b inboxItem) int {
		switch {
		case a.when() != b.when():
			return a.when() - b.when()
		case a.Due != nil && b.Due != nil:
			return a.Due.Compare(*b.Due)
		case a.Due != nil:
			return -1
		case b.Due != nil:
			return 1
		}
		return b.At.Compare(a.At)
	})
	return out
}

// tellThem says what waits: to their browsers, or in the morning by mail when
// none took it. Without a way to them nothing is lost: it stands on their page.
func (s *Server) tellThem(ctx context.Context, t *teller, items []inboxItem) error {
	lang := t.wants.Language
	var failed error
	if len(t.browsers) > 0 {
		k, err := s.noticeKey(ctx)
		if err != nil {
			return err
		}
		n := noticeOf(items, t.now, lang)
		n.Navigate = s.startLink(waitingPage)
		sent, err := s.toBrowsers(ctx, k, t.browsers, n, !t.morning())
		if sent {
			return nil
		}
		failed = err
	}
	if !t.morning() || t.mail == nil || t.to.Email == "" {
		return failed
	}
	if err := s.post(ctx, *t.mail, []cell.Reader{reader(*t.to)}, s.morningLetter(items, t.now)); err != nil {
		return errors.Join(failed, err)
	}
	if failed != nil { // they know by mail: said again it would come every few minutes
		s.log().Warn("no browser took the word of the morning, the mail did", "person", t.to.UID, "error", failed)
	}
	return nil
}

// said is the title of an item in a language. The platform's own has its
// words there, an app's or a person's stays theirs.
func (it *inboxItem) said(lang string) string {
	if it.Ours {
		return say.In(lang, it.Title)
	}
	return it.Title
}

// dueSoon is until when an item waits, as far as it is worth a word in the
// morning: when it is late, today or tomorrow.
type dueSoon struct {
	late, today, tomorrow bool
	// at is the hour, "" for the end of the day.
	at string
}

func dueOf(it inboxItem, now time.Time) dueSoon {
	if it.Due == nil {
		return dueSoon{}
	}
	at := it.Due.In(now.Location())
	day, today := at.Format(time.DateOnly), now.Format(time.DateOnly)
	d := dueSoon{late: at.Before(now), today: day == today, tomorrow: day == now.AddDate(0, 0, 1).Format(time.DateOnly)}
	switch h := at.Format("15:04"); h {
	case "00:00": // a day without an hour: all of it is left
		d.late = day < today
	case "23:59":
	default:
		d.at = h
	}
	return d
}

// noticeOf is what a phone shows of items: one by its name, more by how many
// and the first.
func noticeOf(items []inboxItem, now time.Time, lang string) notice {
	n := notice{Lang: lang, Tag: "waiting", Badge: strconv.Itoa(len(items))}
	first := items[0]
	if len(items) == 1 {
		n.Title, n.Body = first.said(lang), say.In(lang, waitsWhere(first, now))
		return n
	}
	n.Title, n.Body = say.In(lang, fmt.Sprintf("%d things wait for you", len(items))), first.said(lang)
	return n
}

// waitsWhere says where one thing waits, and until when.
func waitsWhere(it inboxItem, now time.Time) string {
	d := dueOf(it, now)
	switch {
	case it.AppTitle == "":
		return "This waits for you."
	case d.late:
		return fmt.Sprintf("Waits for you in %s and is overdue", it.AppTitle)
	case d.today && d.at != "":
		return fmt.Sprintf("Waits for you in %s until %s today", it.AppTitle, d.at)
	case d.today:
		return fmt.Sprintf("Waits for you in %s until this evening", it.AppTitle)
	case d.tomorrow:
		return fmt.Sprintf("Waits for you in %s until tomorrow", it.AppTitle)
	}
	return fmt.Sprintf("Waits for you in %s", it.AppTitle)
}

// morningLetter is the word by mail.
func (s *Server) morningLetter(items []inboxItem, now time.Time) cell.Letter {
	l := cell.Letter{Subject: fmt.Sprintf("%d things wait for you", len(items)), See: "See what waits", Link: s.startLink(waitingPage), Domain: s.Domain}
	switch title, app := oneLine(items[0].Title, 80), items[0].AppTitle; {
	case len(items) > 1:
	case app != "":
		l.Subject = fmt.Sprintf("Waits for you in %s: %s", app, title)
	default:
		l.Subject = "Waits for you: " + title
	}
	lines, more := []string{}, ""
	for _, it := range items[:min(len(items), noticeLines)] {
		lines = append(lines, "- "+waitsLine(it, now))
	}
	switch n := len(items) - noticeLines; {
	case n == 1:
		more = "One more thing is on your page."
	case n > 1:
		more = fmt.Sprintf("%d more things are on your page.", n)
	}
	l.Say = []string{strings.Join(lines, "\n"), more}
	l.About = "It comes once in the morning, and only when there is something new. You turn it off on your own page, under your initials."
	if at := s.phoneLink(); at != "" {
		l.About = fmt.Sprintf("It comes once in the morning, and only when there is something new. Rather on your phone? Open %s there. You turn it off on your own page, under your initials.", at)
	}
	return l
}

// waitsLine names one thing in a mail, where it waits and until when.
func waitsLine(it inboxItem, now time.Time) string {
	title, d := oneLine(it.Title, 160), dueOf(it, now)
	switch {
	case it.AppTitle == "":
		return title
	case d.late:
		return fmt.Sprintf("%s, overdue: %s", it.AppTitle, title)
	case d.today && d.at != "":
		return fmt.Sprintf("%s, until %s today: %s", it.AppTitle, d.at, title)
	case d.today:
		return fmt.Sprintf("%s, until this evening: %s", it.AppTitle, title)
	case d.tomorrow:
		return fmt.Sprintf("%s, until tomorrow: %s", it.AppTitle, title)
	}
	return it.AppTitle + ": " + title
}
