package api

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
)

// extraView is a service that runs only where memory is left for it
// (E-700), as the operator last saw it.
type extraView struct {
	Name string `json:"name"`
	// Mode is the admin's setting.
	Mode  string `json:"mode"`
	Phase string `json:"phase"`
	// Chosen: an admin set the mode; else it follows from the apps.
	Chosen  bool       `json:"chosen,omitempty"`
	Since   *time.Time `json:"since,omitempty"`
	Need    int64      `json:"need,omitempty"`
	Free    int64      `json:"free,omitempty"`
	Machine string     `json:"machine,omitempty"`
	Why     string     `json:"why,omitempty" said:"platform"`
	// Apps use it too.
	Apps []scannerApp `json:"apps"`
}

// listExtras is what the cell runs only where memory is left for it, in the
// order it gets the room.
func (s *Server) listExtras(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	out, err := s.extras(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) extras(ctx context.Context) ([]extraView, error) {
	scan, err := cell.ReadScanState(ctx, s.Kube)
	if err != nil {
		return nil, err
	}
	states, err := cell.ReadExtras(ctx, s.Kube)
	if err != nil {
		return nil, err
	}
	settings := map[string]corev1.ConfigMap{}
	for _, name := range []string{cell.Scan, cell.Extras} {
		var cm corev1.ConfigMap
		if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: name}, &cm); client.IgnoreNotFound(err) != nil {
			return nil, err
		}
		settings[name] = cm
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return nil, err
	}
	scans, speaks := []scannerApp{}, []scannerApp{}
	for _, a := range apps.Items {
		x := scannerApp{App: a.Name, Title: cmp.Or(a.Spec.Title, a.Name)}
		if slices.Contains(scan.Apps, a.Name) {
			scans = append(scans, x)
		}
		if a.Spec.Needs.Speech {
			speaks = append(speaks, x)
		}
	}
	models, _, err := s.models(ctx)
	if err != nil {
		return nil, err
	}
	view := func(name, mode string, st cell.ExtraState, apps []scannerApp) extraView {
		v := extraView{Name: name, Mode: mode, Phase: st.Phase, Need: st.Need, Free: st.Free, Machine: st.Machine, Why: st.Why, Apps: apps}
		if !st.Since.IsZero() {
			v.Since = &st.Since
		}
		return v
	}
	out := make([]extraView, 0, 1+len(cell.ExtraServices))
	v := view(cell.MalwareScan, cmp.Or(settings[cell.Scan].Data[cell.ScanKey], cell.ScanAuto),
		cell.ExtraState{Phase: cmp.Or(scan.Phase, cell.ScanPhaseIdle), Since: scan.Since, Need: scan.Need, Free: scan.Free, Machine: scan.Machine, Why: scan.Why}, scans)
	v.Chosen = settings[cell.Scan].Data[cell.ScanKey] != ""
	out = append(out, v)
	for _, x := range cell.ExtraServices {
		st := states[x.Name]
		mode := cell.ExtraMode(settings[cell.Extras].Data[x.Name], len(speaks) > 0 && !cell.Spared(models.Ways, x.Name))
		if st.Phase == "" { // the operator has not looked yet
			st.Phase = cell.ScanPhaseStarting
			if mode == cell.ScanOff {
				st.Phase = cell.ScanPhaseOff
			}
		}
		v := view(x.Name, mode, st, speaks)
		v.Chosen = settings[cell.Extras].Data[x.Name] != ""
		out = append(out, v)
	}
	return out, nil
}

// setExtra is an admin's choice whether an extra runs. It lasts: neither an
// update nor the room changes it.
func (s *Server) setExtra(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Mode string `json:"mode"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name := r.PathValue("name")
	if name == cell.MalwareScan {
		return &Error{Status: http.StatusBadRequest, Msg: "The malware scan has its own setting", Next: []Step{{Text: "Set it under Malware protection.", Operation: "setMalwareScanner"}}}
	}
	if !slices.ContainsFunc(cell.ExtraServices, func(x struct{ Name, Service string }) bool { return x.Name == name }) {
		return errorf(http.StatusNotFound, "no extra %q: %s or %s", name, cell.VoiceInput, cell.ReadAloud)
	}
	if !slices.Contains([]string{cell.ScanAuto, cell.ScanOn, cell.ScanOff}, req.Mode) {
		return errorf(http.StatusBadRequest, "mode: auto, on or off")
	}
	if err := s.patchConfig(r.Context(), cell.Extras, map[string]string{name: req.Mode}); err != nil {
		return err
	}
	affects(r.Context(), name)
	actionDetail(r.Context(), name+": "+req.Mode)
	return s.listExtras(w, r, c)
}

// extraAway is why an extra does not answer: an admin switched it off, no
// machine has the room, or it starts. Nil when it should answer.
func (s *Server) extraAway(ctx context.Context, name, what, until string) *Error {
	states, err := cell.ReadExtras(ctx, s.Kube)
	if err != nil {
		return nil
	}
	st := states[name]
	// One an admin insists on starts as soon as a machine has the bytes.
	if st.Phase == cell.ScanPhaseStarting && st.Machine != "" && st.Free < st.Need {
		st.Phase = cell.ScanPhaseNoRoom
	}
	switch st.Phase {
	case cell.ScanPhaseOff:
		return &Error{Status: http.StatusServiceUnavailable, Code: name + "-off", Msg: what + " is off in this cell",
			Detail: "It runs once an admin switches it on. " + until,
			Next:   []Step{{Text: "Switch it on under Machines", Operation: "setExtra"}}}
	case cell.ScanPhaseNoRoom:
		return &Error{Status: http.StatusServiceUnavailable, Code: name + "-waits", Msg: what + " waits for a machine with room",
			Detail: fmt.Sprintf("It needs %s of memory, and %s; the most a machine has free is %s (%s). It starts by itself once there is room: add a machine, or remove an app nobody needs. %s",
				gib(st.Need), st.Why, health.Left(float64(st.Free)), st.Machine, until),
			Next: []Step{{Text: "See what helps under Machines", Operation: "listExtras"}}}
	case cell.ScanPhaseStarting:
		why := "It is ready in a few minutes."
		if st.Why != "" {
			why = "Not ready yet: " + st.Why + "."
		}
		return &Error{Status: http.StatusServiceUnavailable, Code: name + "-starts", Msg: what + " is starting",
			Detail: why + " " + until,
			Next:   []Step{{Text: "Try again in a few minutes."}}}
	}
	return nil
}
