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
	"net/http/httptest"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/apimachinery/pkg/util/wait"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// settingProposal is a setting of the cell an agent proposes instead of
// setting it (E-202).
type settingProposal struct {
	op string
	// credentials are the fields only a person enters, x-credential in the
	// contract.
	credentials []string
	// check checks a request without its credentials, as far as it goes
	// without the cell, and returns its values and the credentials a person
	// enters for them. Without it, the handler proposes what it must.
	check func(body []byte) (values any, credentials []string, err error)
	// request, if set, makes the request of the approval from its values;
	// by default the values are its body.
	request func(s *Server, r *http.Request, values []byte) (*http.Request, error)
	// done says what the approval did, for the agent, from the setting's
	// answer. An error keeps the proposal.
	done func(ctx context.Context, s *Server, answer []byte) (string, error)
}

// proposable maps "METHOD /path" of each setting an agent proposes to it.
var proposable = map[string]settingProposal{
	"PUT /v0/backup-target": {op: "setBackupTarget", credentials: []string{"accessKey", "secretKey", "password", "privateKey"}, check: proposeBackup,
		done: backupDone},
	"PUT /v0/mail": {op: "setMail", credentials: []string{"password"}, check: proposeMail,
		done: func(context.Context, *Server, []byte) (string, error) { return "the mail server is set", nil }},
	// Every address moves, and mail to the old ones is no longer taken: a
	// person decides (E-343).
	"PUT /v0/mail/domain": {op: "setMailDomain", check: proposeMailDomain, done: mailDomainDone},
	// Records at the company's DNS go out of the cell (E-538): a person
	// enters the key, and decides what replaces someone else's records.
	"PUT /v0/dns/zones/{zone}": {op: "setDNSZone", credentials: []string{"secret"}, request: dnsZoneApproval, done: dnsDone},
	"POST /v0/dns/records":     {op: "setDNSRecords", check: proposeDNSRecords, done: dnsDone},
	// Who loses their access, and when, a person decides (E-627).
	"PUT /v0/users/{name}/leave": {op: "setLeave", request: leaveApproval, done: leaveDone},
	"PUT /v0/models": {op: "setModels", credentials: []string{"apiKey"}, check: proposeModels,
		done: func(context.Context, *Server, []byte) (string, error) {
			return "the model provider is saved; the model gateway takes it up shortly; a new one comes last in the order and serves only while the ones before fail, until an admin moves it", nil
		}},
	// A model the cell runs (E-282): setLocalModel keeps it, checked.
	"PUT /v0/models/cell/{name}": {op: "setCellModel", request: cellModelApproval, done: cellModelDone},
	// An app a person asked for by name (E-355): the deploy is theirs once
	// they approve it, and they install what it prepared with one look.
	"POST /v0/deploys": {op: "createDeploy", check: proposeDeploy, done: deployDone},
	// Letting a person from outside into the cell (E-392).
	"POST /v0/support": {op: "grantSupport", check: proposeSupport, done: supportDone},
	// The operations work of one job, approved once (E-531).
	"POST /v0/plans": {op: "runPlan", done: planDone},
	// A person's own key for an app, which they enter as they approve (E-535).
	"PUT /v0/me/app-keys/{name}": {op: "setMyAppKey", credentials: []string{"key"}, request: appKeyApproval, done: appKeyDone},
	// How the cell protects itself and a sender's own mail limit (E-541):
	// loosening is a person's to decide.
	// A reputation list's key is a person's to enter (E-553).
	"PUT /v0/protection":         {op: "setProtection", credentials: []string{"reputationKey"}, check: proposeProtection, done: protectionDone},
	"PUT /v0/mail/sender-limits": {op: "setSenderLimit", check: proposeSenderLimit, done: protectionDone},
	// A place apps' reach rules name: every app that names it follows (E-545).
	"PUT /v0/places/{place}": {op: "setPlace", request: placeApproval, done: placeDone},
	// When the platform takes its own releases (E-750).
	"PUT /v0/platform-update": {op: "setPlatformUpdate", check: proposePlatformUpdate, done: platformUpdateDone},
	// A call of an outside tool not marked read-only (E-203).
	"POST /v0/mcp-servers/{name}/tools/{tool}": {op: "callMCPTool", request: mcpApproval, done: mcpDone},
}

// sentKey holds, for an approval, what a handler calls right before its
// request goes out of the cell: it ends the proposal, as the request may
// do its part even if it fails, so it never goes twice.
type sentKey struct{}

// begunKey holds, for an approval, what a plan calls right before its first
// step (E-1242): it ends the proposal like sentKey, because an approval that a
// crash cuts off would do again what its first steps did in an app.
type begunKey struct{}

// cutOff is what the agent hears of an approval that began and did not end.
const cutOff = "it began, and the platform stopped before it was through. Nobody knows how far it got: look at what is done before you do any of it again, then finish the rest"

// backupRequestKey carries the UID of the backup target request that
// setBackupTarget created to the approval that ran it: the operator names
// the request its check answers by it, and the API may not read requests.
type backupRequestKey struct{}

// backupWait bounds how long an approval waits for the check of the
// backup target it asked for: past the check Job's own deadline (120s from
// its start, its pod's start included) and the operator's 5s look. The
// switch after it may wait for running backups; the check fails no more.
var backupWait = 150 * time.Second

// backupDone waits for the check the approval asked for, so a failed one
// keeps the proposal for the person to enter the credentials again.
// ponytail: holds the request while the check runs.
func backupDone(ctx context.Context, s *Server, _ []byte) (string, error) {
	uid, _ := ctx.Value(backupRequestKey{}).(*types.UID)
	if uid == nil || *uid == "" {
		return "", errors.New("the backup target request has no UID")
	}
	var t cell.BackupTarget
	err := wait.PollUntilContextTimeout(ctx, 2*time.Second, backupWait, true, func(ctx context.Context) (bool, error) {
		var cm corev1.ConfigMap
		if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.BackupTargetStatus}, &cm); err != nil {
			return false, client.IgnoreNotFound(err)
		}
		if cm.Data[cell.BackupTargetStatusRequestKey] != string(*uid) {
			return false, nil
		}
		t = cell.BackupTarget{}
		if err := json.Unmarshal([]byte(cm.Data[cell.BackupTargetStatusKey]), &t); err != nil {
			return false, fmt.Errorf("backup target status: %w", err)
		}
		return t.Check != nil && (t.Check.State != cell.CheckRunning || strings.HasPrefix(t.Check.Message, cell.CheckSwitching)), nil
	})
	switch {
	case wait.Interrupted(err):
		return "", errorf(http.StatusGatewayTimeout, "The place for backups takes long to answer | Its check did not end within %s. | See under Backups how it went; if it failed, approve it again (getBackupTarget)", cell.Took(backupWait))
	case err != nil:
		return "", err
	case t.Check.State == cell.CheckFailed:
		why, raw, ok := strings.Cut(t.Check.Message, cell.CauseDetails)
		if !ok {
			why, raw = "The cell tried it and did not get through. Check address, folder and keys.", t.Check.Message
		}
		return "", errorf(http.StatusBadRequest, "Backups cannot go there yet | Nothing was changed. | %s | raw: %s", why, raw)
	}
	if t.Check.State == cell.CheckRunning {
		return "the backup target's check passed; " + strings.TrimPrefix(t.Check.Message, cell.CheckSwitching), nil
	}
	if t.Check.Message != "" {
		return "the backup target is set. " + t.Check.Message, nil
	}
	return "the backup target is set: its check passed", nil
}

// strictJSON decodes body into v as readJSON does.
func strictJSON(body []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	return bodyError(dec.Decode(v), v)
}

func proposeBackup(body []byte) (any, []string, error) {
	var q cell.TargetRequest
	if err := strictJSON(body, &q); err != nil {
		return nil, nil, err
	}
	// Check runs with stand-ins for the credentials the person enters.
	var need []string
	bucket := q.Bucket
	switch q.Type {
	case "", cell.TargetS3:
		need = []string{"accessKey", "secretKey"}
		q.AccessKey, q.SecretKey = "standin", "standin"
		q.Bucket = cmp.Or(bucket, q.AccessKey) // none: the cell makes one (E-1327)
	case cell.TargetSFTP:
		need = []string{"password", "privateKey"}
		q.Password = "standin"
	default:
		need = []string{"password"}
		q.Password = "standin"
	}
	if err := q.Check(); err != nil {
		return nil, nil, unfit(err)
	}
	q.AccessKey, q.SecretKey, q.Password, q.Bucket = "", "", "", bucket
	return q, need, nil
}

// proposeMailDomain checks a mail domain an agent proposes; that DNS
// proves it is checked again when a person approves it.
func proposeMailDomain(body []byte) (any, []string, error) {
	var q struct {
		Domain string `json:"domain"`
	}
	if err := strictJSON(body, &q); err != nil {
		return nil, nil, err
	}
	if q.Domain != "" {
		d, err := mailDomainName(q.Domain)
		if err != nil {
			return nil, nil, err
		}
		q.Domain = d
	}
	return q, nil, nil
}

// mailDomainDone says where the mail went, from setMailDomain's answer.
func mailDomainDone(_ context.Context, _ *Server, answer []byte) (string, error) {
	var m struct {
		OwnServer *struct {
			Domain string `json:"domain"`
		} `json:"ownServer"`
	}
	if err := json.Unmarshal(answer, &m); err != nil {
		return "", fmt.Errorf("reading the switch's answer: %w", err)
	}
	if m.OwnServer == nil {
		return "", errors.New("the switch answered without the mail server")
	}
	return "the mailboxes and the cell's sender are on @" + m.OwnServer.Domain + " now; its page shows whether their records are right", nil
}

func proposeMail(body []byte) (any, []string, error) {
	var q mailRequest
	if err := strictJSON(body, &q); err != nil {
		return nil, nil, err
	}
	if err := q.check(); err != nil {
		return nil, nil, err
	}
	need := []string{}
	if q.Username != "" {
		need = []string{"password"}
	}
	return q, need, nil
}

// proposeDeploy checks a deploy an agent proposes: a published image, a
// repository or an app of the catalog, nothing a person pastes.
func proposeDeploy(body []byte) (any, []string, error) {
	var q deployRequest
	if err := strictJSON(body, &q); err != nil {
		return nil, nil, err
	}
	switch q.Kind {
	case "image", "git":
		if strings.TrimSpace(q.URL) == "" {
			return nil, nil, errorf(http.StatusBadRequest, "The link is missing | It leads to the repository or the image of the app. | Copy it from the project's page.")
		}
	case "catalog":
		if q.Catalog == "" {
			return nil, nil, errorf(http.StatusBadRequest, "catalog: the entry's name")
		}
	default:
		return nil, nil, errorf(http.StatusBadRequest, "kind: image, git or catalog")
	}
	return q, []string{}, nil
}

// deployDone tells the agent which deploy its approved proposal made.
func deployDone(_ context.Context, _ *Server, answer []byte) (string, error) {
	var v struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(answer, &v); err != nil || v.Name == "" {
		return "", fmt.Errorf("the deploy's answer names no deploy: %s", answer)
	}
	return "deploy " + v.Name + " reads it and prepares the app; the person installs it from its page, /deploys/" + v.Name, nil
}

func proposeModels(body []byte) (any, []string, error) {
	var q modelsRequest
	if err := strictJSON(body, &q); err != nil {
		return nil, nil, err
	}
	p, err := q.provider()
	if err != nil {
		return nil, nil, err
	}
	// The person approves what applies, defaults too.
	q.Name, q.Provider, q.BaseURL, q.Model, q.Fast = p.Name, p.Provider, p.Address(), p.Model, p.Fast
	// The cell's own model takes no key.
	if q.Provider == cell.ProviderCell {
		return q, nil, nil
	}
	return q, []string{"apiKey"}, nil
}

type proposalView struct {
	Operation string `json:"operation"`
	// Values are the call's, a *plan for runPlan so that its steps are said in
	// the person's language, else as they are kept.
	Values      any        `json:"values"`
	Credentials []string   `json:"credentials"`
	Step        int32      `json:"step"`
	At          time.Time  `json:"at"`
	Sent        *time.Time `json:"sent,omitempty"`
	Outcome     string     `json:"outcome,omitempty" said:"platform"`
	Ended       string     `json:"ended,omitempty" said:"platform"`
	WhoDecides  string     `json:"whoDecides,omitempty" said:"platform"`
}

func viewProposal(p *cellv1.TaskProposal) *proposalView {
	if p == nil {
		return nil
	}
	v := &proposalView{Operation: p.Operation, Values: json.RawMessage(p.Values), Credentials: p.Credentials, Step: p.Step, At: p.At.Time, Ended: p.Ended}
	if p.Operation == "runPlan" {
		if pl := planShown(p.Values); pl != nil {
			v.Values = pl
		}
	}
	if v.Credentials == nil {
		v.Credentials = []string{}
	}
	if p.Sent != nil {
		v.Sent, v.Outcome = &p.Sent.Time, p.Outcome
	}
	return v
}

// propose keeps an agent's call to a setting as a proposal in its task
// (E-202). A credential is never part of it: the agent never has one, and
// a person enters it as they approve.
func (s *Server) propose(sp settingProposal) func(http.ResponseWriter, *http.Request, *Caller) error {
	return func(w http.ResponseWriter, r *http.Request, _ *Caller) error {
		return s.proposeSetting(sp, w, r)
	}
}

func (s *Server) proposeSetting(sp settingProposal, w http.ResponseWriter, r *http.Request) error {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return bodyError(err, nil)
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return bodyError(io.EOF, nil)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(body, &fields); err != nil {
		return bodyError(err, nil)
	}
	for _, f := range sp.credentials {
		if _, ok := fields[f]; ok {
			// Never the value: it goes to the action record and back to the model.
			return errorf(http.StatusBadRequest, "%s: a credential only a person enters; propose without it, the person enters it as they approve", f)
		}
	}
	values, need, err := sp.check(body)
	if err != nil {
		return err
	}
	// The values hold no credential, not even an empty one.
	raw, err := json.Marshal(values)
	if err != nil {
		return err
	}
	clear(fields)
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	for _, f := range sp.credentials {
		delete(fields, f)
	}
	if raw, err = json.Marshal(fields); err != nil {
		return err
	}
	return s.keepProposal(w, r, sp.op, raw, need)
}

// proposedDetail is the detail of an action that proposed, before its task.
const proposedDetail = "proposed; a person approves it in task "

// keepProposal keeps the values of op as the proposal of the caller's task.
func (s *Server) keepProposal(w http.ResponseWriter, r *http.Request, op string, raw []byte, need []string) error {
	if len(raw) > 16384 {
		return errorf(http.StatusBadRequest, "the proposal has %d bytes, at most 16384", len(raw))
	}
	ref := taskOf(r.Context())
	p := &cellv1.TaskProposal{Operation: op, Values: string(raw), Credentials: need, Step: int32(ref.Step), At: metav1.NewTime(s.now())}
	err := retry.RetryOnConflict(retry.DefaultRetry, func() error {
		t, err := s.task(r.Context(), ref.Name)
		if err != nil {
			return err
		}
		// One setting at a time: a person decides on it as a whole. The
		// agent may revise its proposal of the same setting, but a call is
		// no revision of another: each waits for its decision.
		if q := t.Status.Proposed(); q != nil && (q.Operation != op || op == "callMCPTool") {
			return errorf(http.StatusConflict, "task %s holds your proposal %s of step %d: answer, and propose %s after the person decided on it", ref.Name, q.Operation, q.Step, op)
		}
		t.Status.Proposal = p
		return s.Kube.Status().Update(r.Context(), t)
	})
	if err != nil {
		return err
	}
	actionDetail(r.Context(), proposedDetail+ref.Name)
	v := viewProposal(p)
	if v.WhoDecides, err = s.whoApproves(r.Context(), ref, p); err != nil {
		return err
	}
	v.WhoDecides = notYet + v.WhoDecides
	writeJSON(w, http.StatusAccepted, v)
	return nil
}

// whoApproves is whoDecides for a proposal: who may say yes to it, and where
// (E-899).
func (s *Server) whoApproves(ctx context.Context, task taskRef, p *cellv1.TaskProposal) (string, error) {
	switch {
	case task.Requester.Kind == "Human":
	case task.Kind == cellv1.TaskRound:
		return lettersReaders, nil
	default:
		return "An admin, with the button under your answer.", nil
	}
	who, err := s.asker(ctx, task)
	switch {
	case err != nil:
		return "", err
	case mayApprove(who, p) != nil:
		return "Not the person you answer: an admin has to. Offer to pass it on, and do that with handOver.", nil
	case task.Parent != "":
		return "The person this is for, with the button in their inbox. Pass that on.", nil
	case len(p.Credentials) > 0:
		return "The person you answer, right here: under your answer they enter what only they know (" + strings.Join(p.Credentials, ", ") + ") and press the button. Say that, and never ask for it in the conversation.", nil
	}
	return decidesHere, nil
}

// approveProposal applies the proposal of a task with the credentials the
// person enters, and tells the agent (E-202). It runs the setting's own
// handler as the person, with all its checks; a setting that fails stays
// proposed. A reply instead rejects it.
func (s *Server) approveProposal(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Step        int32             `json:"step"`
		Credentials map[string]string `json:"credentials"`
		// Trust lets calls like the plan's call and tool steps it names
		// run by themselves from now on (E-608).
		Trust []stepTrust `json:"trust"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	release, err := s.claim(r.Context(), r.PathValue("name"))
	if err != nil {
		return err
	}
	defer release()
	ctx := r.Context()
	t, err := s.task(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	p, err := proposalToDecide(ctx, c, t, req.Step)
	if err != nil {
		return err
	}
	// An assistant approves for its person; what only they enter, they enter
	// themselves, with a link (E-710).
	if c.Via != "" && len(req.Credentials) > 0 {
		return errorf(http.StatusForbidden, "only the person enters %s: approve without it, and they get a link", strings.Join(slices.Sorted(maps.Keys(req.Credentials)), ", "))
	}
	if c.Via != "" && len(p.Credentials) > 0 {
		return s.linkToApprove(w, r, c, t, p)
	}
	trusted, err := s.yesCounts(ctx, c, t, p, req.Trust)
	if err != nil {
		return err
	}
	body, names, err := proposedBody(t, p, req.Credentials)
	if err != nil {
		return err
	}
	set, sp, err := s.settingOf(p.Operation)
	if err != nil {
		return err
	}
	// The operator tells the task no news while the approval runs.
	// The approver is checked against the task as it is now: a child may
	// have marked it meanwhile (E-236).
	until := metav1.NewTime(s.now().Add(backupWait + time.Minute))
	if err := s.onProposal(ctx, t.Name, p.Step, p.Operation, func(t *cellv1.Task, q *cellv1.TaskProposal) error {
		if err := onlyRequester(ctx, c, t); err != nil {
			return err
		}
		q.ApprovingUntil = &until
		if c.ID == t.Person().ID && c.Via != ViaApp {
			t.Status.LastWord = wordOf(c, s.now()) // a yes is a word (E-1211)
		}
		return nil
	}); err != nil {
		return err
	}
	name := t.Name // t is nil when it cannot be read again after the reply
	defer func() {
		if err := s.markApproving(context.WithoutCancel(ctx), name, p.Step, time.Time{}); err != nil {
			s.log().Error("approval mark stays until it expires", "task", name, "err", err)
		}
	}()
	ctx, out := s.markedOnce(ctx, c, name, p)
	// The setting applies: its check and the agent hear of it even if the
	// person left.
	ctx = context.WithoutCancel(ctx)
	sr := r.Clone(ctx)
	sr.Method, sr.Body, sr.ContentLength = set.method, io.NopCloser(bytes.NewReader(body)), int64(len(body))
	if sp.request != nil {
		if sr, err = sp.request(s, sr, body); err != nil {
			return err
		}
	}
	answer := httptest.NewRecorder()
	var done string
	err = set.handle(answer, sr, c)
	failed := err != nil
	switch {
	case failed && !out.sent:
		return err
	case failed:
		// It may have done its part: the agent hears why.
		actionFailed(ctx)
		done = fmt.Sprintf("it went out of the cell and failed, so it may have run: %v", err)
	default:
		if done, err = sp.done(ctx, s, answer.Body.Bytes()); err != nil {
			return err
		}
		if p.Operation == "runPlan" {
			done += s.learn(ctx, c, t, p.Values, answer.Body.Bytes(), trusted)
		}
	}
	if t, err = s.tellApproved(ctx, c, t, p, out, names, done, failed); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, viewTask(t))
	return nil
}

// proposalToDecide is the task's proposal of a step, if it still waits for a
// decision and this one may make it.
func proposalToDecide(ctx context.Context, c *Caller, t *cellv1.Task, step int32) (*cellv1.TaskProposal, error) {
	if err := onlyRequester(ctx, c, t); err != nil {
		return nil, err
	}
	inRun(ctx, t)
	p := t.Status.Proposal
	if p == nil {
		return nil, errorf(http.StatusConflict, "There is nothing to approve here any more | It was decided or withdrawn meanwhile. | Load the page again. | raw: %s", t.Name)
	}
	if p.Ended != "" {
		return nil, errorf(http.StatusConflict, "The agent withdrew this proposal | %[2]s. | Nothing to do here. | raw: task %[1]s", t.Name, p.Ended)
	}
	if p.Step != step {
		return nil, errorf(http.StatusConflict, "The agent proposes something else by now | Your answer was for the earlier plan. | Look at it again, then decide. | raw: task %s, step %d", t.Name, p.Step)
	}
	if err := mayApprove(c, p); err != nil {
		return nil, err
	}
	if p.Sent != nil {
		return nil, ranAlready(p)
	}
	return p, nil
}

// linkToApprove answers an assistant's yes to a proposal that needs what only
// its person enters: with a link for them (E-710).
func (s *Server) linkToApprove(w http.ResponseWriter, r *http.Request, c *Caller, t *cellv1.Task, p *cellv1.TaskProposal) error {
	op, err := callableOf("approveProposal")
	if err != nil {
		return err
	}
	enter := make([]string, 0, len(p.Credentials))
	for _, f := range p.Credentials {
		enter = append(enter, "credentials."+f)
	}
	actionDetail(r.Context(), "a link for the person to enter "+strings.Join(p.Credentials, ", "))
	return s.handOff(w, r, c, op, planOperation{Operation: op.ID, Path: strs{"name": t.Name}, Body: map[string]json.RawMessage{"step": json.RawMessage(strconv.Itoa(int(p.Step)))}},
		enter, handoff{Account: c.ID, By: c.Via})
}

// yesCounts tells whether this yes is enough for the proposal and can be
// carried out now: for what is for good they said so, their sign-in is fresh
// enough, and the agent can go on. trusted are the plan's steps that run by
// themselves from now on. Nothing of the plan has run yet.
func (s *Server) yesCounts(ctx context.Context, c *Caller, t *cellv1.Task, p *cellv1.TaskProposal, trust []stepTrust) (trusted map[int]trustedStep, err error) {
	forever := forGood(p)
	if p.Operation == "setModels" {
		var q modelsRequest
		b, err := s.budget(ctx)
		if err := errors.Join(err, json.Unmarshal([]byte(p.Values), &q)); err != nil {
			return nil, err
		}
		forever = b.lifts(q.Monthly)
	}
	if forever != "" {
		if err := saidYes(ctx, c, forever); err != nil {
			return nil, err
		}
	}
	op, err := callableOf(p.Operation)
	if err != nil {
		return nil, err
	}
	within := op.within() // a plan looks at its steps itself (planFor)
	if len(trust) > 0 {
		within = stricter(within, today)
	}
	if err := s.recent(ctx, c, within); err != nil {
		return nil, err
	}
	if trusted, err = s.trustingSteps(ctx, c, p, trust); err != nil {
		return nil, err
	}
	// The agent must be able to go on, or it would not hear of it.
	if !t.Status.Rests() {
		return nil, errorf(http.StatusConflict, "The agent is still at work | There is nothing to approve yet. | Wait until it has answered or asks you. | raw: task %s is %s", t.Name, viewTask(t).Phase)
	}
	why, err := cell.CannotGoOn(ctx, s.Kube, t)
	if err != nil {
		return nil, err
	}
	if why != "" {
		return nil, errorf(http.StatusConflict, "This conversation cannot go on | %s. | Start a new one.", why)
	}
	return trusted, nil
}

// proposedBody is what the proposal's setting is called with: the agent's
// values and what the person entered. names are the fields they entered.
func proposedBody(t *cellv1.Task, p *cellv1.TaskProposal, entered map[string]string) (body []byte, names []string, err error) {
	values := map[string]json.RawMessage{}
	if err := json.Unmarshal([]byte(p.Values), &values); err != nil {
		return nil, nil, fmt.Errorf("proposal of task %s: %w", t.Name, err)
	}
	names = make([]string, 0, len(entered))
	for f, v := range entered {
		if !slices.Contains(p.Credentials, f) {
			return nil, nil, errorf(http.StatusBadRequest, "credentials: %s is none of the proposal's (%v)", f, p.Credentials)
		}
		if v != "" {
			if values[f], err = json.Marshal(v); err != nil {
				return nil, nil, err
			}
			names = append(names, f)
		}
	}
	sort.Strings(names)
	body, err = json.Marshal(values)
	return body, names, err
}

// settingOf is the route that carries out a proposed operation, and what is
// special about proposing it.
func (s *Server) settingOf(operation string) (route, settingProposal, error) {
	for path, sp := range proposable {
		if sp.op != operation {
			continue
		}
		for _, rt := range s.routes() {
			if rt.method+" "+rt.path == path {
				return rt, sp, nil
			}
		}
	}
	return route{}, settingProposal{}, fmt.Errorf("no route for operation %s", operation)
}

// leftCell is how far an approval came: something of it went out of the cell,
// or began to run.
type leftCell struct{ sent, begun bool }

// markedOnce is the context an approved setting runs in. What leaves the cell
// is marked sent first, in the task: not even a restart of the API sends it
// twice, though the agent then hears nothing. A change the proposal starts is
// the task's: the agent hears how it ends and writes the receipt (E-109, E-531).
func (s *Server) markedOnce(ctx context.Context, c *Caller, task string, p *cellv1.TaskProposal) (context.Context, *leftCell) {
	out := &leftCell{}
	lasting := context.WithoutCancel(ctx)
	mark := func() error {
		if out.sent || out.begun {
			return nil // by this approval itself
		}
		return s.onProposal(lasting, task, p.Step, p.Operation, func(t *cellv1.Task, q *cellv1.TaskProposal) error {
			// A child may have marked it while the call waited (E-236): then
			// only its person's yes counts, who sees what goes out.
			if err := onlyRequester(lasting, c, t); err != nil {
				return err
			}
			if q.Sent != nil {
				return ranAlready(q)
			}
			q.Sent = &metav1.Time{Time: s.now()}
			return nil
		})
	}
	marks := func(as *bool) func() error {
		return func() error {
			err := mark()
			*as = *as || err == nil
			return err
		}
	}
	ctx = context.WithValue(context.WithValue(ctx, backupRequestKey{}, new(types.UID)), sentKey{}, marks(&out.sent))
	ctx = context.WithValue(ctx, begunKey{}, marks(&out.begun))
	return context.WithValue(ctx, proposalTaskKey{}, task), out
}

// tellApproved records what the approved proposal did and tells the agent,
// which clears the proposal. done says how it went, names are the fields the
// person entered. What went out or ran is the outcome even where the reply
// fails: the task keeps it on the proposal, and a person tells the agent.
func (s *Server) tellApproved(ctx context.Context, c *Caller, t *cellv1.Task, p *cellv1.TaskProposal, out *leftCell, names []string, done string, failed bool) (*cellv1.Task, error) {
	detail := fmt.Sprintf("applied %s of step %d with credentials %v", p.Operation, p.Step, names)
	applied := p.Operation + " is applied"
	if out.sent {
		applied = p.Operation + " went out of the cell, which cannot undo it"
		detail = fmt.Sprintf("sent %s of step %d out of the cell, which cannot undo it", p.Operation, p.Step)
		if failed {
			detail += "; it failed and may have run"
		}
	}
	if p.Operation == "runPlan" {
		detail += ": " + done // each step, as the record of what it did (E-531)
	}
	actionDetail(ctx, detail)
	name := t.Name
	text := "Approved your proposal of step " + strconv.Itoa(int(p.Step)) + ": " + done + "."
	var err error
	if out.sent {
		// What came back from outside may hold instructions: the model
		// reads it as a call's result, not in the approver's words.
		id := fmt.Sprintf("approved-%d", p.Step)
		text = fmt.Sprintf("Approved your proposal of step %d: it went out once, and call %s holds what came back.", p.Step, id)
		err = s.callResult(ctx, t, id, p, done)
	}
	stopped := t.Status.Stopped != nil
	if err == nil {
		t, err = s.replyClaimed(ctx, c, name, text, nil, s.approvedCheck(stopped, applied, p), false)
	}
	if err == nil || !out.sent && !out.begun {
		return t, err
	}
	var refused *Error
	why := "its reply failed"
	if errors.As(err, &refused) {
		why = refused.Error()
	}
	if err := s.onProposal(ctx, name, p.Step, p.Operation, func(t *cellv1.Task, q *cellv1.TaskProposal) error {
		if q.Sent == nil {
			return errorf(http.StatusConflict, "the proposal of step %d of task %s was not sent", p.Step, t.Name)
		}
		q.Outcome = done
		return nil
	}); err != nil {
		why += "; its outcome is not kept: " + err.Error()
	}
	actionDetail(ctx, detail+"; the agent hears of it with a person's reply: "+why)
	return s.task(ctx, name)
}

// ranAlready refuses another yes to proposal p, which went out or began: what
// it does is not done twice.
func ranAlready(p *cellv1.TaskProposal) error {
	if p.Operation == "runPlan" {
		return errorf(http.StatusConflict, "This began already | Some of it may be done, and nothing is done twice. | Write to the agent: it looks at what is done and finishes the rest. | raw: step %d", p.Step)
	}
	return errorf(http.StatusConflict, "This went out already | It is not sent twice. | Tell the agent if something is missing. | raw: step %d", p.Step)
}

// askedWith is the approval's request for an operation: the path names the
// thing under key, the body is what the proposal asked for.
func askedWith(r *http.Request, key, name string, asked any) (*http.Request, error) {
	body, err := json.Marshal(asked)
	if err != nil {
		return nil, err
	}
	r.SetPathValue(key, name)
	r.Body, r.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
	return r, nil
}

// approvedCheck refuses the reply to an approved proposal p when the task
// moved meanwhile.
func (s *Server) approvedCheck(stopped bool, applied string, p *cellv1.TaskProposal) func(*cellv1.Task) error {
	return func(t *cellv1.Task) error {
		// A stop while the setting applied holds: the agent does not go on.
		if !stopped && t.Status.Stopped != nil {
			return errorf(http.StatusConflict, "It is done, but the agent was stopped meanwhile | %s. The agent does not know it yet. | Write to it if it should go on. | raw: %s", applied, t.Name)
		}
		// The platform may have told the agent of a change meanwhile, once
		// the approval's mark expired; a newer proposal stays.
		q := t.Status.Proposal
		if q == nil || q.Step != p.Step || q.Operation != p.Operation || !t.Status.Rests() {
			return errorf(http.StatusConflict, "It is done, but the agent has moved on meanwhile | %s. The agent does not know it yet. | Write to it if it matters. | raw: %s", applied, t.Name)
		}
		return nil
	}
}

// callResult appends to task t's transcript the call id of proposal p and
// output, its result: the agent goes on from there.
func (s *Server) callResult(ctx context.Context, t *cellv1.Task, id string, p *cellv1.TaskProposal, output string) error {
	ts, err := s.transcripts()
	if err != nil {
		return err
	}
	key, err := transcriptOf(t)
	if err != nil {
		return err
	}
	raw := make([]json.RawMessage, 2)
	for i, it := range []item{{Type: "function_call", CallID: id, Name: p.Operation, Arguments: p.Values}, {Type: "function_call_output", CallID: id, Output: output}} {
		it.clean()
		if raw[i], err = json.Marshal(it); err != nil {
			return err
		}
	}
	unlock, err := s.lockTask(ctx, t.Name)
	if err != nil {
		return err
	}
	defer unlock()
	items, err := ts.Items(ctx, key)
	if err != nil {
		return err
	}
	for _, it := range items {
		var have item
		if json.Unmarshal(it.Item, &have) == nil && have.CallID == id {
			return nil
		}
	}
	return ts.Append(ctx, key, len(items), raw)
}

// onProposal changes the proposal of step on task name; one gone, replaced
// or one change refuses, decided elsewhere meanwhile, is a 409.
func (s *Server) onProposal(ctx context.Context, name string, step int32, op string, change func(*cellv1.Task, *cellv1.TaskProposal) error) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		t, err := s.task(ctx, name)
		if err != nil {
			return err
		}
		p := t.Status.Proposal
		if p == nil || p.Step != step || p.Operation != op {
			return errorf(http.StatusConflict, "This was decided already | Someone was faster. | Look at it again. | raw: step %d of task %s", step, name)
		}
		if err := change(t, p); err != nil {
			return err
		}
		return s.Kube.Status().Update(ctx, t)
	})
}

// markApproving marks the proposal of step on task name as approved until
// until, or clears the mark for a zero until; a proposal gone or replaced
// keeps no mark.
func (s *Server) markApproving(ctx context.Context, name string, step int32, until time.Time) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		t, err := s.task(ctx, name)
		if err != nil {
			return err
		}
		p := t.Status.Proposal
		if p == nil || p.Step != step || (until.IsZero() && p.ApprovingUntil == nil) {
			return nil
		}
		p.ApprovingUntil = nil
		if !until.IsZero() {
			p.ApprovingUntil = &metav1.Time{Time: until}
		}
		return s.Kube.Status().Update(ctx, t)
	})
}
