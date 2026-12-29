package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// What a browser that opens takes shows in the figures after a minute or two:
// until then its room is kept for it under browserRooms.
const (
	browserRooms = "browser-rooms"
	browserOpens = 3 * time.Minute
	// browserUsed is from when on a computer has more than its programs running.
	browserUsed = 250 << 20
)

// browserRoom says whether a browser may open on the assistant's computer now.
type browserRoom struct {
	Room bool `json:"room"`
	// Open is how many other computers on its machine have a browser open.
	Open int `json:"open"`
	// Elsewhere is whether another machine has the room this one lacks.
	Elsewhere bool `json:"elsewhere"`
}

// takeBrowserRoom keeps the room for a browser on the machine of the caller's
// assistant's computer, where there is some (E-1655). The computers reserve
// little, or a small server had no place for a second one; so who opens a
// browser asks first, or the machine stops one in the middle of its work.
func (s *Server) takeBrowserRoom(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	if c.Role == RoleAgent || agentOf(ctx) != nil || taskOf(ctx).Name != "" || c.Via == ViaApp || c.Support != "" {
		return talkRefused()
	}
	a, err := s.assistantOf(ctx, c.Username)
	if err != nil {
		return err
	}
	if a == nil || !a.DeletionTimestamp.IsZero() {
		return &Error{Status: http.StatusNotFound, Code: "no-assistant", Msg: "You have no assistant yet",
			Detail: "It waits until you want one.", Next: []Step{{Text: "Switch it on under Your assistant.", Operation: "switchOnAssistant"}}}
	}
	out, err := s.roomForBrowser(ctx, a)
	if err != nil {
		// Nobody knows better, so it opens as it always did.
		s.log().Warn("no figures to say whether a browser has room", "app", a.Name, "error", err)
		out = browserRoom{Room: true}
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) roomForBrowser(ctx context.Context, a *cellv1.App) (out browserRoom, err error) {
	pods, err := s.cellPods(ctx)
	if err != nil {
		return out, err
	}
	at := map[string]string{} // the machine of each app's computer
	for i := range pods {
		if app, ok := strings.CutPrefix(pods[i].Namespace, "app-"); ok && pods[i].DeletionTimestamp.IsZero() && strings.HasPrefix(pods[i].Name, cell.Computer+"-") {
			at[app] = pods[i].Spec.NodeName
		}
	}
	here := at[a.Name]
	if here == "" {
		return out, errors.New("its computer is on no machine")
	}
	_, used, err := s.nodesNow(ctx)
	if err != nil {
		return out, err
	}
	told, err := s.current(ctx, func(m map[string]string) string { return strings.TrimPrefix(m["namespace"], "app-") },
		`max by (namespace) (last_over_time(container_memory_working_set_bytes{namespace=~"app-.+",container="computer",pod=~"`+cell.Computer+`-.+"}[1m]))`)
	if err != nil {
		return out, err
	}
	var nodes corev1.NodeList
	if err := s.Kube.List(ctx, &nodes); err != nil {
		return out, err
	}
	said, err := cell.ReadMachines(ctx, s.Kube)
	if err != nil {
		return out, err
	}
	takes := func(app string) int64 { return max(0, cell.BrowserMemory-int64(told[0][app])) }
	now := s.now()
	err = s.shared().ChangeState(ctx, browserRooms, func(raw []byte) ([]byte, error) {
		until := map[string]time.Time{}
		if raw != nil {
			if err := json.Unmarshal(raw, &until); err != nil {
				return nil, err
			}
		}
		out = browserRoom{}
		open := map[string]int{}
		claimed := map[string]int64{}
		for app, node := range at {
			if app != a.Name && (told[0][app] > browserUsed || until[app].After(now)) {
				open[node]++
				claimed[node] += takes(app)
			}
		}
		known := false
		for i := range nodes.Items {
			n := &nodes.Items[i]
			u, ok := used[n.Name]
			if !ok {
				continue
			}
			size := n.Status.Capacity.Memory().Value()
			left := size - int64(u) - claimed[n.Name] - cell.MemoryLine(size)
			switch {
			case n.Name == here:
				known = true
				out.Room, out.Open = left >= takes(a.Name), open[n.Name]
			case cell.NodeReady(n) && !n.Spec.Unschedulable && cell.Allows(&a.Spec, n, said[n.Name]) && left >= cell.BrowserMemory:
				out.Elsewhere = true
			}
		}
		if !known {
			return nil, errors.New("no figures of its machine")
		}
		for app, t := range until {
			if !t.After(now) {
				delete(until, app)
			}
		}
		if out.Room {
			out.Elsewhere = false
			until[a.Name] = now.Add(browserOpens)
		}
		return json.Marshal(until)
	})
	return out, err
}
