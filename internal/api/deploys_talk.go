package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An install someone asks for in a conversation (E-895). Reading and building
// take minutes, so the deploy keeps the conversation it came from and the
// platform wakes its agent there: once it is read, when it waits for
// something, and when it runs or failed. "Install that" is the yes to all of
// it, as far as it opens nothing the person did not name.

// talkAnnotation names the conversation a deploy was asked for in, and
// toldAnnotation the news of it that the conversation heard last.
var (
	talkAnnotation = cellv1.GroupVersion.Group + "/conversation"
	toldAnnotation = cellv1.GroupVersion.Group + "/told"
)

// installs asks for an app to be put in place or brought up to date.
var installs = anyOf(`install installs installing deploy deploys deploying run start launch update upgrade setup set
	installier\p{L}* deploy\p{L}* starte\p{L}* start aktualisier\p{L}* einricht\p{L}* richte\p{L}* bereitstell\p{L}* stell\p{L}* nimm`)

// talkOf is the conversation task name belongs to: the task itself or the
// one its agent was asked from; "" for none and for a packer's task, which a
// deploy opened.
func (s *Server) talkOf(ctx context.Context, name string) (string, error) {
	for name != "" {
		var t cellv1.Task
		if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
			return "", client.IgnoreNotFound(err)
		}
		if t.Labels[cellv1.LabelDeploy] != "" {
			return "", nil
		}
		if t.Spec.Parent == "" {
			return name, nil
		}
		name = t.Spec.Parent
	}
	return "", nil
}

// keepTalk notes on d the conversation whose agent makes this call.
func (s *Server) keepTalk(ctx context.Context, d *cellv1.Deploy) error {
	talk, err := s.talkOf(ctx, agentsTask(ctx))
	if err == nil && talk != "" {
		metav1.SetMetaDataAnnotation(&d.ObjectMeta, talkAnnotation, talk)
	}
	return err
}

// deployHere tells whether deploy name was asked for in the conversation of
// task.
func (s *Server) deployHere(ctx context.Context, name, task string) (*cellv1.Deploy, bool, error) {
	if name == "" || task == "" {
		return nil, false, nil
	}
	var d cellv1.Deploy
	if err := s.Kube.Get(ctx, client.ObjectKey{Name: name}, &d); err != nil {
		return nil, false, client.IgnoreNotFound(err)
	}
	if d.Annotations[talkAnnotation] == "" {
		return &d, false, nil
	}
	talk, err := s.talkOf(ctx, task)
	return &d, talk == d.Annotations[talkAnnotation], err
}

// changeHere tells whether change cr came up in task: its agent proposed it,
// or it installs what the person asked for there.
func (s *Server) changeHere(ctx context.Context, cr *cellv1.ChangeRequest, task string) (bool, error) {
	if cr.Spec.Task == task {
		return true, nil
	}
	_, here, err := s.deployHere(ctx, cr.Labels[cellv1.LabelDeploy], task)
	return here, err
}

// groupsAsked tells whether groups are the ones the request names: no other
// one opens the app, and none it names is missing, as "only for HR" would
// open it to everyone then.
func (s *Server) groupsAsked(ctx context.Context, q request, groups []string) (bool, error) {
	known, err := s.known(ctx)
	if err != nil {
		return false, err
	}
	named := func(g string) bool {
		ways, _ := known.of(g)
		return q.names(append(ways, g)...)
	}
	if slices.ContainsFunc(groups, func(g string) bool { return !named(g) }) {
		return false, nil
	}
	all, err := s.Identity.ListGroups(ctx)
	if err != nil {
		return false, identityError(err)
	}
	for _, g := range all {
		if named(g.Name) && !slices.Contains(groups, g.Name) {
			return false, nil
		}
	}
	return true, nil
}

// startAsked tells whether request q is the yes to start a deploy of its
// conversation: it asks to install it or names the app, and the start opens
// nothing it does not name.
func (s *Server) startAsked(ctx context.Context, q request, p *planOperation) (bool, error) {
	_, here, err := s.deployHere(ctx, p.Path["name"], taskOf(ctx).Name)
	if err != nil || !here {
		return false, err
	}
	raw, err := json.Marshal(p.Body)
	if err != nil {
		return false, err
	}
	var req startRequest
	if json.Unmarshal(raw, &req) != nil || !installs.MatchString(spoken(q.Words)) && !q.names(req.Name) {
		return false, nil
	}
	if set := req.Setup; set != nil {
		if set.Login == "none" || len(set.Ports) > 0 || len(set.Hosts) > 0 || req.Mode == "personal" && set.Internet != nil && set.Internet.Use {
			return false, nil
		}
		// Where its settings have it write to is named like any address
		// (E-862).
		app := cellv1.AppSpec{Source: cellv1.Source{Image: &cellv1.ImageSource{}}}
		set.Apply(&app)
		if ok, err := s.namesAll(ctx, q, cellv1.SettingsReach(cellv1.AppSpec{}, app)); err != nil || !ok {
			return false, err
		}
	}
	return s.groupsAsked(ctx, q, req.Groups)
}

// comesAlong tells whether what change cr runs is what deploy d brings: the
// rules read it from the source, or a person wrote it. What an agent wrote
// runs an image of that source or one they named; any other one a person sees
// first.
func (q request) comesAlong(d *cellv1.Deploy, cr *cellv1.ChangeRequest, cur, next cellv1.AppSpec) bool {
	if cr.Spec.Requester.Kind != "Agent" {
		return true
	}
	its := itsImages(d, cr.Spec.App)
	runs, _ := cellv1.Widens(cr.Spec.App, cellv1.AppSpec{Source: cur.Source}, cellv1.AppSpec{Source: next.Source})
	return q.opens(slices.DeleteFunc(runs, func(ref string) bool { return slices.Contains(its, repo(ref)) }), nil)
}

// installAsked tells whether request q is the yes to change cr, which a
// deploy of its conversation prepared: the person sees what the app gets
// only where it gets more than an app asked for like this may have.
func (s *Server) installAsked(ctx context.Context, q request, cr *cellv1.ChangeRequest, app *cellv1.App) (bool, error) {
	d, here, err := s.deployHere(ctx, cr.Labels[cellv1.LabelDeploy], taskOf(ctx).Name)
	if err != nil || !here || lasts(cr.Spec) {
		return false, err
	}
	next, writes, err := cr.Spec.Next(app)
	if err != nil || !writes {
		return false, nil
	}
	if !installs.MatchString(spoken(q.Words)) && !q.about(cr.Spec.App, next.Title) {
		return false, nil
	}
	// A new app starts from its own sign-in, behind which it opens nothing.
	cur := cellv1.AppSpec{Access: cellv1.Access{Auth: next.Access.Auth, Reach: next.Access.Reach, Port: next.Access.Port, Service: next.Access.Service}}
	if app != nil {
		cur = app.Spec
	} else if next.Open() {
		return false, nil
	}
	if !q.comesAlong(d, cr, cur, next) {
		return false, nil
	}
	cur.Source = next.Source // what it runs is what they asked for
	if next.Owner == "" && cur.Internet() || app == nil && !next.HoldsCopy() {
		cur.Needs.Internet = next.Needs.Internet // a new app reaches it unless told otherwise (E-1670)
	}
	if cellv1.AddsMailboxes(&cur, &next) || cellv1.AddsTraces(&cur, &next) || cellv1.AddsModelTraces(&cur, &next) || cellv1.ReadsMore(&cur, &next) {
		return false, nil
	}
	groups := next.Access.Groups
	next.Access.Groups = cur.Access.Groups
	named, kinds := cellv1.Widens(cr.Spec.App, cur, next)
	if len(kinds) > 0 || !q.opens(named, nil) {
		return false, nil
	}
	if app != nil && slices.Equal(groups, cur.Access.Groups) {
		return true, nil
	}
	return s.groupsAsked(ctx, q, groups)
}

// deployNews is what the conversation of d hears of where it stands, "" for
// nothing; ends says that nothing comes after it, and awaited that its
// person waits for it.
func deployNews(d *cellv1.Deploy) (text string, awaited, ends bool) {
	name, app := d.Name, cmp.Or(d.Status.App, d.Status.Name)
	if st := d.Spec.Start; st != nil {
		app = st.Name
	}
	about := func(is string) string { return fmt.Sprintf("The install of %s (deploy %s) %s.", app, name, is) }
	said := ""
	if d.Status.Summary != "" {
		said = "\n\n" + asData(oneLine(d.Status.Summary, 600))
	}
	switch d.Status.Stage {
	case cellv1.DeployUnderstood:
		if d.Spec.Start != nil {
			return "", false, false
		}
		if open := d.Status.Malware.Open(d.Accepts()); len(open) > 0 {
			return about("stands still: it brings "+open[0].Name+", which is known to be malicious") +
				"\n\nDo not start it. Tell the person what this means and recommend one way on.", true, false
		}
		return about("is read") + said + "\n\nStart it now with startDeploy: the name and the groups they gave, else the name above, and mode company unless they want it for themselves alone. Their asking for it is the yes: pass their whole message as askedFor and do not ask again. " +
			"If one thing is missing that only they know, ask for that. You hear here how it goes on: never ask them to write to you for it.", false, false
	case cellv1.DeployWaitingForYou:
		return about("waits for the person") + said + "\n\n" + asData(oneLine(d.Status.Question, 600)) +
			"\n\nTell them in one sentence what is missing and where they give it. A password goes into its field on the install's page, never into this conversation.", true, false
	case cellv1.DeployWaitingForApproval:
		return about("is prepared as change "+d.Status.Change) +
			"\n\nIf they asked for it, that is the yes: call approveChange for this change with their whole message as askedFor, and with the revision if getChange gives one. If it still waits after that, say what the app would get that they did not ask for, another image by its name too (getChange), and ask them for a yes right here. " + theyDecide, false, false
	case cellv1.DeployReady:
		at := ""
		if d.Status.URL != "" {
			at = " at " + d.Status.URL
		}
		return about("is done: it runs"+at) + "\n\nTell them, with the address and who can open it.", true, true
	case cellv1.DeployFailed:
		return about("did not work") + said + "\n\nFind out why, solve what you can and tell them what happened and how it goes on.", true, true
	case cellv1.DeployCancelled:
		return "", false, true
	}
	return "", false, false
}

// goesOn is what the agent of the conversation d was asked for in reads
// beside where it stands (E-943): that it is woken, and what is the yes. From
// a stage alone, such as WaitingForApproval, it would tell the person that an
// admin has to approve what they asked for. "" for everyone else.
func (s *Server) goesOn(ctx context.Context, d *cellv1.Deploy) (string, error) {
	_, here, err := s.deployHere(ctx, d.Name, agentsTask(ctx))
	if err != nil || !here || d.Spec.Cancelled || d.Status.Stage == cellv1.DeployCancelled {
		return "", err
	}
	if text, _, _ := deployNews(d); text != "" {
		return text, nil
	}
	once := "it runs or needs something"
	if d.Spec.Start == nil {
		once = "it is read, and start it then"
	}
	return "It is under way, and the platform wakes you here once " + once + ". Their asking for it was the yes to all of it: say what happens now, and name no approval, no start and no admin it waits for.", nil
}

// viewHere is d as c reads it, with how it goes on.
func (s *Server) viewHere(ctx context.Context, c *Caller, d *cellv1.Deploy) (deployView, error) {
	v := s.viewDeployFor(ctx, c, d)
	var err error
	v.GoesOn, err = s.goesOn(ctx, d)
	return v, err
}

// tellDeploys wakes the conversations deploys were asked for in with where
// those stand, each once.
func (s *Server) tellDeploys(ctx context.Context) error {
	var all cellv1.DeployList
	if err := s.Kube.List(ctx, &all); err != nil {
		return err
	}
	var errs []error
	for i := range all.Items {
		d := &all.Items[i]
		if d.Annotations[talkAnnotation] == "" {
			continue
		}
		text, awaited, ends := deployNews(d)
		if text == "" && !ends || text != "" && d.Annotations[toldAnnotation] == cell.NewsID(text) {
			continue
		}
		errs = append(errs, s.tellDeploy(ctx, d, text, awaited, ends))
	}
	return errors.Join(errs...)
}

func (s *Server) tellDeploy(ctx context.Context, d *cellv1.Deploy, text string, awaited, ends bool) error {
	mark := func(over bool) error {
		return retry.RetryOnConflict(retry.DefaultRetry, func() error {
			var now cellv1.Deploy
			if err := s.Kube.Get(ctx, client.ObjectKeyFromObject(d), &now); err != nil {
				return client.IgnoreNotFound(err)
			}
			metav1.SetMetaDataAnnotation(&now.ObjectMeta, toldAnnotation, cell.NewsID(text))
			if over {
				delete(now.Annotations, talkAnnotation)
				delete(now.Annotations, toldAnnotation)
			}
			return s.Kube.Update(ctx, &now)
		})
	}
	if text == "" {
		return mark(true)
	}
	talk := d.Annotations[talkAnnotation]
	release, err := s.claim(ctx, talk)
	if err != nil {
		return nil // being answered right now: the next round
	}
	defer release()
	// As it is now: another API may have told it since.
	var now cellv1.Deploy
	if err := s.Kube.Get(ctx, client.ObjectKeyFromObject(d), &now); err != nil {
		return client.IgnoreNotFound(err)
	}
	if now.ResourceVersion != d.ResourceVersion {
		return nil
	}
	t, err := s.task(ctx, talk)
	var e *Error
	switch {
	case errors.As(err, &e) && e.Status == http.StatusNotFound:
		return mark(true)
	case err != nil:
		return err
	case t.Status.Stopped != nil:
		return mark(true)
	case t.Status.Phase != cellv1.RunSucceeded && t.Status.Phase != cellv1.RunFailed || t.Status.Proposed() != nil:
		return nil // what the person and the agent are at comes first
	}
	if _, err := s.replyClaimed(ctx, &Caller{Username: operator, Role: RoleAdmin}, talk, text, nil, nil, false); err != nil {
		if errors.As(err, &e) && e.Status == http.StatusConflict {
			return mark(true) // the conversation cannot go on
		}
		return err
	}
	if awaited {
		if err := s.markNews(ctx, talk); err != nil {
			s.log().Error("marking an install's end as news", "task", talk, "error", err)
		}
	}
	return mark(ends)
}
