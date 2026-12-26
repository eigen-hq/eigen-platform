package api

import (
	"context"
	"net/http"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Ending the cell from the console (E-1430). What stays is the one choice:
// the data on the server, so the installation command brings the cell back;
// only the backups, which bring it back on any server; or nothing. The API
// writes the order, the operator hands it to the server, and cell-remove
// there does what a person at the server's terminal would do with it.

// endWays is what cell-remove is told for each choice of what stays.
var endWays = map[string]string{"data": cell.EndKeepData, "backups": cell.EndPurge, "nothing": cell.EndPurgeBackups}

// endLate is how long an order may take to show: after it nobody carries it
// out any more (the cell-end pod in deploy/base/node-update.yaml).
const endLate = 40 * time.Minute

type endView struct {
	Domain string `json:"domain"`
	// Machines are the joined ones first, the server last.
	Machines []string `json:"machines"`
	// Backups is where the backups lie; empty without a target.
	Backups string `json:"backups,omitempty"`
	// Places are the other places with a copy of the backups, by title.
	Places  []string  `json:"places"`
	Exports int       `json:"exports"`
	Plan    *planView `json:"plan,omitempty"`
	// Command brings the cell back on its server while its data is there.
	Command string `json:"command"`
	// Ordered is an order under way.
	Ordered *endOrder `json:"ordered,omitempty"`
	// Failed says why the last order changed nothing.
	Failed *failedEnd `json:"failed,omitempty"`
}

type endOrder struct {
	Stays string    `json:"stays"`
	By    string    `json:"by"`
	At    time.Time `json:"at"`
}

type failedEnd struct {
	What string `json:"what" said:"platform"`
	Todo string `json:"todo" said:"platform"`
	Raw  string `json:"raw,omitempty"`
}

func (s *Server) endPlan(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, err := s.ending(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

func (s *Server) ending(ctx context.Context) (endView, error) {
	v := endView{Machines: []string{}, Places: []string{}, Command: "curl -fsSL " + cell.InstallerURL + " | bash"}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return v, err
	}
	v.Domain = cfg.Domain
	t, err := s.backupTarget(ctx)
	if err != nil {
		return v, err
	}
	if t.Configured {
		v.Backups = t.Where
	}
	for _, p := range t.Places {
		v.Places = append(v.Places, p.Title)
	}
	var exports cellv1.ExportList
	if err := s.Kube.List(ctx, &exports); err != nil {
		return v, err
	}
	mine := map[string]bool{}
	for _, e := range exports.Items {
		mine[e.Spec.Folder] = true
	}
	// Those an earlier installation of this cell left there count, too. A
	// target that does not answer keeps nobody from reading the rest.
	if t.Configured {
		look, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		if st, err := s.exportsStore(look); err == nil {
			folders, _ := st.Buckets(look)
			for _, f := range folders {
				if cell.ExportOf(f, cfg.Domain) {
					mine[f] = true
				}
			}
		}
	}
	v.Exports = len(mine)
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes); err != nil {
		return v, err
	}
	v.Machines = serverLast(nodes.Items)
	if v.Plan, _, err = s.hostPlan(ctx); err != nil {
		return v, err
	}
	cm, err := s.systemConfig(ctx, cell.CellEnd)
	if err != nil || cm == nil {
		return v, err
	}
	for stays, mode := range endWays {
		if at := momentOf(cm.Data["at"]); at != nil && mode == cm.Data["mode"] {
			v.Ordered = &endOrder{Stays: stays, By: cm.Data["by"], At: at.UTC()}
		}
	}
	failed := cm.Data["failed"]
	if v.Ordered != nil && s.now().Sub(v.Ordered.At) > endLate {
		v.Ordered, failed = nil, "late"
	}
	v.Failed = whyNotEnded(failed, cm.Data["raw"])
	return v, nil
}

// whyNotEnded says what kept cell-remove from it, in words for a person: all
// of these leave the cell as it was.
func whyNotEnded(reason, raw string) *failedEnd {
	f := &failedEnd{Raw: raw}
	switch reason {
	case "":
		return nil
	case cell.EndBusy:
		f.What = "The platform was updating itself just then. Nothing was removed."
		f.Todo = "Wait until the update is through, then end the cell again."
	case cell.EndElsewhere:
		f.What = "This cell's address leads to another server, which may be using the backups. Nothing was removed."
		f.Todo = "Let the backups stay: the cell here can go without them."
	case cell.EndStorage:
		f.What = "The storage did not delete all of the backups. The cell and its data are still here, part of the backups may be gone."
		f.Todo = "Look at the storage whether something protects them from being deleted, then try again. Or let the backups stay and delete them there yourself."
	default:
		f.What = "The server did not get to it. Nothing was removed."
		f.Todo = "Try again. If it stays like this, run sudo cell-remove on the server itself."
	}
	return f
}

type endRequest struct {
	Stays string `json:"stays"`
	// Domain is the cell's, typed by whoever ends it: nobody ends another
	// cell than the one they mean.
	Domain string `json:"domain"`
}

func (s *Server) endCell(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	var in endRequest
	if err := readJSON(r, &in); err != nil {
		return err
	}
	mode, ok := endWays[in.Stays]
	if !ok {
		return errorf(http.StatusBadRequest, "It is not clear what should stay | The cell can keep its data on the server, only its backups, or nothing. | Choose one of the three (endPlan) | raw: stays: %s", in.Stays)
	}
	v, err := s.ending(ctx)
	if err != nil {
		return err
	}
	switch {
	case v.Plan != nil:
		return errorf(http.StatusConflict, "%s runs this cell for you | The servers are theirs, and the cell ends with your plan. | End the plan there: %s", v.Plan.Name, v.Plan.URL)
	case v.Ordered != nil:
		return errorf(http.StatusConflict, "The cell is already ending | %s asked for it. | Wait a few minutes; this page goes away with the cell.", v.Ordered.By)
	case !strings.EqualFold(strings.TrimSpace(in.Domain), v.Domain):
		return errorf(http.StatusBadRequest, "That is not this cell's address | Typing it makes sure that the right cell ends. | Type %s and try again.", v.Domain)
	}
	affects(ctx, "cell/"+v.Domain)
	if err := s.patchConfig(ctx, cell.CellEnd, map[string]any{"mode": mode, "by": c.Username, "at": s.now().UTC().Format(time.RFC3339), "due": nil, "failed": nil, "raw": nil}); err != nil {
		return err
	}
	if v, err = s.ending(ctx); err != nil {
		return err
	}
	writeJSON(w, http.StatusAccepted, v)
	return nil
}
