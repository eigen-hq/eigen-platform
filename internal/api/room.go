package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/room"
)

// Whether something fits before anyone installs it, and what makes room when
// it does not (E-791). internal/room holds the rule; the operator asks it
// again when the install starts.

// roomWay is one way to make room, the recommended first.
type roomWay struct {
	// Kind: book, connect, pause, switchOff, clean or look.
	Kind string `json:"kind"`
	Text string `json:"text" said:"platform"`
	// Operation does it, to Target: an app or an extra.
	Operation string `json:"operation"`
	Target    string `json:"target,omitempty"`
	// Memory and Disk, in bytes: what a new machine must bring at least, or
	// what the way frees.
	Memory   int64   `json:"memory,omitempty"`
	Disk     int64   `json:"disk,omitempty"`
	Price    float64 `json:"price,omitempty"` // a month
	Currency string  `json:"currency,omitempty"`
}

type roomBytes struct {
	Memory int64  `json:"memory"`
	Disk   *int64 `json:"disk,omitempty"`
}

type roomCheck struct {
	// Size is what the machines have in all, Free what is left before any of
	// the wishes; the disk of Free is the most one disk takes.
	Size   roomBytes  `json:"size"`
	Free   roomBytes  `json:"free"`
	Wishes []room.Fit `json:"wishes"`
	Ways   []roomWay  `json:"ways"`
}

type roomRequest struct {
	Apps []struct {
		Catalog  string          `json:"catalog"`
		Name     string          `json:"name"`
		Manifest json.RawMessage `json:"manifest"`
		CopyOf   string          `json:"copyOf"`
	} `json:"apps"`
	Services []string `json:"services"`
}

// maxWishes is how many a question about room may name.
const maxWishes = 50

// roomNow are the machines with the room each has left.
func (s *Server) roomNow(ctx context.Context) (*room.Machines, error) {
	return room.Read(ctx, s.Kube, nil)
}

// judgeRoom answers whether apps and services fit, in their order.
func (s *Server) judgeRoom(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	var req roomRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if n := len(req.Apps) + len(req.Services); n == 0 || n > maxWishes {
		return errorf(http.StatusBadRequest, "Nothing to check, or too much at once | One question takes 1 to %d apps and services. | Name them in apps and services.", maxWishes)
	}
	var wishes []room.Wish
	for _, a := range req.Apps {
		given := 0
		for _, has := range []bool{a.Catalog != "", len(a.Manifest) > 0, a.CopyOf != ""} {
			if has {
				given++
			}
		}
		switch {
		case given != 1:
			return errorf(http.StatusBadRequest, "It is not clear which app is meant | Each one is from the catalog, brings its own description or is a copy of an app here. | Give one of the three. | raw: apps: catalog, manifest or copyOf")
		case a.CopyOf != "":
			app, err := s.app(ctx, a.CopyOf)
			if err != nil {
				return err
			}
			spec := app.CopySpec("", "-copy", "copy")
			wishes = append(wishes, room.Wish{Name: copyName(app.Name), Title: spec.Title, Spec: &spec})
		case a.Catalog != "":
			e, err := s.catalogEntry(a.Catalog)
			if err != nil {
				return err
			}
			wishes = append(wishes, room.Wish{Name: cmp.Or(a.Name, e.Name), Title: e.Spec.Title, Spec: &e.Spec})
		default:
			var spec cellv1.AppSpec
			if err := readManifest(a.Manifest, &spec); err != nil {
				return err
			}
			wishes = append(wishes, room.Wish{Name: a.Name, Title: spec.Title, Spec: &spec})
		}
	}
	services, err := s.serviceWishes(ctx, req.Services)
	if err != nil {
		return err
	}
	m, err := s.roomNow(ctx)
	if err != nil {
		return err
	}
	out := roomCheck{}
	var of *cellv1.AppSpec // what is free for a copy is less
	if len(wishes) == 1 {
		of = wishes[0].Spec
	}
	out.Size.Memory, out.Free.Memory = m.Size(), m.Free(of)
	if d, ok := m.Disk(); ok {
		var size int64
		disks, _ := s.disks(ctx)
		for _, x := range disks {
			size += x.Size
		}
		out.Size.Disk, out.Free.Disk = &size, &d
	}
	before := m.Clone()
	wishes = append(wishes, services...)
	out.Wishes = m.Judge(wishes...)
	if out.Ways, err = s.ways(ctx, before, wishes, out.Wishes); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// mailService asks for the cell's own mail server, which is no extra: it runs
// once something needs it (E-797).
const mailService = "mail"

var mailWish = room.Wish{Name: mailService, Title: "Mail server", Mail: true}

// serviceWishes are the cell's own services by name, as wishes.
func (s *Server) serviceWishes(ctx context.Context, names []string) ([]room.Wish, error) {
	if len(names) == 0 {
		return nil, nil
	}
	list, err := s.extras(ctx)
	if err != nil {
		return nil, err
	}
	var out []room.Wish
	for _, name := range names {
		if name == mailService {
			o, err := s.ownMail(ctx)
			if err != nil {
				return nil, err
			}
			if o == nil {
				return nil, &Error{Status: http.StatusConflict, Code: "mail-none", Msg: "This cell has no mail server of its own",
					Detail: "It was installed to send through another one.", Next: []Step{{Text: "Send through a mailbox you have.", Operation: "setMail"}}}
			}
			out = append(out, mailWish)
			continue
		}
		i := slices.IndexFunc(list, func(x extraView) bool { return x.Name == name })
		if i < 0 {
			return nil, errorf(http.StatusBadRequest, "The cell has no service called %s | It knows voice input, reading aloud, the malware scan and its mail server. | Pick one of them. | raw: GET /v0/extras, or mail", name)
		}
		out = append(out, serviceWish(list[i]))
	}
	return out, nil
}

func serviceWish(x extraView) room.Wish {
	return room.Wish{Name: x.Name, Title: extraTitles[x.Name], Service: x.Need, Runs: !slices.Contains([]string{cell.ScanPhaseOff, cell.ScanPhaseIdle, cell.ScanPhaseNoRoom}, x.Phase)}
}

// extraTitles are the extras as people call them.
var extraTitles = map[string]string{cell.VoiceInput: "Voice input", cell.ReadAloud: "Reading aloud", cell.MalwareScan: "Malware scan"}

// ways are what makes room for the wishes that do not fit on m, the machines
// before any of them; none when all do. More machine comes first, since it
// takes nothing from anyone.
func (s *Server) ways(ctx context.Context, m *room.Machines, wishes []room.Wish, fits []room.Fit) ([]roomWay, error) {
	out := []roomWay{}
	need, disk := lacks(fits)
	first := slices.ContainsFunc(fits, func(f room.Fit) bool { return f.Code == room.FirstMachine })
	if need == nil && !first {
		if s.Join != nil && slices.ContainsFunc(fits, func(f room.Fit) bool { return f.Code == room.Placement }) {
			out = append(out, roomWay{Kind: "connect", Text: "Connect a server it can run on", Operation: "createJoin"})
		}
		return out, nil
	}
	if need != nil && s.Join != nil {
		size := health.Size(float64(need.Memory)) + " of memory"
		if disk {
			size += " and " + health.Size(float64(need.Disk)) + " of disk"
		}
		h, err := s.host(ctx)
		if err != nil {
			return nil, err
		}
		if h != nil {
			way := roomWay{Kind: "book", Text: "Book one more machine", Operation: "bookMachine", Memory: need.Memory, Disk: need.Disk}
			if o := h.profile.Machine; o.Price > 0 {
				way.Price, way.Currency = o.Price, o.Currency
				way.Text += fmt.Sprintf(", from about %.2f %s a month", o.Price, o.Currency)
			}
			out = append(out, way)
		}
		out = append(out, roomWay{Kind: "connect", Text: "Connect a server of your own with at least " + size, Operation: "createJoin", Memory: need.Memory, Disk: need.Disk})
	}
	if disk {
		return append(out, roomWay{Kind: "clean", Text: "See what fills the disks", Operation: "getStorage"}), nil
	}
	step := slices.ContainsFunc(wishes, func(w room.Wish) bool { return w.Step > 0 })
	helps := func(name string) bool {
		return !slices.ContainsFunc(m.Without(name).Judge(wishes...), func(f room.Fit) bool { return f.Fits == room.No && f.Code != room.Placement })
	}
	for name, n := range m.Extras() {
		// Of itself an extra makes way for an app, not for a step of an install.
		if (m.Insists(name) || step) && helps(name) {
			out = append(out, roomWay{Kind: "switchOff", Text: "Switch off " + strings.ToLower(cmp.Or(extraTitles[name], name)), Operation: "setExtra", Target: name, Memory: n})
		}
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	uses, only := m.Uses(), taskOf(ctx).only() // a task about one app reads no other
	// The two smallest that are enough; never a person's own app, a copy
	// or a database, which cannot be paused (E-569).
	slices.SortFunc(apps.Items, func(a, b cellv1.App) int {
		return cmp.Or(cmp.Compare(uses[a.Name], uses[b.Name]), cmp.Compare(a.Name, b.Name))
	})
	// Nobody opens a copy to stop the app it is of.
	original := func(name string) bool {
		return slices.ContainsFunc(wishes, func(w room.Wish) bool { return w.Spec != nil && w.Spec.CopyOf != nil && w.Spec.CopyOf.App == name })
	}
	found := 0
	for _, a := range apps.Items {
		if found == 2 {
			break
		}
		if only != "" && a.Name != only || a.Spec.Owner != "" || a.Spec.CopyOf != nil || original(a.Name) || a.Spec.Source.Image == nil && a.Spec.Source.Helm == nil || uses[a.Name] == 0 || !helps(a.Name) {
			continue
		}
		title := cmp.Or(a.Spec.Title, a.Name)
		out = append(out, roomWay{Kind: "pause", Text: fmt.Sprintf("Pause %s while nobody needs it. Its data stays, and it frees %s", title, health.Size(float64(uses[a.Name]))),
			Operation: "updateApp", Target: a.Name, Memory: uses[a.Name]})
		found++
	}
	if step && len(out) == 0 {
		// None is enough alone, several may be.
		out = append(out, roomWay{Kind: "look", Text: "See what uses the memory", Operation: "listNodes"})
	}
	return out, nil
}

// machineItself is what a new machine needs for its own part of the cell.
const machineItself = 1 << 30

// lacks is the least one more machine must bring for the wishes that do not
// fit, nil when more machine does not help or nothing lacks; disk tells that
// disk is what lacks.
func lacks(fits []room.Fit) (need *health.Addition, disk bool) {
	var memory, space int64
	for _, f := range fits {
		if f.Fits != room.No || f.Code == room.Placement || f.Code == room.FirstMachine {
			continue
		}
		memory, space, disk = memory+f.Memory, space+f.Disk, disk || f.Code == room.Disk
	}
	if memory+space == 0 {
		return nil, false
	}
	up := func(n float64) int64 { return int64(math.Ceil(n/(1<<30))) << 30 }
	need = &health.Addition{Memory: up(float64(memory)/health.Busy + machineItself)}
	if space > 0 {
		need.Disk = up(float64(space) / 0.75) // Longhorn's line
	}
	return need, disk
}

// roomForInstall refuses an install that does not fit (E-791), with why and
// what makes room; with wait one that lacks only room is let through, once.
func (s *Server) roomForInstall(ctx context.Context, name string, spec *cellv1.AppSpec, wait bool) error {
	var changes cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &changes); err != nil {
		return err
	}
	for _, c := range changes.Items {
		if c.Spec.App == name && c.Spec.Approval.Decision != "Rejected" && c.Status.Phase == cellv1.RunPending && c.Status.Code == cellv1.CodeNoRoom {
			return &Error{Status: http.StatusConflict, Code: "already-waits", Msg: cmp.Or(spec.Title, name) + " already waits for room", Detail: "It installs by itself once there is room.",
				Next: []Step{{Text: "To try something else, call the waiting install off first.", Operation: "rejectChange"}}, Evidence: "/v0/changes/" + c.Name}
		}
	}
	m, err := s.roomNow(ctx)
	if err != nil {
		return err
	}
	wish := room.Wish{Name: name, Title: cmp.Or(spec.Title, name), Spec: spec}
	before := m.Clone()
	fits := m.Judge(wish)
	f := fits[0]
	if f.Fits != room.No {
		return nil
	}
	if f.Code == room.Placement {
		return &Error{Status: http.StatusConflict, Code: "no-machine", Msg: wish.Title + " runs on none of your machines", Detail: f.Why + " Nothing was installed.",
			Next: []Step{{Text: "Connect a server it can run on.", Operation: "createJoin"}}}
	}
	if wait {
		return nil
	}
	ways, err := s.ways(ctx, before, []room.Wish{wish}, fits)
	if err != nil {
		return err
	}
	e := noRoom("There is no room for "+wish.Title+" yet", f.Why+" Nothing was installed.", ways)
	again := "installApp"
	if spec.CopyOf != nil {
		again = "copyApp"
	}
	e.Next = append(e.Next, Step{Text: "Or let it wait: it starts by itself once there is room.", Operation: again})
	return e
}

// stepRoom is what the step of d that waits for memory lacks on the first
// machine, and what makes room (E-912); nil when it waits for none. Which
// apps could pause is an admin's to know and to do.
func (s *Server) stepRoom(ctx context.Context, c *Caller, d *cellv1.Deploy) (*roomCheck, error) {
	if d.Status.NeedsMemory == 0 {
		return nil, nil
	}
	m, err := s.roomNow(ctx)
	if err != nil {
		return nil, err
	}
	name := d.Status.Name
	if d.Spec.Start != nil {
		name = d.Spec.Start.Name
	}
	wishes := []room.Wish{{Name: cmp.Or(name, d.Name), Step: d.Status.NeedsMemory}}
	out := &roomCheck{Ways: []roomWay{}}
	out.Size.Memory, _ = m.First()
	out.Free.Memory, _ = m.ForStep(0)
	before := m.Clone()
	if out.Wishes = m.Judge(wishes...); out.Wishes[0].Fits != room.No || c.Role != RoleAdmin && c.Role != RoleAgent {
		return out, nil
	}
	out.Ways, err = s.ways(ctx, before, wishes, out.Wishes)
	return out, err
}

// noRoom is the refusal of what does not fit, with what makes room.
func noRoom(msg, why string, ways []roomWay) *Error {
	e := &Error{Status: http.StatusConflict, Code: cellv1.CodeNoRoom, Msg: msg, Detail: why, Ways: ways}
	for _, w := range ways {
		e.Next = append(e.Next, Step{Text: w.Text + ".", Operation: w.Operation})
	}
	return e
}

// waitingNeed is what one more machine must bring for the installs that wait
// for room, and which app waits; nil when none does. helped leaves out those
// a machine was booked for already.
func (s *Server) waitingNeed(ctx context.Context, helped func(cellv1.ChangeRequest) bool) (*health.Addition, string, error) {
	var changes cellv1.ChangeRequestList
	if err := s.Kube.List(ctx, &changes); err != nil {
		return nil, "", err
	}
	wishes := room.Waiting(slices.DeleteFunc(slices.Clone(changes.Items), helped))
	if len(wishes) == 0 {
		return nil, "", nil
	}
	m, err := s.roomNow(ctx)
	if err != nil {
		return nil, "", err
	}
	fits := m.Judge(wishes...)
	need, _ := lacks(fits)
	if need == nil {
		return nil, "", nil
	}
	var names []string
	for _, f := range fits {
		if f.Fits == room.No && f.Code != room.FirstMachine {
			names = append(names, cmp.Or(f.Title, f.Name))
		}
	}
	verb := " waits for room."
	if len(names) > 1 {
		verb = " wait for room."
	}
	return need, cell.AndList(names) + verb, nil
}

// more is the larger of two needs, part by part.
func more(a, b *health.Addition) *health.Addition {
	if a == nil || b == nil {
		if a == nil {
			return b
		}
		return a
	}
	return &health.Addition{Memory: max(a.Memory, b.Memory), CPU: max(a.CPU, b.CPU), Disk: max(a.Disk, b.Disk)}
}
