package api

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	"k8s.io/apimachinery/pkg/util/validation"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// One more machine from the cell's host (E-660). The cell always asks and
// the host only answers, so the host holds no access to the cell: an admin
// asks for a booking and gets the host's page for it; once somebody bought
// there, the cell sees the machine at its next look, hands out a join key
// for it, and says when it joined and when it left. The calls are in
// docs/installation.md, "Let a cell book machines"; any host may answer them.
//
// Within a budget somebody set at the host once, the cell books by itself when
// it runs short (E-661). The host holds the budget, since it is what a company
// agreed to pay; the cell can end it and never raise it.

const (
	// Prefixes of the keys in BookingsConfig.
	askedKey, machineKey = "asked.", "machine."
	// hostKey says how the last look at the host went.
	hostKey = "host"
	// budgetKey holds the budget as the host said it last, ownKey how far the
	// cell is with booking a machine by itself.
	budgetKey, ownKey = "budget", "own"
	// portsKey holds the ports of apps the host was told (E-720).
	portsKey = "ports"
	// askedKept is how long a booking nobody bought is remembered.
	askedKept = 7 * 24 * time.Hour
	// lookRarely is how often the cell looks while no machine is on its way,
	// for the host's price and what the plan holds; else at every pass.
	lookRarely = time.Hour
	// keyRest is what a key must still last for a machine to join with it.
	keyRest = 20 * time.Minute
	// judgeEvery is how often the cell looks whether it runs short, shortFor
	// how long it must before it books: a rollout or a nightly job passes.
	judgeEvery = 5 * time.Minute
	shortFor   = time.Hour
	// overRetry is how long a machine beyond the budget is not asked for again.
	overRetry = 6 * time.Hour
)

// How the host says a machine is.
const (
	hostBooked   = "booked"   // bought; waits for the cell's join key
	hostStarting = "starting" // the host has the key and sets it up
	hostFailed   = "failed"
	hostEnded    = "ended" // nobody pays for it any more
)

// booking is an admin's ask, and where the host sells the machine.
type booking struct {
	ID      string    `json:"id"`
	URL     string    `json:"url"`
	Expires time.Time `json:"expiresAt"`
	By      string    `json:"by"`
	// Machine is what the host recommends for what the cell needs.
	Machine *hostMachine `json:"machine,omitempty"`
	// Why the cell needs it, in the cell's words; empty while it has room.
	Why string `json:"why,omitempty"`
	// Itself: the cell booked it within its budget, and nobody has to buy it.
	Itself bool `json:"itself,omitempty"`
	// Budget: the page sets the budget; no machine comes of it.
	Budget bool `json:"budget,omitempty"`
}

// hostBudget is how much the machines booked beside the first may cost a month,
// all together, and how much they do.
type hostBudget struct {
	Limit    float64 `json:"limit"`
	Used     float64 `json:"used"`
	Currency string  `json:"currency"`
}

// ownBooking is how far the cell is with booking a machine by itself.
type ownBooking struct {
	// Short is since when it runs short.
	Short time.Time `json:"short,omitzero"`
	// Request names the order it is about to place, written before it asks:
	// the host answers the same request with the same machine.
	Request string `json:"request,omitempty"`
	// Over is when the host said that the machine is beyond the budget, and
	// Limit which budget that was.
	Over  time.Time `json:"over,omitzero"`
	Limit float64   `json:"limit,omitempty"`
}

// hostMachine is a machine as the host sells it.
type hostMachine struct {
	Memory   int64   `json:"memory"` // bytes
	CPU      int64   `json:"cpu"`
	Disk     int64   `json:"disk"`  // bytes
	Price    float64 `json:"price"` // a month
	Currency string  `json:"currency"`
}

// booked is a bought machine: what the host says of it, then what the cell
// knows itself.
type booked struct {
	ID      string `json:"id"`
	Booking string `json:"booking"`
	// Name is the machine's host name, and so its Node's.
	Name  string `json:"name"`
	State string `json:"state"`
	// Problem is the host's sentence on what holds it up.
	Problem string `json:"problem,omitempty"`
	hostMachine

	// By is who asked for it; Itself: the cell did, and Why.
	By     string `json:"by,omitempty"`
	Itself bool   `json:"itself,omitempty"`
	Why    string `json:"why,omitempty"`
	// Since is when it was first seen.
	Since time.Time `json:"since,omitzero"`
	// KeyAt and KeyUntil are when it got its join key and until when that works.
	KeyAt    time.Time `json:"keyAt,omitzero"`
	KeyUntil time.Time `json:"keyUntil,omitzero"`
	// Stage is how far it is here: joined, leaving or left. Told is the last
	// one the host heard, joining before all of them.
	Stage string `json:"stage,omitempty"`
	Told  string `json:"told,omitempty"`
}

const stageJoining, stageJoined, stageLeaving, stageLeft = "joining", "joined", "leaving", "left"

type hostContact struct {
	// Error is why the last look failed, Since since when they do.
	Error string    `json:"error,omitempty"`
	Since time.Time `json:"since,omitzero"`
}

// bookings is what BookingsConfig holds.
type bookings struct {
	asked    map[string]booking
	machines map[string]booked
	host     hostContact
	budget   *hostBudget
	own      ownBooking
	ports    *hostPorts
}

// bookingsKey is what each key of BookingsConfig holds: one of these.
type bookingsKey struct {
	Asked   *booking     `json:"asked,omitempty"`
	Machine *booked      `json:"machine,omitempty"`
	Host    *hostContact `json:"host,omitempty"`
	Budget  *hostBudget  `json:"budget,omitempty"`
	Own     *ownBooking  `json:"own,omitempty"`
	Ports   *hostPorts   `json:"ports,omitempty"`
}

func (k bookingsKey) String() string {
	raw, _ := json.Marshal(k) // plain structs never fail
	return string(raw)
}

func readBookings(data map[string]string) (*bookings, error) {
	b := &bookings{asked: map[string]booking{}, machines: map[string]booked{}}
	for k, raw := range data {
		var v bookingsKey
		if err := json.Unmarshal([]byte(raw), &v); err != nil {
			return nil, fmt.Errorf("configmap %s, %s: %w", cell.BookingsConfig, k, err)
		}
		switch {
		case v.Asked != nil:
			b.asked[v.Asked.ID] = *v.Asked
		case v.Machine != nil:
			b.machines[v.Machine.ID] = *v.Machine
		case v.Host != nil:
			b.host = *v.Host
		case v.Budget != nil:
			b.budget = v.Budget
		case v.Own != nil:
			b.own = *v.Own
		case v.Ports != nil:
			b.ports = v.Ports
		}
	}
	return b, nil
}

func (b *bookings) data() map[string]string {
	out := map[string]string{}
	for id, v := range b.asked {
		out[askedKey+id] = bookingsKey{Asked: &v}.String()
	}
	for id, v := range b.machines {
		out[machineKey+id] = bookingsKey{Machine: &v}.String()
	}
	if b.host.Error != "" {
		out[hostKey] = bookingsKey{Host: &b.host}.String()
	}
	if b.budget != nil {
		out[budgetKey] = bookingsKey{Budget: b.budget}.String()
	}
	if b.own != (ownBooking{}) {
		out[ownKey] = bookingsKey{Own: &b.own}.String()
	}
	if b.ports != nil {
		out[portsKey] = bookingsKey{Ports: b.ports}.String()
	}
	return out
}

// sorted are the machines, the first bought first.
func (b *bookings) sorted() []booked {
	return slices.SortedFunc(maps.Values(b.machines), func(x, y booked) int {
		return cmp.Or(x.Since.Compare(y.Since), strings.Compare(x.ID, y.ID))
	})
}

func (s *Server) readBookings(ctx context.Context) (*bookings, map[string]string, error) {
	cm, err := s.systemConfig(ctx, cell.BookingsConfig)
	if err != nil {
		return nil, nil, err
	}
	data := map[string]string{}
	if cm != nil && cm.Data != nil {
		data = cm.Data
	}
	b, err := readBookings(data)
	return b, data, err
}

// writeBookings writes what differs from before, and nothing when nothing does.
func (s *Server) writeBookings(ctx context.Context, before map[string]string, b *bookings) error {
	patch := map[string]*string{}
	after := b.data()
	for k, v := range after {
		if before[k] != v {
			patch[k] = &v
		}
	}
	for k := range before {
		if _, ok := after[k]; !ok {
			patch[k] = nil
		}
	}
	if len(patch) == 0 {
		return nil
	}
	return s.patchConfig(ctx, cell.BookingsConfig, patch)
}

// host is the cell's host, ready to be asked; nil when nobody hosts this
// cell or its host takes no such call.
func (s *Server) host(ctx context.Context) (*hostClient, error) {
	cm, err := s.systemConfig(ctx, cell.HostingProfile)
	if err != nil || cm == nil {
		return nil, err
	}
	h, err := cell.ReadHosting(cm.Data)
	if err != nil || h.BookingURL == "" {
		return nil, err
	}
	var secret corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.HostingProfile}, &secret); err != nil {
		return nil, fmt.Errorf("the token for the cell's host: %w", err)
	}
	return &hostClient{profile: h, data: cm.Data, token: string(secret.Data[cell.HostingToken])}, nil
}

type hostClient struct {
	profile cell.Hosting
	data    map[string]string
	token   string
}

// bookingClient never follows a redirect: the token is for the host alone.
var bookingClient = &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// call asks the host; the answer's body goes into out.
func (h *hostClient) call(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, strings.TrimSuffix(h.profile.BookingURL, "/")+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+h.token)
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := bookingClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close() //nolint:errcheck // read only
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode/100 != 2 {
		return hostRefusal{method + " " + path, res.StatusCode}
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	return nil
}

// hostRefusal is an answer of the host other than a success.
type hostRefusal struct {
	call string
	code int
}

func (e hostRefusal) Error() string { return fmt.Sprintf("%s answered %d", e.call, e.code) }

var hostID = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// ok refuses what the host may not say: its text shows in the console, and
// its price next to a button.
func (o hostMachine) ok() bool {
	return o.Memory > 0 && o.CPU > 0 && o.Disk > 0 && o.Price >= 0 && o.Price <= 1_000_000 && len(o.Currency) == 3 && strings.ToUpper(o.Currency) == o.Currency
}

func (b hostBudget) ok() bool {
	return b.Limit > 0 && b.Limit <= 1_000_000 && b.Used >= 0 && len(b.Currency) == 3 && strings.ToUpper(b.Currency) == b.Currency
}

func (m booked) ok() bool {
	return hostID.MatchString(m.ID) && hostID.MatchString(m.Booking) && len(validation.IsDNS1123Label(m.Name)) == 0 && m.hostMachine.ok() &&
		slices.Contains([]string{hostBooked, hostStarting, hostFailed, hostEnded}, m.State)
}

type bookingsView struct {
	// Machines are on their way or came from the host.
	Machines []bookedView `json:"machines"`
	// Asked is the newest booking nobody bought yet.
	Asked *booking `json:"asked,omitempty"`
	// Budget is within what the cell books by itself; absent: it never does.
	Budget *hostBudgetView `json:"budget,omitempty"`
	// Problem says since when the host does not answer.
	Problem string `json:"problem,omitempty"`
}

type hostBudgetView struct {
	hostBudget
	// Over: the cell needs a machine that is beyond the budget.
	Over bool `json:"over"`
}

type bookedView struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	State    string    `json:"state"` // booked | starting | joining | joined | leaving | left | failed
	Problem  string    `json:"problem,omitempty"`
	By       string    `json:"by,omitempty"`
	Itself   bool      `json:"itself,omitempty"`
	Why      string    `json:"why,omitempty"`
	Since    time.Time `json:"since"`
	Memory   int64     `json:"memory"`
	CPU      int64     `json:"cpu"`
	Disk     int64     `json:"disk"`
	Price    float64   `json:"price"`
	Currency string    `json:"currency"`
}

// listBookings is how far the machines booked at the host are.
func (s *Server) listBookings(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	b, _, err := s.readBookings(ctx)
	if err != nil {
		return err
	}
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes); err != nil {
		return err
	}
	v := bookingsView{Machines: []bookedView{}}
	for _, m := range b.sorted() {
		state := cmp.Or(m.Stage, m.State)
		if m.Stage == "" && m.State != hostFailed && s.nodeOf(m, nodes.Items) != nil {
			state = stageJoining
		}
		v.Machines = append(v.Machines, bookedView{ID: m.ID, Name: m.Name, State: state, Problem: m.Problem, By: m.By, Itself: m.Itself, Why: m.Why, Since: m.Since,
			Memory: m.Memory, CPU: m.CPU, Disk: m.Disk, Price: m.Price, Currency: m.Currency})
	}
	for _, a := range b.asked {
		if !a.Budget && !a.Itself && a.Expires.After(s.now()) && !slices.ContainsFunc(v.Machines, func(m bookedView) bool { return b.machines[m.ID].Booking == a.ID }) &&
			(v.Asked == nil || a.Expires.After(v.Asked.Expires)) {
			v.Asked = &a
		}
	}
	if b.budget != nil {
		v.Budget = &hostBudgetView{*b.budget, !b.own.Over.IsZero()}
	}
	if b.host.Error != "" && s.now().Sub(b.host.Since) > 5*time.Minute {
		v.Problem = "The host has not answered since " + b.host.Since.UTC().Format(cell.Stamp) + ". The cell keeps asking."
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// bookMachine asks the host for one more machine of the size the cell needs
// and answers its page, where somebody buys it. It costs nothing by itself.
func (s *Server) bookMachine(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	// What it must bring at least, for something that has no room (E-791).
	var least struct {
		Memory int64 `json:"memory"`
		Disk   int64 `json:"disk"`
	}
	if err := readJSON(r, &least); err != nil {
		return err
	}
	if least.Memory < 0 || least.Disk < 0 {
		return errorf(http.StatusBadRequest, "This size makes no sense for a machine | Memory and disk cannot be less than nothing. | Leave them out, and the cell says what it needs. | raw: memory and disk in bytes")
	}
	h, err := s.seller(ctx)
	if err != nil {
		return err
	}
	capacity, err := s.judge(ctx)
	if err != nil {
		return err
	}
	waiting, why, err := s.waitingNeed(ctx, func(cellv1.ChangeRequest) bool { return false })
	if err != nil {
		return err
	}
	need := more(more(capacity.Add, waiting), &health.Addition{Memory: least.Memory, Disk: least.Disk})
	got, err := s.askHost(ctx, h, "/bookings", hostAsk{Need: needOf(need), Return: s.machinesPage()})
	if err != nil {
		return err
	}
	if got.Machine == nil || !got.Machine.ok() {
		return upstream(http.StatusBadGateway, fmt.Errorf("booking %q without a machine", got.ID), "%s answered with a booking the cell cannot use", h.profile.PlanName)
	}
	got.By, got.Itself, got.Budget, got.Why = c.Username, false, false, why
	if why == "" && !capacity.Enough && len(capacity.Reasons) > 0 {
		got.Why = capacity.Reasons[0]
	}
	if err := s.keepAsked(ctx, *got); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, got)
	return nil
}

// askMachineBudget answers the host's page where somebody sets how much the cell may
// spend by itself on more machines (E-661). Nothing changes before that.
func (s *Server) askMachineBudget(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	h, err := s.seller(ctx)
	if err != nil {
		return err
	}
	got, err := s.askHost(ctx, h, "/budget", hostAsk{Return: s.machinesPage()})
	if err != nil {
		return err
	}
	*got = booking{ID: got.ID, URL: got.URL, Expires: got.Expires, By: c.Username, Budget: true}
	if err := s.keepAsked(ctx, *got); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, got)
	return nil
}

// endMachineBudget: from now on the cell books nothing by itself. What it booked stays.
func (s *Server) endMachineBudget(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	h, err := s.seller(ctx)
	if err != nil {
		return err
	}
	if err := h.call(ctx, http.MethodDelete, "/budget", nil, nil); err != nil {
		return upstream(http.StatusBadGateway, err, "%s does not answer, so the budget still stands", h.profile.PlanName)
	}
	if err := s.patchConfig(ctx, cell.BookingsConfig, map[string]*string{budgetKey: nil, ownKey: nil}); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// seller is the host, or why no machine can be booked.
func (s *Server) seller(ctx context.Context) (*hostClient, error) {
	h, err := s.host(ctx)
	if err != nil {
		return nil, err
	}
	if h == nil {
		return nil, errorf(http.StatusConflict, "Machines cannot be bought here | This cell runs on your own servers, without a host. | Add a machine of your own (listNodes)")
	}
	if s.Join == nil {
		return nil, errorf(http.StatusConflict, "This cell runs on one machine only | It was set up that way, so no second one can join. | To grow, move it to a new server: Backups, Take it along.")
	}
	return h, nil
}

// hostNeed is the least a machine should bring.
type hostNeed struct {
	Memory int64 `json:"memory"`
	CPU    int   `json:"cpu"`
	Disk   int64 `json:"disk"`
}

func needOf(a *health.Addition) *hostNeed {
	if a == nil {
		return &hostNeed{}
	}
	return &hostNeed{a.Memory, a.CPU, a.Disk}
}

type hostAsk struct {
	Need *hostNeed `json:"need,omitempty"`
	// Return is where the host's page leads back to.
	Return string `json:"return,omitempty"`
	// Request and WithinBudget: the host orders it now, or answers 409.
	Request      string `json:"request,omitempty"`
	WithinBudget bool   `json:"withinBudget,omitempty"`
}

func (s *Server) machinesPage() string {
	if s.Domain == "" {
		return ""
	}
	return "https://console." + s.Domain + "/machines"
}

// askHost asks for a page of the host where a person decides about money.
func (s *Server) askHost(ctx context.Context, h *hostClient, path string, ask hostAsk) (*booking, error) {
	var got booking
	if err := h.call(ctx, http.MethodPost, path, ask, &got); err != nil {
		return nil, upstream(http.StatusBadGateway, err, "%s does not answer, so nothing can be booked now", h.profile.PlanName)
	}
	// People follow this link to pay: it leads where the plan is, nowhere else.
	plan, _ := url.Parse(h.profile.PlanURL)
	u, err := url.Parse(got.URL)
	if err != nil || u.Scheme != "https" || u.Host != plan.Host || u.User != nil || !hostID.MatchString(got.ID) || !got.Expires.After(s.now()) {
		return nil, upstream(http.StatusBadGateway, fmt.Errorf("a booking %q at %q until %s", got.ID, got.URL, got.Expires), "%s answered with a booking the cell cannot use", h.profile.PlanName)
	}
	return &got, nil
}

func (s *Server) keepAsked(ctx context.Context, b booking) error {
	return s.patchConfig(ctx, cell.BookingsConfig, map[string]string{askedKey + b.ID: bookingsKey{Asked: &b}.String()})
}

// bookItself books a machine within the budget once the cell ran short for
// shortFor with every machine running (E-661). Apps that would only stand
// still if a machine failed are no reason: each new machine could be the next
// one to fail, and the cell would book until the budget is gone. before is
// what writeBookings compares with: it learns what is written here.
func (s *Server) bookItself(ctx context.Context, h *hostClient, before map[string]string, b *bookings) error {
	now := s.now().UTC().Truncate(time.Second)
	if b.budget == nil || s.Join == nil {
		b.own = ownBooking{}
		return nil
	}
	// One at a time; and whoever asked for one by hand decides for now.
	for _, m := range b.machines {
		if m.Stage != stageJoined {
			b.own.Short = time.Time{}
			return nil
		}
	}
	// Bought, and the host does not name the machine yet.
	for id, a := range b.asked {
		if a.Itself && now.Before(a.Expires.Add(10*time.Minute)) && !slices.ContainsFunc(slices.Collect(maps.Values(b.machines)), func(m booked) bool { return m.Booking == id }) {
			b.own.Short = time.Time{}
			return nil
		}
	}
	if b.own.Request == "" {
		// A machine that is away takes its room along, and comes back.
		var nodes corev1.NodeList
		if err := s.Kube.List(ctx, &nodes); err != nil {
			return err
		}
		said, err := cell.ReadMachines(ctx, s.Kube)
		if err != nil {
			return err
		}
		if slices.ContainsFunc(nodes.Items, func(n corev1.Node) bool { return !cell.NodeReady(&n) || said[n.Name].Leaving != "" }) {
			b.own.Short = time.Time{}
			return nil
		}
	}
	capacity, err := s.judge(ctx)
	if err != nil {
		return err
	}
	// An install somebody said yes to waits for room (E-791): no spike that
	// passes. One machine for each, so none too small brings another.
	// Only for what a person said yes to: a rule's yes spends no money.
	waiting, waits, err := s.waitingNeed(ctx, func(c cellv1.ChangeRequest) bool {
		if strings.HasPrefix(c.Spec.Approval.By, "policy:") {
			return true
		}
		for _, m := range b.machines {
			if at := c.Spec.Approval.At; m.Itself && at != nil && m.Since.After(at.Time) {
				return true
			}
		}
		return false
	})
	if err != nil {
		return err
	}
	short := more(capacity.Short, waiting)
	switch {
	case short == nil && b.own.Request == "":
		b.own = ownBooking{}
		return nil
	case b.own.Short.IsZero():
		b.own.Short = now
	}
	if b.own.Request == "" && (waiting == nil && now.Sub(b.own.Short) < shortFor || b.own.Limit == b.budget.Limit && now.Sub(b.own.Over) < overRetry) {
		return nil
	}
	if b.own.Request == "" {
		b.own.Request = rand.Text()
		own := bookingsKey{Own: &b.own}.String()
		if err := s.patchConfig(ctx, cell.BookingsConfig, map[string]string{ownKey: own}); err != nil {
			return err
		}
		before[ownKey] = own
	}
	var got booking
	err = h.call(ctx, http.MethodPost, "/bookings", hostAsk{Need: needOf(short), Request: b.own.Request, WithinBudget: true}, &got)
	if r := (hostRefusal{}); errors.As(err, &r) && r.code == http.StatusConflict {
		b.own = ownBooking{Short: b.own.Short, Over: now, Limit: b.budget.Limit}
		return nil
	}
	if err != nil {
		return err
	}
	if !hostID.MatchString(got.ID) || got.Machine == nil || !got.Machine.ok() {
		return fmt.Errorf("the host answered with a booking the cell cannot use: %q", got.ID)
	}
	why := waits
	if why == "" && len(capacity.Reasons) > 0 {
		why = capacity.Reasons[0]
	}
	b.asked[got.ID] = booking{ID: got.ID, Expires: got.Expires, Machine: got.Machine, Why: why, Itself: true}
	b.own = ownBooking{}
	return s.asOperator(ctx, "bookMachine", "cell", fmt.Sprintf("%.2f %s a month at %s, within the budget of %.2f. %s", got.Machine.Price, got.Machine.Currency, h.profile.PlanName, b.budget.Limit, why), func() error { return nil })
}

// KeepBookings looks at the host for machines somebody bought and brings
// them in (E-660). On a cell without such a host it has nothing to do.
func (s *Server) KeepBookings(ctx context.Context, every time.Duration) {
	var last bookingRounds
	for {
		if err := s.keepBookings(ctx, &last); err != nil && ctx.Err() == nil {
			s.log().Error("the machines booked at the host", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// bookingRounds are when the cell last looked at its host, at its room, and
// told the host the ports of its apps.
type bookingRounds struct{ looked, judged, ports time.Time }

func (s *Server) keepBookings(ctx context.Context, last *bookingRounds) error {
	h, err := s.host(ctx)
	if err != nil || h == nil {
		return err
	}
	b, before, err := s.readBookings(ctx)
	if err != nil {
		return err
	}
	now := s.now()
	if b.moving(now) || now.Sub(last.looked) >= lookRarely {
		last.looked = now
		err = s.look(ctx, h, b)
		if err == nil {
			b.host = hostContact{}
		} else if b.host.Error == "" {
			b.host = hostContact{Error: err.Error(), Since: now.UTC()}
		}
	}
	maps.DeleteFunc(b.asked, func(_ string, a booking) bool { return now.Sub(a.Expires) > askedKept })
	if err == nil && now.Sub(last.judged) >= judgeEvery {
		last.judged = now
		err = s.bookItself(ctx, h, before, b)
	}
	// A pass writes what it knows also when a step of it failed: a key that
	// went out must not go out again.
	return errors.Join(err, s.tellPorts(ctx, h, b, &last.ports), s.bringIn(ctx, h, b), s.writeBookings(ctx, before, b))
}

// moving: a machine may be bought any moment, or is on its way.
func (b *bookings) moving(now time.Time) bool {
	for _, m := range b.machines {
		if m.Stage == "" || m.Stage == stageLeft {
			return true
		}
	}
	for _, a := range b.asked {
		// Whoever bought in the last minute is seen as well.
		if now.Before(a.Expires.Add(10 * time.Minute)) {
			return true
		}
	}
	return false
}

// look reads the host's machines of this cell, its price and what the plan
// includes.
func (s *Server) look(ctx context.Context, h *hostClient, b *bookings) error {
	var got struct {
		Machines []booked `json:"machines"`
		// Offer is the host's machine to compare with (E-564), Files how much
		// the plan includes for files (E-642), such as 500Gi.
		Offer *hostMachine `json:"offer"`
		Files string       `json:"files"`
		// Budget is within what the cell may book by itself.
		Budget *hostBudget `json:"budget"`
	}
	if err := h.call(ctx, http.MethodGet, "/machines", nil, &got); err != nil {
		return err
	}
	now := s.now().UTC().Truncate(time.Second)
	var errs []error
	if got.Budget != nil && !got.Budget.ok() {
		errs, got.Budget = append(errs, errors.New("the host names a budget that is none")), nil
	}
	if was := b.budget; got.Budget != nil && (was == nil || was.Limit != got.Budget.Limit) {
		// Somebody set it: nobody waits for that page any more.
		maps.DeleteFunc(b.asked, func(_ string, a booking) bool { return a.Budget })
	}
	b.budget = got.Budget
	said := map[string]bool{}
	for _, m := range got.Machines {
		if !m.ok() {
			errs = append(errs, fmt.Errorf("the host names a machine the cell cannot take: %q, %q", m.ID, m.Name))
			continue
		}
		said[m.ID] = true
		have, ok := b.machines[m.ID]
		if !ok {
			a, asked := b.asked[m.Booking]
			if m.State == hostEnded {
				continue
			}
			// Only what this cell or an admin of it asked for comes in: whoever
			// holds the host's side cannot put a machine into it.
			if !asked || a.Budget {
				errs = append(errs, fmt.Errorf("the host names machine %s, which nobody here asked for", m.Name))
				continue
			}
			have = booked{By: a.By, Itself: a.Itself, Why: a.Why, Since: now}
		}
		m.Problem, m.By, m.Itself, m.Why, m.Since = oneLine(m.Problem, 300), have.By, have.Itself, have.Why, have.Since
		m.KeyAt, m.KeyUntil, m.Stage, m.Told = have.KeyAt, have.KeyUntil, have.Stage, have.Told
		if m.State == hostEnded && (m.Stage == "" || m.Stage == stageLeft) {
			delete(b.machines, m.ID)
			continue
		}
		b.machines[m.ID] = m
	}
	maps.DeleteFunc(b.machines, func(id string, m booked) bool { return !said[id] && (m.Stage == "" || m.Stage == stageLeft) })
	return errors.Join(append(errs, s.takeOffer(ctx, h, got.Offer, got.Files))...)
}

// takeOffer writes the host's price and the plan's room for files into the
// hosting profile, where the rest of the cell reads them.
func (s *Server) takeOffer(ctx context.Context, h *hostClient, o *hostMachine, files string) error {
	next := map[string]string{"machinePrice": "", "machineCurrency": "", "machineDisk": "", "fileStorage": files}
	if o != nil {
		next["machinePrice"], next["machineCurrency"], next["machineDisk"] = strconv.FormatFloat(o.Price, 'f', 2, 64), o.Currency, resource.NewQuantity(o.Disk, resource.BinarySI).String()
	}
	merged, patch := maps.Clone(h.data), map[string]*string{}
	for k, v := range next {
		if merged[k] == v {
			continue
		}
		merged[k] = v
		if patch[k] = &v; v == "" {
			delete(merged, k)
			patch[k] = nil
		}
	}
	if len(patch) == 0 {
		return nil
	}
	if _, err := cell.ReadHosting(merged); err != nil {
		return fmt.Errorf("the host's offer: %w", err)
	}
	return s.patchConfig(ctx, cell.HostingProfile, patch)
}

// nodeOf is the Node of a booked machine: the one of its name that came
// after somebody bought it and it had a key.
func (s *Server) nodeOf(m booked, nodes []corev1.Node) *corev1.Node {
	i := slices.IndexFunc(nodes, func(n corev1.Node) bool {
		return n.Name == m.Name && !m.KeyAt.IsZero() && !n.CreationTimestamp.Time.Before(m.Since)
	})
	if i < 0 {
		return nil
	}
	return &nodes[i]
}

// bringIn takes each machine as far as it goes: a key for the next one that
// waits for it, joined once its Node is ready, left once an admin's removal
// is through, and the host hears of both.
func (s *Server) bringIn(ctx context.Context, h *hostClient, b *bookings) error {
	if len(b.machines) == 0 {
		return nil
	}
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes); err != nil {
		return err
	}
	said, err := cell.ReadMachines(ctx, s.Kube)
	if err != nil {
		return err
	}
	gone, err := s.systemConfig(ctx, cell.MachinesGone)
	if err != nil {
		return err
	}
	now := s.now()
	// The operator ends every key made before a machine that joins (E-64).
	alive := func(m booked) bool {
		return m.KeyUntil.After(now) && !slices.ContainsFunc(nodes.Items, func(n corev1.Node) bool { return !n.CreationTimestamp.Time.Before(m.KeyAt) })
	}
	busy := slices.ContainsFunc(b.sorted(), func(m booked) bool { return m.Stage == "" && m.State == hostStarting && alive(m) })
	var errs []error
	for _, m := range b.sorted() {
		node := s.nodeOf(m, nodes.Items)
		leaves := said[m.Name].Leaving != "" || gone != nil && gone.Data[m.Name] != ""
		switch {
		case m.Stage == "" && node != nil && cell.NodeReady(node), m.Stage == stageLeaving && node != nil && !leaves:
			m.Stage = stageJoined
		case m.Stage == stageJoined && node != nil && leaves:
			m.Stage = stageLeaving
		// A Node that is only missing says nothing: the host would delete a
		// machine nobody gave up.
		case m.Stage == stageLeaving && node == nil:
			m.Stage = stageLeft
		case m.Stage == "" && node == nil && m.State == hostBooked && !busy:
			busy = true // machines join one after another
			if alive(m) && m.KeyUntil.Sub(now) > keyRest {
				break
			}
			if slices.ContainsFunc(nodes.Items, func(n corev1.Node) bool { return n.Name == m.Name }) {
				errs = append(errs, fmt.Errorf("the host named its machine %s, and the cell has one of that name", m.Name))
				break
			}
			if s.Join == nil {
				break
			}
			if err := s.asOperator(ctx, "createJoin", "node/"+m.Name, "a machine "+cmp.Or(m.By, "the platform")+" booked at "+h.profile.PlanName, func() error {
				key, until, err := s.newJoinKey(ctx, "booked machine "+m.Name)
				if err != nil {
					return err
				}
				// Whole seconds, as a Node's creation has.
				m.KeyAt, m.KeyUntil = until.Add(-joinTTL), until
				return h.call(ctx, http.MethodPut, "/machines/"+m.ID+"/join", map[string]any{"script": "https://" + s.Join.APIHost + "/v0/nodes/join.sh", "key": key, "expiresAt": until}, nil)
			}); err != nil {
				m.KeyUntil = time.Time{} // the next pass makes another
				errs = append(errs, err)
			}
		}
		tell := m.Stage
		if tell == "" && node != nil {
			tell = stageJoining // from now on the host must not start it anew
		}
		if m.Told != tell && tell != "" && tell != stageLeaving {
			if err := h.call(ctx, http.MethodPut, "/machines/"+m.ID+"/state", map[string]string{"state": tell}, nil); err != nil {
				errs = append(errs, err)
			} else {
				m.Told = tell
			}
		}
		b.machines[m.ID] = m
	}
	return errors.Join(errs...)
}
