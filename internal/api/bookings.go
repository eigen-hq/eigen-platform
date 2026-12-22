package api

import (
	"bytes"
	"cmp"
	"context"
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

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// One more machine from the cell's host (E-660). The cell always asks and
// the host only answers, so the host holds no access to the cell: an admin
// asks for a booking and gets the host's page for it; once somebody bought
// there, the cell sees the machine at its next look, hands out a join key
// for it, and says when it joined and when it left. The calls are in
// docs/installation.md, "Let a cell book machines"; any host may answer them.

const (
	// Prefixes of the keys in BookingsConfig.
	askedKey, machineKey = "asked.", "machine."
	// hostKey says how the last look at the host went.
	hostKey = "host"
	// askedKept is how long a booking nobody bought is remembered.
	askedKept = 7 * 24 * time.Hour
	// lookRarely is how often the cell looks while no machine is on its way,
	// for the host's price and what the plan holds; else at every pass.
	lookRarely = time.Hour
	// keyRest is what a key must still last for a machine to join with it.
	keyRest = 20 * time.Minute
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

	// By is who asked for it.
	By string `json:"by,omitempty"`
	// Since is when it was first seen.
	Since time.Time `json:"since,omitzero"`
	// KeyAt and KeyUntil are when it got its join key and until when that works.
	KeyAt    time.Time `json:"keyAt,omitzero"`
	KeyUntil time.Time `json:"keyUntil,omitzero"`
	// Stage is how far it is here: joined, leaving or left. Told is the last
	// one the host heard.
	Stage string `json:"stage,omitempty"`
	Told  string `json:"told,omitempty"`
}

const stageJoined, stageLeaving, stageLeft = "joined", "leaving", "left"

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
}

func readBookings(data map[string]string) (*bookings, error) {
	b := &bookings{asked: map[string]booking{}, machines: map[string]booked{}}
	for k, raw := range data {
		var err error
		if id, ok := strings.CutPrefix(k, askedKey); ok {
			var v booking
			err = json.Unmarshal([]byte(raw), &v)
			b.asked[id] = v
		} else if id, ok := strings.CutPrefix(k, machineKey); ok {
			var v booked
			err = json.Unmarshal([]byte(raw), &v)
			b.machines[id] = v
		} else if k == hostKey {
			err = json.Unmarshal([]byte(raw), &b.host)
		}
		if err != nil {
			return nil, fmt.Errorf("configmap %s, %s: %w", cell.BookingsConfig, k, err)
		}
	}
	return b, nil
}

func (b *bookings) data() map[string]string {
	out := map[string]string{}
	put := func(k string, v any) {
		raw, _ := json.Marshal(v) // plain structs never fail
		out[k] = string(raw)
	}
	for id, v := range b.asked {
		put(askedKey+id, v)
	}
	for id, v := range b.machines {
		put(machineKey+id, v)
	}
	if b.host.Error != "" {
		put(hostKey, b.host)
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
	if cm != nil {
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
		return fmt.Errorf("%s %s answered %d", method, path, res.StatusCode)
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	return nil
}

var hostID = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// ok refuses what the host may not say: its text shows in the console, and
// its price next to a button.
func (o hostMachine) ok() bool {
	return o.Memory > 0 && o.CPU > 0 && o.Disk > 0 && o.Price >= 0 && o.Price <= 1_000_000 && len(o.Currency) == 3 && strings.ToUpper(o.Currency) == o.Currency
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
	// Problem says since when the host does not answer.
	Problem string `json:"problem,omitempty"`
}

type bookedView struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	State    string    `json:"state"` // booked | starting | joining | joined | leaving | left | failed
	Problem  string    `json:"problem,omitempty"`
	By       string    `json:"by,omitempty"`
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
			state = "joining"
		}
		v.Machines = append(v.Machines, bookedView{ID: m.ID, Name: m.Name, State: state, Problem: m.Problem, By: m.By, Since: m.Since,
			Memory: m.Memory, CPU: m.CPU, Disk: m.Disk, Price: m.Price, Currency: m.Currency})
	}
	for _, a := range b.asked {
		if a.Expires.After(s.now()) && !slices.ContainsFunc(v.Machines, func(m bookedView) bool { return b.machines[m.ID].Booking == a.ID }) &&
			(v.Asked == nil || a.Expires.After(v.Asked.Expires)) {
			v.Asked = &a
		}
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
	h, err := s.host(ctx)
	if err != nil {
		return err
	}
	if h == nil {
		return errorf(http.StatusConflict, "nobody hosts this cell who sells machines to it: add one of your own instead")
	}
	if s.Join == nil {
		return errorf(http.StatusConflict, "this cell takes no more machines (it runs on one machine only)")
	}
	capacity, err := s.judge(ctx)
	if err != nil {
		return err
	}
	ask := struct {
		Need struct {
			Memory int64 `json:"memory"`
			CPU    int   `json:"cpu"`
			Disk   int64 `json:"disk"`
		} `json:"need"`
		Return string `json:"return,omitempty"`
	}{}
	if a := capacity.Add; a != nil {
		ask.Need.Memory, ask.Need.CPU, ask.Need.Disk = a.Memory, a.CPU, a.Disk
	}
	if s.Domain != "" {
		ask.Return = "https://console." + s.Domain + "/machines"
	}
	var got booking
	if err := h.call(ctx, http.MethodPost, "/bookings", ask, &got); err != nil {
		return upstream(http.StatusBadGateway, err, "%s does not answer, so no machine can be booked now", h.profile.PlanName)
	}
	// People follow this link to pay: it leads where the plan is, nowhere else.
	plan, _ := url.Parse(h.profile.PlanURL)
	u, err := url.Parse(got.URL)
	if err != nil || u.Scheme != "https" || u.Host != plan.Host || u.User != nil || !hostID.MatchString(got.ID) || !got.Expires.After(s.now()) || got.Machine == nil || !got.Machine.ok() {
		return upstream(http.StatusBadGateway, fmt.Errorf("a booking %q at %q until %s", got.ID, got.URL, got.Expires), "%s answered with a booking the cell cannot use", h.profile.PlanName)
	}
	got.By = c.Username
	if !capacity.Enough && len(capacity.Reasons) > 0 {
		got.Why = capacity.Reasons[0]
	}
	raw, err := json.Marshal(got)
	if err != nil {
		return err
	}
	if err := s.patchConfig(ctx, cell.BookingsConfig, map[string]string{askedKey + got.ID: string(raw)}); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, got)
	return nil
}

// KeepBookings looks at the host for machines somebody bought and brings
// them in (E-660). On a cell without such a host it has nothing to do.
func (s *Server) KeepBookings(ctx context.Context, every time.Duration) {
	var looked time.Time
	for {
		if err := s.keepBookings(ctx, &looked); err != nil && ctx.Err() == nil {
			s.log().Error("the machines booked at the host", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

func (s *Server) keepBookings(ctx context.Context, looked *time.Time) error {
	h, err := s.host(ctx)
	if err != nil || h == nil {
		return err
	}
	b, before, err := s.readBookings(ctx)
	if err != nil {
		return err
	}
	now := s.now()
	if b.moving(now) || now.Sub(*looked) >= lookRarely {
		*looked = now
		err = s.look(ctx, h, b)
		if err == nil {
			b.host = hostContact{}
		} else if b.host.Error == "" {
			b.host = hostContact{Error: err.Error(), Since: now.UTC()}
		}
	}
	maps.DeleteFunc(b.asked, func(_ string, a booking) bool { return now.Sub(a.Expires) > askedKept })
	// A pass writes what it knows also when a step of it failed: a key that
	// went out must not go out again.
	return errors.Join(err, s.bringIn(ctx, h, b), s.writeBookings(ctx, before, b))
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
	}
	if err := h.call(ctx, http.MethodGet, "/machines", nil, &got); err != nil {
		return err
	}
	now := s.now().UTC().Truncate(time.Second)
	var errs []error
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
			// Only what an admin of this cell asked for comes in: whoever
			// holds the host's side cannot put a machine into it.
			if !asked {
				errs = append(errs, fmt.Errorf("the host names machine %s, which nobody here asked for", m.Name))
				continue
			}
			have = booked{By: a.By, Since: now}
		}
		m.Problem, m.By, m.Since = oneLine(m.Problem, 300), have.By, have.Since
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
			if err := s.asOperator(ctx, "createJoin", "node/"+m.Name, "a machine "+cmp.Or(m.By, "somebody")+" booked at "+h.profile.PlanName, func() error {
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
		if m.Told != m.Stage && (m.Stage == stageJoined || m.Stage == stageLeft) {
			if err := h.call(ctx, http.MethodPut, "/machines/"+m.ID+"/state", map[string]string{"state": m.Stage}, nil); err != nil {
				errs = append(errs, err)
			} else {
				m.Told = m.Stage
			}
		}
		b.machines[m.ID] = m
	}
	return errors.Join(errs...)
}
