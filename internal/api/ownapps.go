package api

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The own apps of people, as admins oversee them (E-500).

// ownPolicy says who may start own apps: admins, or everyone once the cell
// has every wall a member's app needs (E-191). Missing names the walls it
// lacks; while one is missing only admins may, whatever was set.
type ownPolicy struct {
	Who     string   `json:"who"`
	Missing []string `json:"missing"`
}

func (s *Server) ownPolicy(ctx context.Context) (ownPolicy, error) {
	p := ownPolicy{Who: "admins", Missing: []string{}}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return p, err
	}
	if m := cfg.AppsDomainProblem(); m != "" {
		p.Missing = append(p.Missing, m)
	}
	var cm corev1.ConfigMap
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.OwnAppsPolicy}, &cm); client.IgnoreNotFound(err) != nil {
		return p, err
	}
	if cm.Data["who"] == "everyone" && len(p.Missing) == 0 {
		p.Who = "everyone"
	}
	return p, nil
}

func (s *Server) setOwnPolicy(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Who string `json:"who"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if req.Who != "admins" && req.Who != "everyone" {
		return errorf(http.StatusBadRequest, "who: admins or everyone")
	}
	p, err := s.ownPolicy(r.Context())
	if err != nil {
		return err
	}
	if req.Who == "everyone" && len(p.Missing) > 0 {
		return errorf(http.StatusConflict, "everyone may start own apps once the cell has every wall they need; missing: %s", strings.Join(p.Missing, "; "))
	}
	cm := &corev1.ConfigMap{}
	cm.Namespace, cm.Name = cell.SystemNamespace, cell.OwnAppsPolicy
	if err := s.Kube.Patch(r.Context(), cm, client.RawPatch(types.MergePatchType, fmt.Appendf(nil, `{"data":{"who":%q}}`, req.Who))); err != nil {
		return err
	}
	p.Who = req.Who
	writeJSON(w, http.StatusOK, p)
	return nil
}

type ownAppView struct {
	Name  string    `json:"name"`
	Title string    `json:"title"`
	Owner string    `json:"owner"`
	Phase string    `json:"phase"`
	URL   string    `json:"url,omitempty"`
	Since time.Time `json:"since"`
	// Reaches is what it gets past its own walls, in plain words: the
	// internet, the models, a copy of company data.
	Reaches []string `json:"reaches"`
}

type ownAppsView struct {
	Policy ownPolicy `json:"policy"`
	// PerPerson is how many own apps one person runs at most.
	PerPerson int          `json:"perPerson"`
	Apps      []ownAppView `json:"apps"`
	// Spent is what each person's own apps spent on models this month, in
	// Currency; Limit what each may (0: no limit set).
	Spent    map[string]float64 `json:"spent"`
	Limit    float64            `json:"limit"`
	Currency string             `json:"currency"`
}

// listOwnApps shows admins every person's own apps, newest first, with what
// each reaches and what their owners spent.
func (s *Server) listOwnApps(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	p, err := s.ownPolicy(ctx)
	if err != nil {
		return err
	}
	var apps cellv1.AppList
	if err := s.Kube.List(ctx, &apps); err != nil {
		return err
	}
	b, err := s.budget(ctx)
	if err != nil {
		return err
	}
	sp, err := s.spent(ctx, b)
	if err != nil {
		return err
	}
	out := ownAppsView{Policy: p, PerPerson: ownAppsPerPerson, Apps: []ownAppView{}, Spent: map[string]float64{}, Limit: b.OwnApps, Currency: b.Currency}
	for _, a := range apps.Items {
		// Assistants show under Everyone's assistants (E-506).
		if !a.Spec.OwnTrial() {
			continue
		}
		v := ownAppView{Name: a.Name, Title: cmp.Or(a.Spec.Title, a.Name), Owner: a.Spec.Owner, Phase: string(a.Status.Phase), URL: a.Status.URL, Since: a.CreationTimestamp.UTC(), Reaches: []string{}}
		for _, g := range gains(a.Name, &a.Spec) {
			// What it runs is no way out of its walls.
			if g.Wide && !strings.HasPrefix(g.ID, "image/") && !slices.Contains(v.Reaches, g.Says) {
				v.Reaches = append(v.Reaches, g.Says)
			}
		}
		out.Apps = append(out.Apps, v)
		out.Spent[a.Spec.Owner] = sp.People[a.Spec.Owner]
	}
	slices.SortFunc(out.Apps, func(x, y ownAppView) int { return y.Since.Compare(x.Since) })
	writeJSON(w, http.StatusOK, out)
	return nil
}

// memberDeploys are the routes a person who is no admin calls to run an own
// app once everyone may (E-500). Deciding on malware, the manifest and the
// capabilities stay admins' and agents'.
var memberDeploys = map[string]bool{
	"GET /v0/deploys": true, "POST /v0/deploys": true, "POST /v0/deploys/upload": true,
	"GET /v0/deploys/{name}": true, "GET /v0/deploys/{name}/files": true, "GET /v0/deploys/{name}/tree": true,
	"POST /v0/deploys/{name}/start": true, "POST /v0/deploys/{name}/adjust": true, "POST /v0/deploys/{name}/allow": true,
	"POST /v0/deploys/{name}/cancel": true, "POST /v0/deploys/{name}/again": true,
	"PUT /v0/deploys/{name}/updates": true, "PUT /v0/deploys/{name}/credentials": true,
}

// memberMay lets a person who is no admin deploy once everyone may start
// own apps: their own deploys only, which start as own apps (startFits);
// GET /v0/deploys lists only theirs. Anything it cannot read refuses.
func (s *Server) memberMay(r *http.Request, c *Caller, rt route) bool {
	if !memberDeploys[rt.method+" "+rt.path] || c.Support != "" || c.Via == ViaApp || c.Role == RoleAgent {
		return false
	}
	if p, err := s.ownPolicy(r.Context()); err != nil || p.Who != "everyone" {
		return false
	}
	name := r.PathValue("name")
	if name == "" {
		return true
	}
	d, err := s.deploy(r.Context(), name)
	return err == nil && memberOwns(d, c)
}

// ownerMay lets a person remove an own app of theirs whatever their role
// and whoever may start own apps now (E-500): it takes only what is theirs.
// Signed in themselves: removing takes the app's data, which E-95 leaves to
// a person, never to their assistant or an app acting for them.
func (s *Server) ownerMay(r *http.Request, c *Caller, rt route) bool {
	if rt.method+" "+rt.path != "DELETE /v0/apps/{name}" || c.Support != "" || c.Via != "" || c.Role == RoleAgent {
		return false
	}
	app, err := s.app(r.Context(), r.PathValue("name"))
	return err == nil && app.Spec.Owner == c.Username && !app.Spec.IsAssistant()
}

// memberOwns is whether d is a deploy of c's own app, or not started yet.
func memberOwns(d *cellv1.Deploy, c *Caller) bool {
	return d.Spec.Requester.ID == c.ID && (d.Spec.Start == nil || d.Spec.Start.Mode == "personal")
}
