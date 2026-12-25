package controller

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// askRights asks an admin, once and in words, whether an app may do what the
// version it runs could do more than it is allowed (E-1170): a change that
// waits for a yes while the app works on without it. The question is named
// after what it asks, so one answered with no does not come again; one the
// catalog or the app has moved past goes unanswered.
func (u *Updater) askRights(ctx context.Context, now time.Time) error {
	entries, err := followedEntries(ctx, u.Reader, u.Catalog, now)
	if err != nil {
		return err
	}
	var apps cellv1.AppList
	var changes cellv1.ChangeRequestList
	var deploys cellv1.DeployList
	for _, l := range []client.ObjectList{&apps, &changes, &deploys} {
		if err := u.Client.List(ctx, l); err != nil {
			return err
		}
	}
	titles := map[string]string{}
	for _, a := range apps.Items {
		titles[a.Name] = cmp.Or(a.Spec.Title, a.Name)
	}
	for i := range apps.Items {
		app := &apps.Items[i]
		if app.Spec.Owner != "" || app.Spec.CopyOf != nil || !app.DeletionTimestamp.IsZero() || app.Status.Phase != cellv1.PhaseReady {
			continue
		}
		entry := cell.CatalogOf(app, deploys.Items, entries)
		if entry == nil || entry.Spec.Version != app.Spec.Version {
			continue // its update comes first
		}
		// Another app counts once it is there.
		entry.Spec.Access.AppTools = slices.DeleteFunc(slices.Clone(entry.Spec.Access.AppTools), func(t cellv1.AppTools) bool { return titles[t.App] == "" })
		cr, err := rightsChange(app, cell.NewRights(app, entry, deploys.Items, changes.Items), titles)
		if err != nil {
			return err
		}
		asked := false
		for j := range changes.Items {
			old := &changes.Items[j]
			switch {
			case old.Spec.App != app.Name || old.Labels[cell.LabelNewRights] == "":
			case cr != nil && old.Name == cr.Name:
				asked = true
			case old.Spec.Approval.Decision == "" && !old.Status.Phase.Ended():
				if err := u.Client.Delete(ctx, old, client.Preconditions{ResourceVersion: &old.ResourceVersion}); client.IgnoreNotFound(err) != nil && !apierrors.IsConflict(err) {
					return err
				}
			}
		}
		if cr == nil || asked {
			continue
		}
		if err := u.Client.Create(ctx, cr); err != nil && !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("asking what %s may do: %w", app.Name, err)
		}
	}
	return nil
}

// rightsChange is the question whether app may have what patch gives it, nil
// for none. It is pinned to no revision: the yes is, to the app as the admin
// saw it.
func rightsChange(app *cellv1.App, patch json.RawMessage, titles map[string]string) (*cellv1.ChangeRequest, error) {
	if patch == nil {
		return nil, nil
	}
	spec := cellv1.ChangeRequestSpec{App: app.Name, Action: actionUpdate, Risk: "medium", Patch: &apiextensionsv1.JSON{Raw: patch},
		Requester: cellv1.Requester{Kind: "Operator", Name: operatorName}, Approval: cellv1.Approval{Required: true}}
	next, _, err := spec.Next(app)
	if err != nil {
		return nil, err
	}
	title := titles[app.Name]
	spec.Reason = fmt.Sprintf("The version of %s that runs now could do more if you allow it: %s.", title, cell.AndList(moreRights(app, next, titles)))
	return &cellv1.ChangeRequest{Spec: spec, ObjectMeta: metav1.ObjectMeta{
		Name:   fmt.Sprintf("rights-%s-%x", app.Name, sha256.Sum256(append([]byte(app.UID), patch...)))[:len("rights-"+app.Name)+11],
		Labels: map[string]string{cell.LabelNewRights: "true"},
		Annotations: map[string]string{cellv1.AnnotationAppUID: string(app.UID),
			cellv1.AnnotationWhyPerson: "only a person lets an app do more than before. Until you say yes, " + title + " works on without it"},
	}}, nil
}

// moreRights says what next lets the app do that it may not do now.
func moreRights(app *cellv1.App, next cellv1.AppSpec, titles map[string]string) []string {
	cur := app.Spec
	next.Source = cur.Source
	var says, tools []string
	for _, t := range next.Access.AppTools {
		if cellv1.GrantsAppTools(cur.Access, cellv1.Access{AppTools: []cellv1.AppTools{t}}) != "" {
			tools = append(tools, cmp.Or(titles[t.App], t.App))
		}
	}
	if len(tools) > 0 {
		says = append(says, "it uses "+cell.AndList(tools)+" in the name of the person who works with it")
	}
	for _, o := range next.Needs.Outbound {
		if !slices.ContainsFunc(cur.Needs.Outbound, func(c cellv1.Outbound) bool { return c.Port == o.Port && c.Address == o.Address }) {
			says = append(says, "it reaches "+cmp.Or(o.Purpose, o.Address, fmt.Sprintf("port %d", o.Port))+" outside the cell")
		}
	}
	_, kinds := cellv1.Widens(app.Name, cur, next)
	says = append(says, kinds...)
	if cellv1.AddsTraces(&cur, &next) {
		says = append(says, "it reads what people and agents write to each other")
	}
	if cellv1.AddsCommandRules(&cur, &next) {
		says = append(says, "agents run more of its own commands without asking")
	}
	if cellv1.SetsReset(&cur, &next) {
		says = append(says, "it makes a new admin password in another way")
	}
	return says
}
