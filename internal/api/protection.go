package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// How the cell protects itself at its edge (E-541): the detection's bans
// at the ingress, route limits and the visitor check per app, limits for
// mail and for what apps send out. All of it is on by default; an admin
// loosens it, within the hosting profile's ceilings.

// protection is the cell's protection and the hosting profile's ceilings.
func (s *Server) protection(ctx context.Context) (cell.Protection, cell.Ceilings, error) {
	var cm, h *corev1.ConfigMap
	if err := sideBySide(ctx,
		func(ctx context.Context) (err error) { cm, err = s.systemConfig(ctx, cell.ProtectionConfig); return },
		func(ctx context.Context) (err error) { h, err = s.systemConfig(ctx, cell.HostingProfile); return },
	); err != nil {
		return cell.Protection{}, cell.Ceilings{}, err
	}
	var data map[string]string
	if cm != nil {
		data = cm.Data
	}
	p, err := cell.ReadProtection(data)
	if err != nil || h == nil {
		return p, cell.Ceilings{}, err
	}
	hosting, err := cell.ReadHosting(h.Data)
	return p, hosting.Ceilings, err
}

// protectionSettings are what an admin sets, as the API shows them.
type protectionSettings struct {
	Bans               bool                        `json:"bans"`
	AppSec             bool                        `json:"appSec"`
	CommunityBlocklist bool                        `json:"communityBlocklist"`
	Office             []string                    `json:"office"`
	MailHour           int                         `json:"mailHour"`
	MailDay            int                         `json:"mailDay"`
	MailHold           bool                        `json:"mailHold"`
	Bandwidth          int32                       `json:"bandwidth"`
	FanOut             int                         `json:"fanOut"`
	AIDay              int64                       `json:"aiDay"`
	Senders            map[string]cell.SenderLimit `json:"senders"`
	// Reputation are the reputation lists the cell asks, with their terms
	// in plain words (E-553); ReputationKey says whether their key is set,
	// never the key.
	Reputation    []cell.KnownList `json:"reputation"`
	ReputationKey bool             `json:"reputationKey"`
}

func settingsOf(p cell.Protection) protectionSettings {
	v := protectionSettings{Bans: p.Bans, AppSec: p.AppSec, CommunityBlocklist: p.CommunityBlocklist, Office: []string{},
		MailHour: p.MailHour, MailDay: p.MailDay, MailHold: p.MailHold, Bandwidth: p.Bandwidth, FanOut: p.FanOut, AIDay: p.AIDay,
		Senders: p.Senders}
	if v.Senders == nil {
		v.Senders = map[string]cell.SenderLimit{}
	}
	v.Reputation = []cell.KnownList{}
	for _, l := range p.Reputation {
		k := l.Known()
		k.ReputationList = l
		v.Reputation = append(v.Reputation, k)
	}
	for _, o := range p.Office {
		v.Office = append(v.Office, o.String())
	}
	return v
}

// exposed says in plain words what each protection that is off leaves
// open.
func exposed(p cell.Protection) []string {
	out := []string{}
	if !p.Bans {
		out = append(out, "Bans are off: addresses that scan the cell or guess passwords keep trying, for as long as they like.")
	}
	if p.Bans && !p.AppSec {
		out = append(out, "The web firewall is off: requests that attack known weaknesses of web apps reach the apps.")
	}
	if p.MailHour == 0 && p.MailDay == 0 {
		out = append(out, "Mail limits are off: a mailbox someone took over sends spam without bound, and the cell's address lands on blocklists.")
	}
	if !p.MailHold {
		out = append(out, "Holding a sender is off: a sender who spams goes on until a person notices.")
	}
	if p.Bandwidth == 0 {
		out = append(out, "The bandwidth cap is off: an app someone took over can flood others at the machine's full speed, and the host may disconnect the cell.")
	}
	if p.FanOut == 0 {
		out = append(out, "The fan-out rule is off: an app someone took over can scan the internet without being disconnected.")
	}
	if p.AIDay == 0 {
		out = append(out, "The daily cap on apps' model use is off: an app's AI feature abused by a script spends without bound until the month's budget.")
	}
	return out
}

// caughtFor is how many days of what the detection caught show.
const caughtFor = 14

type protectionToday struct {
	// Banned are the addresses refused now; Caught what the detection
	// caught since the UTC day began, by reason, the most first: the same
	// number as the last of Days.
	Banned  int           `json:"banned"`
	Caught  int           `json:"caught"`
	Reasons []reasonCount `json:"reasons"`
	// Days are what the detection caught on each of the last 14 UTC days,
	// today last; it keeps its alerts for 30 days, so a young cell has
	// fewer. Left out when the detection does not answer.
	Days []int `json:"days,omitempty"`
	// Refused are the requests the route limits and the flood guard
	// turned away in the last day.
	Refused *int64 `json:"refused,omitempty"`
	// Unknown says what could not be read, in plain words.
	Unknown []string `json:"unknown,omitempty" said:"platform"`
}

type reasonCount struct {
	Reason string `json:"reason" said:"platform"`
	Count  int    `json:"count"`
}

type underAttackView struct {
	App   string    `json:"app"`
	Title string    `json:"title"`
	Paths []string  `json:"paths,omitempty"`
	Since time.Time `json:"since"`
	Until time.Time `json:"until"`
	By    string    `json:"by" said:"mixed"`
	Why   string    `json:"why,omitempty" said:"platform"`
}

type limitedApp struct {
	App       string              `json:"app"`
	Title     string              `json:"title"`
	Limits    []cellv1.RouteLimit `json:"limits,omitempty"`
	Bandwidth int32               `json:"bandwidth"`
}

type protectionView struct {
	// Says is the cell's protection in a few sentences.
	Says     string             `json:"says" said:"platform"`
	Settings protectionSettings `json:"settings"`
	// Ceilings are what whoever hosts the cell allows at most; nil when
	// nobody sets any.
	Ceilings    *cell.Ceilings    `json:"ceilings,omitempty"`
	Off         []string          `json:"off" said:"platform"`
	Today       protectionToday   `json:"today"`
	UnderAttack []underAttackView `json:"underAttack"`
	Held        []heldView        `json:"held"`
	Apps        []limitedApp      `json:"apps"`
}

// getProtection is the cell's protection in plain words: what is on, what
// it caught today and why, and what waits for a person.
func (s *Server) getProtection(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, err := s.protectionView(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) protectionView(ctx context.Context) (protectionView, error) {
	var p cell.Protection
	var ceil cell.Ceilings
	var key string
	var apps cellv1.AppList
	var attacks *corev1.ConfigMap
	var held map[string]mailHold
	var alerts, active []csAlert
	var alertsErr, activeErr, refusedErr error
	var refused int64
	reads := []func(context.Context) error{
		func(ctx context.Context) (err error) { p, ceil, err = s.protection(ctx); return },
		func(ctx context.Context) (err error) { key, err = s.reputationKey(ctx); return },
		func(ctx context.Context) error { return s.Kube.List(ctx, &apps) },
		func(ctx context.Context) (err error) {
			attacks, err = s.systemConfig(ctx, cell.UnderAttackConfig)
			return
		},
		func(ctx context.Context) (err error) { held, err = s.held(ctx); return },
		func(ctx context.Context) error { refused, refusedErr = s.refusedToday(ctx); return nil },
	}
	if s.CrowdSec != nil {
		reads = append(reads,
			func(ctx context.Context) error { alerts, alertsErr = s.CrowdSec.alerts(ctx, false); return nil },
			func(ctx context.Context) error { active, activeErr = s.CrowdSec.alerts(ctx, true); return nil })
	}
	if err := sideBySide(ctx, reads...); err != nil {
		return protectionView{}, err
	}
	v := protectionView{Held: heldViews(held), Settings: settingsOf(p), Off: exposed(p), UnderAttack: []underAttackView{}, Apps: []limitedApp{},
		Today: protectionToday{Reasons: []reasonCount{}}}
	if ceil.Any() {
		v.Ceilings = &ceil
	}
	v.Settings.ReputationKey = key != ""
	now := s.now()
	for i := range apps.Items {
		a := &apps.Items[i]
		if a.Hidden() {
			continue
		}
		if attacks != nil {
			if u, ok := cell.UnderAttackOf(attacks.Data, a.Name, now); ok {
				v.UnderAttack = append(v.UnderAttack, underAttackView{App: a.Name, Title: a.Called(), Paths: u.Paths, Since: u.Since, Until: u.Until, By: u.By, Why: u.Why})
			}
		}
		if len(a.Spec.Access.Limits) > 0 || a.Spec.Needs.Bandwidth > 0 {
			v.Apps = append(v.Apps, limitedApp{App: a.Name, Title: a.Called(), Limits: a.Spec.Access.Limits, Bandwidth: a.Spec.BandwidthOf(p.Bandwidth, ceil.Bandwidth)})
		}
	}
	if s.CrowdSec == nil {
		v.Today.Unknown = append(v.Today.Unknown, "This cell runs without the detection at its edge.")
	} else if err := alertsErr; err != nil {
		v.Today.Unknown = append(v.Today.Unknown, "The detection does not answer: what it caught today is not known.")
		s.log().Warn("protection: the detection does not answer", "error", err)
	} else {
		caught, by := caughtOn(alerts, now.UTC().Truncate(24*time.Hour))
		v.Today.Caught = caught
		for reason, n := range by {
			v.Today.Reasons = append(v.Today.Reasons, reasonCount{reason, n})
		}
		slices.SortFunc(v.Today.Reasons, func(a, b reasonCount) int { return cmp.Or(b.Count-a.Count, strings.Compare(a.Reason, b.Reason)) })
		if days, err := s.CrowdSec.caughtDays(ctx, caughtFor, now, alerts); err == nil {
			v.Today.Days = days
		}
		if activeErr == nil {
			v.Today.Banned = len(bans(active))
		}
	}
	if refusedErr != nil {
		v.Today.Unknown = append(v.Today.Unknown, "The metrics do not answer: how many requests the limits turned away is not known.")
	} else {
		v.Today.Refused = &refused
	}
	v.Says = protectionSays(p, v)
	return v, nil
}

// caughtOn counts the alerts of a UTC day, and why each was one.
func caughtOn(alerts []csAlert, day time.Time) (int, map[string]int) {
	by := map[string]int{}
	for _, a := range alerts {
		if a.CreatedAt.UTC().Truncate(24 * time.Hour).Equal(day) {
			by[banReason(a.Scenario)]++
		}
	}
	return countOn(alerts, day), by
}

// refusedToday are the requests the ingress answered 429 or 413 in the
// last day.
func (s *Server) refusedToday(ctx context.Context) (int64, error) {
	res, err := s.query(ctx, "/api/v1/query", url.Values{"query": {`sum(increase_pure(traefik_router_requests_total{code=~"429|413"}[1d]))`}})
	if err != nil || len(res) == 0 {
		return 0, err
	}
	_, n, ok := cell.Sample(res[0].Value)
	if !ok {
		return 0, fmt.Errorf("no count: %v", res[0].Value)
	}
	return int64(n), nil
}

func protectionSays(p cell.Protection, v protectionView) string {
	var b strings.Builder
	if len(v.Off) == 0 {
		b.WriteString("Every protection is on. ")
	} else {
		fmt.Fprintf(&b, "%d of the cell's protections are off. ", len(v.Off))
	}
	if p.Bans {
		fmt.Fprintf(&b, "The ingress refuses %d addresses now; the detection caught %d today (UTC).", v.Today.Banned, v.Today.Caught)
		if len(v.Today.Reasons) > 0 {
			fmt.Fprintf(&b, " Most %s.", v.Today.Reasons[0].Reason)
		}
	}
	for _, u := range v.UnderAttack {
		fmt.Fprintf(&b, " %s checks its visitors until %s.", u.Title, u.Until.Format(cell.Stamp))
	}
	if len(v.Held) > 0 {
		fmt.Fprintf(&b, " Mail of %d senders is held for you to decide.", len(v.Held))
	}
	return strings.TrimSpace(b.String())
}

// protectionRequest changes some of the settings; a field left out stays.
type protectionRequest struct {
	Bans               *bool     `json:"bans,omitempty"`
	AppSec             *bool     `json:"appSec,omitempty"`
	CommunityBlocklist *bool     `json:"communityBlocklist,omitempty"`
	Office             *[]string `json:"office,omitempty"`
	MailHour           *int      `json:"mailHour,omitempty"`
	MailDay            *int      `json:"mailDay,omitempty"`
	MailHold           *bool     `json:"mailHold,omitempty"`
	Bandwidth          *int32    `json:"bandwidth,omitempty"`
	FanOut             *int      `json:"fanOut,omitempty"`
	AIDay              *int64    `json:"aiDay,omitempty"`
	// Reputation replaces the lists; ReputationKey is their key, which only
	// a person enters ("" removes it).
	Reputation    *[]cell.ReputationList `json:"reputation,omitempty"`
	ReputationKey *string                `json:"reputationKey,omitempty"`
	Reason        string                 `json:"reason,omitempty"`
}

// apply sets q's fields on p, checked as far as they go without the cell.
func (q protectionRequest) apply(p cell.Protection) (cell.Protection, error) {
	set := func(to *bool, v *bool) {
		if v != nil {
			*to = *v
		}
	}
	set(&p.Bans, q.Bans)
	set(&p.AppSec, q.AppSec)
	set(&p.CommunityBlocklist, q.CommunityBlocklist)
	set(&p.MailHold, q.MailHold)
	for _, n := range []struct {
		v     *int
		to    *int
		field string
		what  string
	}{{q.MailHour, &p.MailHour, "mailHour", "The limit of mails an hour"}, {q.MailDay, &p.MailDay, "mailDay", "The limit of mails a day"}, {q.FanOut, &p.FanOut, "fanOut", "The limit of servers a minute"}} {
		if n.v == nil {
			continue
		}
		if *n.v < 0 || *n.v > 10_000_000 {
			return p, protectionRefused("protection-number", n.what+" is a number from 0 (off) up", fmt.Sprintf("%d is out of range.", *n.v), n.field)
		}
		*n.to = *n.v
	}
	if q.Bandwidth != nil {
		if *q.Bandwidth < 0 || *q.Bandwidth > 10000 {
			return p, protectionRefused("protection-number", "The limit of an app's traffic goes from 0 (off) to 10000 Mbit/s", fmt.Sprintf("%d Mbit/s is out of range.", *q.Bandwidth), "bandwidth")
		}
		p.Bandwidth = *q.Bandwidth
	}
	if q.AIDay != nil {
		if *q.AIDay < 0 {
			return p, protectionRefused("protection-number", "What an app's AI may use a day is a number of tokens from 0 (off) up", fmt.Sprintf("%d tokens is out of range.", *q.AIDay), "aiDay")
		}
		p.AIDay = *q.AIDay
	}
	if q.Office != nil {
		p.Office = nil
		for _, o := range *q.Office {
			pre, err := cell.OfficeRange(strings.TrimSpace(o))
			if err != nil {
				return p, unfitAs("protection-office", err)
			}
			p.Office = append(p.Office, pre)
		}
		if len(p.Office) > 32 {
			return p, protectionRefused("protection-office", "At most 32 office addresses", "Name the office's ranges instead of each address.", "")
		}
	}
	if q.Reputation != nil {
		lists, err := cell.CheckReputation(*q.Reputation)
		if err != nil {
			return p, unfitAs("protection-reputation", err)
		}
		p.Reputation = lists
	}
	if q.ReputationKey != nil && *q.ReputationKey != "" {
		if err := cell.CheckReputationKey(*q.ReputationKey); err != nil {
			return p, unfitAs("protection-reputation-key", err)
		}
	}
	return p, nil
}

// keyed are the names of the lists that take the key.
func keyed(lists []cell.ReputationList) []string {
	var out []string
	for _, l := range lists {
		if l.Keyed {
			out = append(out, l.Known().Name)
		}
	}
	return out
}

func protectionRefused(code, msg, detail, raw string) *Error {
	return &Error{Status: http.StatusBadRequest, Code: code, Msg: msg, Detail: detail, Raw: raw, Next: []Step{{Text: "Correct it and set it again.", Operation: "setProtection"}}}
}

// proposeProtection checks an agent's proposal of the settings.
func proposeProtection(body []byte) (any, []string, error) {
	var q protectionRequest
	if err := strictJSON(body, &q); err != nil {
		return nil, nil, err
	}
	p, err := q.apply(cell.Protection{})
	if err != nil || q.Reputation == nil {
		return q, nil, err
	}
	// The person enters a keyed list's key as they approve; one already
	// set stays when they enter none.
	*q.Reputation = p.Reputation
	if len(keyed(p.Reputation)) > 0 {
		return q, []string{"reputationKey"}, nil
	}
	return q, nil, nil
}

// setProtection changes how the cell protects itself. Loosening is the
// admin's to decide; the answer says what it exposes. On a hosted cell a
// protection with a ceiling stays on and at most at the ceiling.
func (s *Server) setProtection(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var q protectionRequest
	if err := readJSON(r, &q); err != nil {
		return err
	}
	ctx := r.Context()
	was, ceil, err := s.protection(ctx)
	if err != nil {
		return err
	}
	p, err := q.apply(was)
	if err != nil {
		return err
	}
	if over := ceil.Within(p); over != "" {
		return &Error{Status: http.StatusConflict, Code: "protection-ceiling", Msg: "Whoever hosts the cell does not allow that",
			Detail: strings.ToUpper(over[:1]) + over[1:] + ". One cell that floods or spams gets the addresses every cell of its host shares blocked.",
			Next:   []Step{{Text: "Stay within the host's limits.", Operation: "setProtection"}, {Text: "Give a sender a higher limit of its own, up to the host's.", Operation: "setSenderLimit"}}}
	}
	key, err := s.reputationKey(ctx)
	if err != nil {
		return err
	}
	newKey := key
	if q.ReputationKey != nil {
		newKey = *q.ReputationKey
	}
	names := keyed(p.Reputation)
	if len(names) == 0 {
		// No list takes it any more: it goes.
		newKey = ""
	}
	// The key goes only to the lists it was entered for: a list that newly
	// takes it needs it entered again, so a proposal cannot send the stored
	// key to a zone of someone else's.
	if added := slices.DeleteFunc(slices.Clone(names), func(n string) bool { return slices.Contains(keyed(was.Reputation), n) }); len(added) > 0 && (q.ReputationKey == nil || *q.ReputationKey == "") {
		newKey = ""
	}
	if len(names) > 0 && newKey == "" {
		return &Error{Status: http.StatusBadRequest, Code: "protection-reputation-key", Msg: "Enter the list's key",
			Detail: cell.AndList(names) + " take the key of your account with the list in every query. Enter it with every change that adds such a list: the cell sends it only to the lists it was entered for.",
			Next:   []Step{{Text: "Set the lists again together with the key your account with the list shows.", Operation: "setProtection"}, {Text: "Or choose a list that takes no key.", Operation: "setProtection"}}}
	}
	if newKey != key {
		var v []byte
		if newKey != "" {
			v = []byte(newKey)
		}
		if err := s.upsertSecret(ctx, cell.SystemNamespace, cell.ReputationKey, map[string][]byte{"key": v}); err != nil {
			return fmt.Errorf("the reputation lists' key: %w", err)
		}
	}
	if err := s.writeProtection(ctx, p); err != nil {
		return err
	}
	if p.CommunityBlocklist != was.CommunityBlocklist {
		if err := s.restartDetection(ctx); err != nil {
			return err
		}
	}
	var changed []string
	for k, v := range p.Data() {
		if was.Data()[k] != v {
			changed = append(changed, k+" "+cmp.Or(v, "none"))
		}
	}
	switch newKey {
	case key:
	case "":
		changed = append(changed, "reputation key removed")
	default:
		changed = append(changed, "reputation key set")
	}
	slices.Sort(changed)
	detail := strings.Join(append(changed, q.Reason), "; ")
	// What is newly left open goes to the admins (security mail).
	if opened := slices.DeleteFunc(exposed(p), func(e string) bool { return slices.Contains(exposed(was), e) }); len(opened) > 0 {
		detail += "; now open: " + strings.Join(opened, " ")
	}
	actionDetail(ctx, detail)
	v, err := s.protectionView(ctx)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// reputationKey is the reputation lists' key, "" while none is set.
func (s *Server) reputationKey(ctx context.Context) (string, error) {
	var sec corev1.Secret
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ReputationKey}, &sec)
	if apierrors.IsNotFound(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("the reputation lists' key (secret %s): %w", cell.ReputationKey, err)
	}
	return string(sec.Data["key"]), nil
}

// Reputation are the reputation lists the mail server asks and their key
// (E-553).
func (s *Server) Reputation(ctx context.Context) ([]cell.ReputationList, string, error) {
	p, _, err := s.protection(ctx)
	if err != nil {
		return nil, "", err
	}
	key, err := s.reputationKey(ctx)
	return p.Reputation, key, err
}

// OfficeNets are the company's own addresses, which the mail server always
// lets in (E-952).
func (s *Server) OfficeNets(ctx context.Context) ([]netip.Prefix, error) {
	p, _, err := s.protection(ctx)
	return p.Office, err
}

func (s *Server) writeProtection(ctx context.Context, p cell.Protection) error {
	data := map[string]any{}
	for k, v := range p.Data() {
		data[k] = v
	}
	return s.patchConfig(ctx, cell.ProtectionConfig, data)
}

// restartDetection starts the detection again, which takes the community
// list on or off at its start.
func (s *Server) restartDetection(ctx context.Context) error {
	patch := fmt.Sprintf(`{"spec":{"template":{"metadata":{"annotations":{"cell.internal/restarted":%q}}}}}`, s.now().UTC().Format(time.RFC3339))
	d := &unstructured.Unstructured{}
	d.SetAPIVersion("apps/v1")
	d.SetKind("Deployment")
	d.SetNamespace(cell.SystemNamespace)
	d.SetName("cell-crowdsec")
	return client.IgnoreNotFound(s.Kube.Patch(ctx, d, client.RawPatch(types.MergePatchType, []byte(patch))))
}

// setUnderAttack switches an app's visitor check on or off: every browser,
// and every crawler that poses as one, solves a small sum once, invisibly,
// before it reaches the app (E-541). Agents switch it
// themselves in a flood and off when it ends; it ends by itself.
func (s *Server) setUnderAttack(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	app, err := s.app(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	var q struct {
		On      bool     `json:"on"`
		Paths   []string `json:"paths,omitempty"`
		Minutes int      `json:"minutes,omitempty"`
		Reason  string   `json:"reason,omitempty"`
	}
	if err := readJSON(r, &q); err != nil {
		return err
	}
	title := titleOf(app)
	if app.Unaddressed() || app.Block() || app.Spec.Access.Subdomain == "" {
		return &Error{Status: http.StatusConflict, Code: "attack-no-web", Msg: title + " has no web address",
			Detail: "Only visitors of a web address can be checked."}
	}
	if !q.On {
		if err := s.patchConfig(ctx, cell.UnderAttackConfig, map[string]any{app.Name: nil}); err != nil {
			return err
		}
		actionDetail(ctx, "visitor check off: "+q.Reason)
		writeJSON(w, http.StatusOK, map[string]any{"app": app.Name, "on": false, "says": title + " lets every visitor in again without a check."})
		return nil
	}
	minutes := cmp.Or(q.Minutes, 60)
	if minutes < 1 || minutes > 7*24*60 {
		return &Error{Status: http.StatusBadRequest, Code: "attack-minutes", Msg: "The check lasts from a minute to a week",
			Detail: fmt.Sprintf("%d minutes is out of range; it ends by itself and can be switched on again.", minutes)}
	}
	for _, p := range q.Paths {
		if !routePath.MatchString(p) {
			return &Error{Status: http.StatusBadRequest, Code: "attack-path", Msg: "That is no path of the app",
				Detail: fmt.Sprintf("%q: a path starts with / and holds letters, digits and . _ ~ %% / - only.", p)}
		}
	}
	if len(q.Paths) > 8 {
		return &Error{Status: http.StatusBadRequest, Code: "attack-path", Msg: "At most 8 paths", Detail: "Check the whole app instead: leave paths out."}
	}
	now := s.now().UTC()
	u := cell.UnderAttack{Paths: q.Paths, Since: now, Until: now.Add(time.Duration(minutes) * time.Minute), By: c.Username, Why: q.Reason}
	if cm, err := s.systemConfig(ctx, cell.UnderAttackConfig); err == nil && cm != nil {
		if was, ok := cell.UnderAttackOf(cm.Data, app.Name, now); ok {
			u.Since = was.Since
		}
	}
	if err := s.writeUnderAttack(ctx, app.Name, u); err != nil {
		return err
	}
	where := "every page"
	if len(q.Paths) > 0 {
		where = strings.Join(q.Paths, ", ")
	}
	actionDetail(ctx, fmt.Sprintf("visitor check on %s until %s: %s", where, u.Until.Format(cell.Stamp), q.Reason))
	writeJSON(w, http.StatusOK, map[string]any{"app": app.Name, "on": true, "paths": q.Paths, "until": u.Until,
		"says": fmt.Sprintf("%s checks its visitors on %s until %s: every browser, and every crawler that poses as one, solves a small sum once, invisibly, before it gets in; most crawler storms stop there, and programs that do not pose as a browser pass as before. It takes about half a minute to start.", title, where, u.Until.Format(cell.Stamp))})
	return nil
}

func (s *Server) writeUnderAttack(ctx context.Context, app string, u cell.UnderAttack) error {
	b, err := json.Marshal(u)
	if err != nil {
		return err
	}
	return s.patchConfig(ctx, cell.UnderAttackConfig, map[string]any{app: string(b)})
}

// routePath is a path a route limit or check names, as the App's schema
// takes it.
var routePath = regexp.MustCompile(`^/[A-Za-z0-9._~%/-]{0,199}$`)

// setRouteLimits sets how often and how much one visitor may call paths
// of an app, such as "transcription: 10 a minute, 100 a day, recordings up
// to 60 seconds" (E-541). It is a change like any other: an agent's that
// only tightens applies itself, anything looser waits for an admin.
func (s *Server) setRouteLimits(w http.ResponseWriter, r *http.Request, c *Caller) error {
	app, err := s.app(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	var q struct {
		Limits []cellv1.RouteLimit `json:"limits"`
		Reason string              `json:"reason"`
	}
	if err := readJSON(r, &q); err != nil {
		return err
	}
	title := titleOf(app)
	if app.Block() || app.Spec.Access.Subdomain == "" {
		return &Error{Status: http.StatusConflict, Code: "limits-no-web", Msg: title + " has no web address",
			Detail: "Limits hold for visitors of a web address; the apps that use it reach it inside the cell."}
	}
	seen := map[string]bool{}
	for _, l := range q.Limits {
		switch {
		case !routePath.MatchString(l.Path):
			return &Error{Status: http.StatusBadRequest, Code: "limits-path", Msg: "That is no path of the app",
				Detail: fmt.Sprintf("%q: a path starts with / and holds letters, digits and . _ ~ %% / - only.", l.Path)}
		case seen[l.Path]:
			return &Error{Status: http.StatusBadRequest, Code: "limits-path", Msg: "A path has one limit", Detail: l.Path + " is named twice."}
		case l.MaxBody != nil && l.MaxBody.Sign() <= 0:
			return &Error{Status: http.StatusBadRequest, Code: "limits-body", Msg: "The largest upload is more than 0",
				Detail: l.Path + ": give a size such as 2 MB, or leave it out for no limit.", Raw: "maxBody"}
		case l.PerMinute == 0 && l.PerDay == 0 && l.MaxBody == nil:
			return &Error{Status: http.StatusBadRequest, Code: "limits-empty", Msg: "This limit has no number yet", Detail: "Say for " + l.Path + " how many requests a minute or a day one visitor may make, or how large an upload may be.", Raw: "perMinute, perDay or maxBody"}
		}
		seen[l.Path] = true
	}
	risk := "low"
	if !cellv1.LimitsHold(app.Spec.Access.Limits, q.Limits) {
		risk = "high"
	}
	var limits any = q.Limits
	if len(q.Limits) == 0 {
		limits = nil
	}
	patch, err := json.Marshal(map[string]any{"access": map[string]any{"limits": limits}})
	if err != nil {
		return err
	}
	reason := "limit what one visitor does on " + title
	return s.update(w, r, c, app, updateRequest{Patch: patch, Reason: cmp.Or(q.Reason, reason), risk: risk, pinned: true})
}

// setAppBandwidth sets what an app sends out at most; 0 takes the cell's.
func (s *Server) setAppBandwidth(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	app, err := s.app(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	var q struct {
		Mbit   int32  `json:"mbit"`
		Reason string `json:"reason"`
	}
	if err := readJSON(r, &q); err != nil {
		return err
	}
	p, ceil, err := s.protection(ctx)
	if err != nil {
		return err
	}
	if q.Mbit < 0 || q.Mbit > 10000 || ceil.Bandwidth > 0 && q.Mbit > ceil.Bandwidth {
		most := int32(10000)
		if ceil.Bandwidth > 0 {
			most = ceil.Bandwidth
		}
		return &Error{Status: http.StatusBadRequest, Code: "bandwidth-range", Msg: fmt.Sprintf("An app sends at most %d Mbit/s", most),
			Detail: fmt.Sprintf("%d Mbit/s is out of range; 0 takes the cell's own, %d Mbit/s.", q.Mbit, p.Bandwidth)}
	}
	var mbit any = q.Mbit
	if q.Mbit == 0 {
		mbit = nil
	}
	patch, err := json.Marshal(map[string]any{"needs": map[string]any{"bandwidth": mbit}})
	if err != nil {
		return err
	}
	now := app.Spec.BandwidthOf(p.Bandwidth, ceil.Bandwidth)
	next := app.Spec
	next.Needs.Bandwidth = q.Mbit
	risk := "high"
	if after := next.BandwidthOf(p.Bandwidth, ceil.Bandwidth); after > 0 && (now == 0 || after <= now) {
		risk = "low"
	}
	reason := fmt.Sprintf("let %s send at most %d Mbit/s", titleOf(app), next.BandwidthOf(p.Bandwidth, ceil.Bandwidth))
	return s.update(w, r, c, app, updateRequest{Patch: patch, Reason: cmp.Or(q.Reason, reason), risk: risk, pinned: true})
}

// refusedPages are what a visitor reads whom a route limit turned away.
var refusedPages = map[int]struct{ title, text string }{
	http.StatusTooManyRequests:       {"Too many requests", "You sent more requests than this page takes from one visitor in a while. Wait a minute and try again."},
	http.StatusRequestEntityTooLarge: {"Too large", "What you sent is larger than this page takes. Send a smaller file or a shorter recording."},
}

// getRefused is the page the ingress shows a visitor a route limit turned
// away (429, 413), in plain words; a program that asks for JSON gets the
// usual failure.
func (s *Server) getRefused(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	status, _ := strconv.Atoi(r.PathValue("status"))
	page, ok := refusedPages[status]
	if !ok {
		return errorf(http.StatusNotFound, "This page does not exist | %q was moved, or the link is old. | Look for it in the guide.", r.PathValue("status"))
	}
	if status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "60")
	}
	if strings.Contains(r.Header.Get("Accept"), "application/json") || !strings.Contains(r.Header.Get("Accept"), "text/html") {
		return &Error{Status: status, Code: strings.ToLower(strings.ReplaceAll(page.title, " ", "-")), Msg: page.title, Detail: page.text}
	}
	return stopped{Title: page.title, Text: []string{page.text}}.answer(w, r, status)
}

// protectionKeeper keeps the edge as the settings say: whom the ingress never
// bans, the mail server's limits and holds, the end of visitor checks, the
// flood rule and the mail guard. What asks more comes every fifth pass.
func (s *Server) protectionKeeper() func(context.Context) error {
	g, passes := &guard{}, 0
	return func(ctx context.Context) error {
		passes++
		return s.keepProtection(ctx, g, passes%5 == 1)
	}
}

func (s *Server) keepProtection(ctx context.Context, g *guard, slow bool) error {
	p, _, err := s.protection(ctx)
	if err != nil {
		return err
	}
	var errs []error
	if err := s.keepEdge(ctx, p, g); err != nil {
		errs = append(errs, fmt.Errorf("the ingress's trusted addresses: %w", err))
	}
	if err := s.endAttacks(ctx); err != nil {
		errs = append(errs, fmt.Errorf("ending visitor checks: %w", err))
	}
	if err := s.floodRule(ctx); err != nil {
		errs = append(errs, fmt.Errorf("the flood rule: %w", err))
	}
	if s.CrowdSec != nil {
		// Counted here, so nobody who opens the page waits for it.
		if _, err := s.CrowdSec.caughtDays(ctx, caughtFor, s.now(), nil); err != nil {
			errs = append(errs, fmt.Errorf("what the detection caught: %w", err))
		}
	}
	if err := s.guardMail(ctx, p, g); err != nil {
		errs = append(errs, fmt.Errorf("the mail guard: %w", err))
	}
	if slow {
		if err := s.aiCap(ctx, p); err != nil {
			errs = append(errs, fmt.Errorf("the apps' model cap: %w", err))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("%v", errs)
	}
	return nil
}

// clusterNets are the cell's own pods, which reach apps through the
// ingress too.
var clusterNets = []string{"10.42.0.0/16", "fd42::/56"}

// maxTrusted bounds the addresses the ingress trusts from sign-ins.
const maxTrusted = 500

// keepEdge sets the ingress's bouncer: on or off, the web firewall, and
// the addresses it never refuses: the cell's machines and pods, the
// office, and every address someone signed in from in the last day.
func (s *Server) keepEdge(ctx context.Context, p cell.Protection, g *guard) error {
	trusted := slices.Clone(clusterNets)
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes); err != nil {
		return err
	}
	for _, n := range nodes.Items {
		for _, a := range n.Status.Addresses {
			if ip, err := netip.ParseAddr(a.Address); err == nil {
				trusted = append(trusted, netip.PrefixFrom(ip, ip.BitLen()).String())
			}
		}
	}
	for _, o := range p.Office {
		trusted = append(trusted, o.String())
	}
	if s.Identity != nil {
		var apps cellv1.AppList
		if err := s.Kube.List(ctx, &apps); err != nil {
			return err
		}
		clients := []string{keycloak.ConsoleClient, keycloak.StartClient}
		for _, a := range apps.Items {
			if !a.Hidden() {
				clients = append(clients, a.Name)
			}
		}
		ins, err := s.Identity.SignIns(ctx, clients, s.now().Add(-24*time.Hour))
		if err != nil {
			// The last known addresses stay trusted while the identity
			// does not answer.
			s.log().Warn("protection: sign-ins not read", "error", err)
			trusted = append(trusted, g.signedIn...)
		} else {
			g.signedIn = signedInRanges(ins)
			trusted = append(trusted, g.signedIn...)
		}
	}
	slices.Sort(trusted)
	trusted = slices.Compact(trusted)
	if p.Bans == g.on && p.AppSec == g.appSec && slices.Equal(trusted, g.trusted) {
		return nil
	}
	patch, err := json.Marshal(map[string]any{"spec": map[string]any{"plugin": map[string]any{"bouncer": map[string]any{
		"enabled": p.Bans, "crowdsecAppsecEnabled": p.Bans && p.AppSec, "clientTrustedIps": trusted}}}})
	if err != nil {
		return err
	}
	m := &unstructured.Unstructured{}
	m.SetAPIVersion("traefik.io/v1alpha1")
	m.SetKind("Middleware")
	m.SetNamespace("kube-system")
	m.SetName("cell-crowdsec")
	if err := s.Kube.Patch(ctx, m, client.RawPatch(types.MergePatchType, patch)); apierrors.IsNotFound(err) {
		return nil // a cell without the bouncer; one made later is set at the next pass
	} else if err != nil {
		return err
	}
	g.on, g.appSec, g.trusted = p.Bans, p.AppSec, trusted
	return nil
}

// signedInRanges are the addresses of the sign-ins that went through, an
// IPv6 one as its /64 (a device changes its address within it), at most
// maxTrusted, the latest first.
func signedInRanges(ins []keycloak.SignIn) []string {
	slices.SortFunc(ins, func(a, b keycloak.SignIn) int { return b.At.Compare(a.At) })
	var out []string
	for _, in := range ins {
		ip, err := netip.ParseAddr(in.Address)
		if in.Failed || err != nil || ip.IsPrivate() || ip.IsLoopback() {
			continue
		}
		bits := 32
		if ip.Unmap().Is6() {
			bits = 64
		}
		pre, _ := ip.Unmap().Prefix(bits)
		if r := pre.String(); !slices.Contains(out, r) {
			out = append(out, r)
		}
		if len(out) == maxTrusted {
			break
		}
	}
	return out
}

// endAttacks drops the visitor checks whose time is over, so the operator
// takes their check away.
func (s *Server) endAttacks(ctx context.Context) error {
	cm, err := s.systemConfig(ctx, cell.UnderAttackConfig)
	if err != nil || cm == nil {
		return err
	}
	over := map[string]any{}
	for app := range cm.Data {
		if _, ok := cell.UnderAttackOf(cm.Data, app, s.now()); !ok {
			over[app] = nil
		}
	}
	if len(over) == 0 {
		return nil
	}
	return s.patchConfig(ctx, cell.UnderAttackConfig, over)
}

// The flood rule: an app gets more than floodFloor requests a second over
// five minutes and floodTimes its usual rate of the last day.
const (
	floodFloor = 50.0
	floodTimes = 10.0
	floodHold  = time.Hour
)

// floodRule switches an app's visitor check on for floodHold in a flood,
// and keeps it on while the flood lasts; it ends by itself after.
func (s *Server) floodRule(ctx context.Context) error {
	routers, err := s.routers(ctx)
	if err != nil || len(routers) == 0 {
		return err
	}
	rates := func(window string) (map[string]float64, error) {
		res, err := s.query(ctx, "/api/v1/query", url.Values{"query": {"sum by (router) (rate(traefik_router_requests_total[" + window + "]))"}})
		if err != nil {
			return nil, err
		}
		out := map[string]float64{}
		for _, r := range res {
			if _, v, ok := cell.Sample(r.Value); ok {
				out[r.Metric["router"]] = v
			}
		}
		return out, nil
	}
	now, err := rates("5m")
	if err != nil {
		return err
	}
	day, err := rates("1d")
	if err != nil {
		return err
	}
	attacks, err := s.systemConfig(ctx, cell.UnderAttackConfig)
	if err != nil {
		return err
	}
	at := s.now().UTC()
	for _, app := range slices.Sorted(maps.Keys(routers)) {
		var rate, usual float64
		for _, rt := range routers[app] {
			rate += now[rt]
			usual += day[rt]
		}
		if rate < floodFloor || rate < floodTimes*usual {
			continue
		}
		var was cell.UnderAttack
		on := false
		if attacks != nil {
			was, on = cell.UnderAttackOf(attacks.Data, app, at)
		}
		// A person's or an agent's check stays theirs.
		if on && was.By != cell.FloodRule {
			continue
		}
		u := cell.UnderAttack{Since: at, Until: at.Add(floodHold), By: cell.FloodRule,
			Why: fmt.Sprintf("%.0f requests a second over five minutes, %.0f times its usual rate", rate, rate/max(usual, 0.01))}
		if on {
			u.Since = was.Since
		}
		if err := s.writeUnderAttack(ctx, app, u); err != nil {
			return err
		}
		if !on && s.Actions != nil {
			_, err := s.Actions.RecordAction(ctx, store.Action{Key: fmt.Sprintf("flood/%s/%d", app, at.Unix()), ActorKind: store.ByOperator,
				Actor: cell.FloodRule, Action: "setUnderAttack", Targets: []string{"app/" + app}, Detail: "visitor check on: " + u.Why,
				Outcome: store.Succeeded, StartedAt: at, EndedAt: &at})
			if err != nil {
				return err
			}
			s.log().Warn("flood: visitor check on", "app", app, "rate", rate, "usual", usual)
		}
	}
	return nil
}

// protectionDone says what an approved proposal of the protection did,
// from the answer's own words.
func protectionDone(_ context.Context, _ *Server, answer []byte) (string, error) {
	var v struct {
		Says string `json:"says"`
	}
	if err := json.Unmarshal(answer, &v); err != nil {
		return "", fmt.Errorf("reading the answer: %w", err)
	}
	return cmp.Or(v.Says, "the cell's protection is set"), nil
}

// aiCapNear is the share of its day's tokens from which an app's use of
// models is looked at.
const aiCapNear = 0.9

// An app that used aiUnusual times its usual day is looked at too, from
// aiUnusualMin tokens on: below, looking costs more than the use (E-589).
const (
	aiUnusual    = 3
	aiUnusualMin = 200_000
)

// aiCap opens an agent's task, once a day per app, for each app that
// spent most of its day's tokens on models (E-541): the gateway answers 429
// at the cap, and the agent finds which route draws it and proposes a
// tighter limit for it. So it does for an app that uses far more than on
// its usual day (E-589), before anyone has to notice.
func (s *Server) aiCap(ctx context.Context, p cell.Protection) error {
	if s.Usage == nil {
		return nil
	}
	now := s.now().UTC()
	spent, err := s.appTokens(ctx, now.Add(-24*time.Hour))
	if err != nil {
		return err
	}
	week, err := s.appTokens(ctx, now.Add(-8*24*time.Hour))
	if err != nil {
		return err
	}
	for _, app := range slices.Sorted(maps.Keys(spent)) {
		usual := float64(week[app]-spent[app]) / 7
		var cause string
		switch {
		case p.AIDay > 0 && float64(spent[app]) >= aiCapNear*float64(p.AIDay):
			cause = fmt.Sprintf("the app spent %d of its %d tokens a day on models; at the cap the model gateway answers 429 and its AI features stop until the day is over.", spent[app], p.AIDay)
		case usual >= minUsualDay && spent[app] >= aiUnusualMin && float64(spent[app]) >= aiUnusual*usual:
			cause = fmt.Sprintf("the app spent %d tokens on models in the last 24 hours, %.0f times its usual day of %.0f.", spent[app], float64(spent[app])/usual, usual)
		default:
			continue
		}
		task := &cellv1.Task{ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("%s-ai-cap-%s", app, now.Format("20060102"))},
			Spec: cellv1.TaskSpec{Kind: "diagnose", App: app, Requester: cellv1.Requester{Kind: "Operator", Name: "cell-api"},
				Input: "Cause: " + cause + "\n\n" +
					"Find what draws it: the app's routes and their requests in appUsage and the ingress's callers, its log. If one route serves visitors who call it far more than people would (a script, a crawler), propose a tighter limit for that route with setRouteLimits (per visitor a minute and a day, and the largest upload). If the use is real and the cap too low, say so: an admin raises aiDay with setProtection."}}
		metav1.SetMetaDataAnnotation(&task.ObjectMeta, cellv1.AnnotationAssistant, "false")
		if err := s.Kube.Create(ctx, task); client.IgnoreAlreadyExists(err) != nil {
			return err
		}
	}
	return nil
}

// appTokens is the tokens each app used of the models since a time.
func (s *Server) appTokens(ctx context.Context, since time.Time) (map[string]int64, error) {
	rows, err := s.Usage.GatewaySpent(ctx, since)
	if err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, u := range rows {
		if app, ok := strings.CutPrefix(u.Account, cell.AppAccountPrefix); ok {
			out[app] += u.Input + u.Output
		}
	}
	return out, nil
}
