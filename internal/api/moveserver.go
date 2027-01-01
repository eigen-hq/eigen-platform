package api

import (
	"cmp"
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/dnszone"
)

// Moving the whole cell to a new server under the same address (E-1862). The
// new server starts from the cell's backups, with everyone's passwords and
// phones, every key and setting, so nobody notices more than an hour without
// it. The admin rents the server, keeps the page with the code, starts the
// move and changes the DNS entries the plan names; the cell does the rest
// (internal/controller/moveout.go).

// outRun is the move under way, or why the last one stopped.
type outRun struct {
	By   string     `json:"by,omitempty"`
	At   *time.Time `json:"at,omitempty"`
	Step string     `json:"step,omitempty"`
	// Quiet is since when nobody gets into the apps.
	Quiet *time.Time `json:"quiet,omitempty"`
	Done  int        `json:"done"`
	Of    int        `json:"of"`
	// Stopping: somebody called it off.
	Stopping bool   `json:"stopping,omitempty"`
	Failed   string `json:"failed,omitempty" said:"platform"`
	Raw      string `json:"raw,omitempty"`
}

// moveEntry is a DNS entry that leads to this server and has to lead to the
// new one.
type moveEntry struct {
	Type string `json:"type"`
	Name string `json:"name"`
	// Now is what it holds, Old the part of it that is this server's address.
	Now string `json:"now"`
	Old string `json:"old"`
	For string `json:"for" said:"platform"`
	// Zone: the cell changes it itself, in this zone the company connected.
	Zone string `json:"zone,omitempty"`
}

// moveSize is what the new server needs, in GB.
type moveSize struct {
	Memory int `json:"memory"`
	Disk   int `json:"disk"`
}

func readOutRun(d map[string]string) *outRun {
	if d[cell.MoveAt] == "" && d[cell.MoveFailed] == "" {
		return nil
	}
	r := &outRun{By: d[cell.MoveBy], At: momentOf(d[cell.MoveAt]), Step: d[cell.MoveStep], Quiet: momentOf(d[cell.MoveQuiet]),
		Stopping: d[cell.MoveStop] != "", Failed: d[cell.MoveFailed], Raw: d[cell.MoveRaw]}
	r.Done, _ = strconv.Atoi(d[cell.MoveDone])
	r.Of, _ = strconv.Atoi(d[cell.MoveOf])
	if r.At != nil && r.Step == "" {
		r.Step = cell.MoveApps
	}
	return r
}

func (s *Server) outRun(ctx context.Context) (*outRun, error) {
	cm, err := s.systemConfig(ctx, cell.MoveOut)
	if err != nil || cm == nil {
		return nil, err
	}
	return readOutRun(cm.Data), nil
}

// newServerSize is what one server needs that takes the place of all of
// this cell's machines: as much as the one there is, or as they hold together.
func newServerSize(nodes []corev1.Node, memory, disk int64) moveSize {
	const gb = 1e9
	need := float64(memory) * 1.25 / gb
	if len(nodes) == 1 {
		// What a machine sells as 16 GB is a little less in the end.
		need = float64(nodes[0].Status.Capacity.Memory().Value()) / (1 << 30) * 0.95
	} else {
		need = max(need, 16)
	}
	out := moveSize{Disk: max(80, int(math.Ceil(float64(disk)/gb/20))*20)}
	sizes := []int{8, 16, 24, 32, 48, 64, 96, 128, 192, 256}
	if i := slices.IndexFunc(sizes, func(n int) bool { return float64(n) >= need }); i >= 0 {
		out.Memory = sizes[i]
	} else {
		out.Memory = int(math.Ceil(need/128)) * 128
	}
	return out
}

// probe is a name nobody made an entry for.
const probe = "cell-move-check."

// aliases tells what a name stands for (CNAME).
type aliases interface {
	LookupCNAME(ctx context.Context, host string) (string, error)
}

// moveEntries are the DNS entries that lead to this server, as the internet
// sees them. An entry of its own beside the wildcard is easily forgotten: it
// keeps leading to the old server while everything else moved.
func (s *Server) moveEntries(ctx context.Context, cfg cell.Config, mail string) ([]moveEntry, error) {
	public, err := s.publicDNS(ctx)
	if err != nil {
		return nil, err
	}
	zones, err := dnszone.LoadZones(ctx, s.Kube)
	if err != nil {
		return nil, err
	}
	// The cell changes only what leadTo leads elsewhere; any other entry is the
	// person's, also in a connected zone.
	needed, err := dnszone.Needed(ctx, s.Kube)
	if err != nil {
		return nil, err
	}
	managed, _, err := dnszone.LoadStatus(ctx, s.Kube)
	if err != nil {
		return nil, err
	}
	needed = movesAlong(needed, cfg)
	changes := func(kind, name string) string {
		if !slices.ContainsFunc(needed, func(r dnszone.Record) bool { return r.Type == kind && r.Name == name && r.Replaces(managed) }) {
			return ""
		}
		return dnszone.Holds(zones, name)
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	ours := []netip.Addr{}
	for _, a := range []string{cfg.PublicAddress, cfg.Address6} {
		if ip, err := netip.ParseAddr(a); err == nil {
			ours = append(ours, ip.Unmap())
		}
	}
	at, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	look := func(name string) (out []netip.Addr) {
		found, err := public.LookupHost(at, name)
		if err != nil {
			return nil
		}
		for _, v := range found {
			if ip, err := netip.ParseAddr(v); err == nil && slices.Contains(ours, ip.Unmap()) {
				out = append(out, ip.Unmap())
			}
		}
		return out
	}
	wild := "*." + cfg.Domain
	type name struct{ name, what string }
	names := []name{{wild, "every address of the cell"}, {cfg.Domain, "the domain itself"}, {"www." + cfg.Domain, "its own entry beside the one with the star"}}
	if cfg.AppsDomain != "" {
		names = append(names, name{"*." + cfg.AppsDomain, "people's own apps"})
	}
	for _, h := range append([]string{"mail"}, cell.PlatformHosts...) {
		names = append(names, name{cfg.Host(h), "its own entry beside the one with the star"})
	}
	for _, a := range apps.Items {
		for _, h := range a.Spec.Access.Subdomains() {
			names = append(names, name{cfg.Host(h), "its own entry beside the one with the star"})
		}
		for _, d := range a.Spec.Access.Domains() {
			names = append(names, name{d, cmp.Or(a.Spec.Title, a.Name)})
		}
	}
	if cfg.Wildcard {
		// The naming service leads its names to the new server by itself.
		names = slices.DeleteFunc(names, func(n name) bool { return n.name == wild || strings.HasSuffix("."+n.name, "."+cfg.Domain) })
	}
	found := make([][]moveEntry, len(names))
	var all sync.WaitGroup
	for i, n := range names {
		all.Go(func() {
			ask := n.name
			if at, ok := strings.CutPrefix(n.name, "*."); ok {
				ask = probe + at
			}
			addrs := look(ask)
			if n.name != wild && strings.HasSuffix(n.name, "."+cfg.Domain) && len(addrs) > 0 && len(look(probe+n.name)) > 0 {
				return // the wildcard answers for it, and below it: a name with an entry of its own stops that (RFC 4592)
			}
			if of, ok := public.(aliases); ok && len(addrs) > 0 {
				// It follows the name it stands for, which is in this list too.
				if real, err := of.LookupCNAME(at, ask); err == nil && !strings.EqualFold(strings.TrimSuffix(real, "."), ask) && strings.HasSuffix("."+strings.TrimSuffix(real, "."), "."+cfg.Domain) {
					return
				}
			}
			for _, ip := range addrs {
				t := "A"
				if ip.Is6() {
					t = "AAAA"
				}
				found[i] = append(found[i], moveEntry{Type: t, Name: n.name, Now: ip.String(), Old: ip.String(), For: n.what, Zone: changes(t, n.name)})
			}
		})
	}
	all.Wait()
	out := slices.Concat(found...)
	if !slices.ContainsFunc(out, func(e moveEntry) bool { return e.Name == wild }) && !cfg.Wildcard && cfg.PublicAddress != "" {
		// A proxy or a router answers for the cell, or nobody does just now.
		r := cfg.DomainRecord(wild)
		out = append([]moveEntry{{Type: r.Type, Name: wild, Now: r.Value, Old: r.Value, For: "every address of the cell", Zone: changes(r.Type, wild)}}, out...)
	}
	if mail != "" {
		texts, _ := public.LookupTXT(at, mail)
		for _, t := range texts {
			for _, ip := range ours {
				if strings.HasPrefix(t, "v=spf1") && slices.ContainsFunc(strings.Fields(t), func(f string) bool {
					_, v, _ := strings.Cut(f, ":")
					return strings.HasPrefix(strings.TrimLeft(f, "+"), "ip") && v == ip.String()
				}) {
					out = append(out, moveEntry{Type: "TXT", Name: mail, Now: t, Old: ip.String(), For: "who may send mail for " + mail})
				}
			}
		}
	}
	slices.SortStableFunc(out, func(a, b moveEntry) int { return cmp.Compare(a.Zone, b.Zone) })
	seen := map[moveEntry]bool{}
	return slices.DeleteFunc(out, func(e moveEntry) bool {
		e.For = ""
		was := seen[e]
		seen[e] = true
		return was
	}), nil
}

type moveRequest struct {
	// Domain is the cell's, typed by whoever moves it.
	Domain string `json:"domain"`
	// Address is the new server's, for the DNS entries the cell changes itself.
	Address string `json:"address"`
}

// noMove is why the cell cannot move to a new server now.
func (s *Server) noMove(ctx context.Context) error {
	if plan, _, err := s.hostPlan(ctx); err != nil {
		return err
	} else if plan != nil {
		return errorf(http.StatusConflict, "%s runs this cell for you | The servers and their backups are theirs. | Take the final export and move with that (moveOutPlan)", plan.Name)
	}
	end, err := s.ending(ctx)
	if err != nil {
		return err
	}
	if end.Ordered != nil {
		return errorf(http.StatusConflict, "The cell is already ending | %s asked for it. | Wait a few minutes; this page goes away with the cell.", end.Ordered.By)
	}
	t, err := s.backupTarget(ctx)
	if err != nil {
		return err
	}
	if !t.Configured {
		return errorf(http.StatusConflict, "The cell has no place for backups yet | The new server starts from what lies there. | Choose one first (setBackupTarget)")
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	mail := ""
	if o != nil {
		mail = o.domain
	}
	entries, err := s.moveEntries(ctx, cfg, mail)
	if err != nil {
		return err
	}
	saved, current, err := s.movePageOf(ctx, cfg, entries)
	if err != nil {
		return err
	}
	if !current {
		e := errorf(http.StatusConflict, "You do not have the page for the new server yet | This console is away from the last step on, and the new server asks for the code on that page. | Download it first (createEmergencySheet)")
		if saved {
			e = errorf(http.StatusConflict, "Your page for the new server is out of date | Your DNS entries or the place of your backups changed since you saved it. | Download it again (createEmergencySheet)")
		}
		e.Code = "no-emergency-sheet"
		return e
	}
	return nil
}

// startMoveOut orders the move; the operator carries it out.
func (s *Server) startMoveOut(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	var in moveRequest
	if err := readJSON(r, &in); err != nil {
		return err
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	if !strings.EqualFold(strings.TrimSpace(in.Domain), cfg.Domain) {
		return errorf(http.StatusBadRequest, "That is not this cell's address | Typing it makes sure that the right cell moves. | Type %s and try again.", cfg.Domain)
	}
	in.Address = strings.TrimSpace(in.Address)
	if in.Address != "" {
		ip, err := netip.ParseAddr(in.Address)
		switch {
		case err != nil || !ip.Is4():
			return errorf(http.StatusBadRequest, "This is no server's address | It is four numbers with dots, such as 203.0.113.10. | Copy it from the page of your new server.")
		case in.Address == cfg.PublicAddress:
			return errorf(http.StatusBadRequest, "This is the address of the server you have now | The entries have to lead to the new one. | Copy the address from the page of your new server.")
		}
	}
	if run, err := s.outRun(ctx); err != nil {
		return err
	} else if run != nil && run.At != nil {
		return errorf(http.StatusConflict, "The cell is already moving | %s started it. | Watch how far it is (moveOutPlan)", run.By)
	}
	if err := s.noMove(ctx); err != nil {
		return err
	}
	affects(ctx, "cell/"+cfg.Domain)
	set := map[string]any{}
	for _, k := range cell.MoveRun {
		set[k] = nil
	}
	set[cell.MoveBy], set[cell.MoveAt] = c.Username, s.now().UTC().Format(time.RFC3339)
	if in.Address != "" {
		set[cell.MoveTo] = in.Address
	}
	if err := s.patchConfig(ctx, cell.MoveOut, set); err != nil {
		return err
	}
	return s.answerMove(ctx, w, http.StatusAccepted)
}

// stopMoveOut calls the move off: the cell goes on as before.
func (s *Server) stopMoveOut(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error { return s.callOffMove(ctx) })
	if err != nil {
		return err
	}
	return s.answerMove(ctx, w, http.StatusOK)
}

// callOffMove counts only if the move is still where it was read: the last
// step may begin in the same moment.
func (s *Server) callOffMove(ctx context.Context) error {
	cm, err := s.systemConfig(ctx, cell.MoveOut)
	if err != nil {
		return err
	}
	var run *outRun
	if cm != nil {
		run = readOutRun(cm.Data)
	}
	switch {
	case run == nil || run.At == nil:
		return errorf(http.StatusConflict, "Nothing is moving | The cell runs here as always.")
	case run.Step == cell.MoveStops:
		return errorf(http.StatusConflict, "It is too late to stop here | Everything is saved and this server stops within minutes. | To stay after all, run the installation command on this server: it comes back with all its data. The page for the new server names it.")
	}
	patch, err := json.Marshal(map[string]any{"metadata": map[string]any{"resourceVersion": cm.ResourceVersion},
		"data": map[string]any{cell.MoveStop: s.now().UTC().Format(time.RFC3339)}})
	if err != nil {
		return err
	}
	return s.Kube.Patch(ctx, cm, client.RawPatch(types.MergePatchType, patch))
}

func (s *Server) answerMove(ctx context.Context, w http.ResponseWriter, status int) error {
	f, err := s.outFacts(ctx, "move")
	if err != nil {
		return err
	}
	writeJSON(w, status, outPlan(f))
	return nil
}

// watchMoveOut follows a move closely and looks for a new one twice a minute.
func (s *Server) watchMoveOut(quiet *time.Time) func(context.Context) error {
	return func(ctx context.Context) error {
		if s.now().Before(*quiet) {
			return nil
		}
		cm, err := s.systemConfig(ctx, cell.MoveOut)
		if err != nil {
			return err
		}
		if cm == nil || cm.Data[cell.MoveAt] == "" {
			*quiet = s.now().Add(30 * time.Second)
			return nil
		}
		return s.followMoveOut(ctx, cm.Data)
	}
}

// followMoveOut does the API's part of a move: with the last step the entries
// of the company's connected zones lead to the new server.
func (s *Server) followMoveOut(ctx context.Context, d map[string]string) error {
	if d[cell.MoveStep] != cell.MoveStops || d[cell.MoveTo] == "" || d[cell.MoveNamed] != "" {
		return nil
	}
	if err := s.leadTo(ctx, d[cell.MoveTo]); err != nil {
		return err
	}
	return s.patchConfig(ctx, cell.MoveOut, map[string]any{cell.MoveNamed: "true"})
}

// movesAlong are the needed entries that lead to this server and move with it.
func movesAlong(needed []dnszone.Record, cfg cell.Config) []dnszone.Record {
	return slices.DeleteFunc(needed, func(r dnszone.Record) bool { return r.Type != "A" || r.Value != cfg.PublicAddress })
}

// leadTo points what the cell set in the company's connected zones at the
// server at address.
func (s *Server) leadTo(ctx context.Context, address string) error {
	zones, err := dnszone.LoadZones(ctx, s.Kube)
	if err != nil || len(zones) == 0 {
		return err
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	needed, err := dnszone.Needed(ctx, s.Kube)
	if err != nil {
		return err
	}
	managed, _, err := dnszone.LoadStatus(ctx, s.Kube)
	if err != nil {
		return err
	}
	needed = movesAlong(needed, cfg)
	for i := range needed {
		needed[i].Value = address
	}
	at, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	for _, st := range dnszone.Apply(at, dnszone.Plan(at, zones, needed, managed), dnszone.Step.Auto) {
		if st.Error != "" {
			// The page for the new server names every entry, and its installer
			// waits for them: the move does not stop over this.
			s.log().Info("the entries for the new server", "record", st.Key(), "error", st.Error)
		}
	}
	return nil
}
