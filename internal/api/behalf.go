package api

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// Working in an app as a person who is not signed in (E-1211). They gave a
// task and went home: what they asked for is what counts, not whether their
// browser is still open. The platform gets a token of theirs for one app and
// one call at a time, and only for the reasons in mayActFor.

// actingFor marks what the platform does by itself for the person of the
// account id it holds: it brings over what is theirs from Microsoft or Google
// while the company moves (E-960). Nothing a caller sends sets it.
type actingFor struct{}

// behalfKey is what this process of the API signs with. The key is in its
// memory alone: whoever holds it is everyone in every app, and would not be
// seen. Other processes have their own, and all public halves are in
// ConfigMap cell.Behalf.
type behalfKey struct {
	mu  sync.Mutex
	id  string
	key *ecdsa.PrivateKey
	// said is when its public half was last written down.
	said time.Time
}

const (
	// behalfAgain is how often a process says that its key still counts, and
	// behalfFor how long that holds, so the key of one that ended goes soon.
	behalfAgain, behalfFor = time.Hour, 3 * time.Hour
)

// publicKey is the public half of one, as the ConfigMap holds it.
type publicKey struct {
	X     string    `json:"x"`
	Y     string    `json:"y"`
	Until time.Time `json:"until"`
}

// outsideFor is how long what an outside agent asks in somebody's name lets
// the cell's agent work in apps as them: for that errand, not for a week.
const outsideFor = time.Hour

// BehalfKey is the key of this process and its id, once the identity can find
// its public half.
func (s *Server) BehalfKey(ctx context.Context) (string, *ecdsa.PrivateKey, error) {
	b := &s.behalf
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.key == nil {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return "", nil, err
		}
		b.id, b.key = rand.Text(), key
	}
	now := s.now()
	if now.Sub(b.said) < behalfAgain {
		return b.id, b.key, nil
	}
	have, err := s.publicKeys(ctx)
	if err != nil {
		return "", nil, err
	}
	raw, err := b.key.PublicKey.Bytes() // 4, x, y
	if err != nil {
		return "", nil, err
	}
	mine, err := json.Marshal(publicKey{base64.RawURLEncoding.EncodeToString(raw[1:33]), base64.RawURLEncoding.EncodeToString(raw[33:]), now.Add(behalfFor).UTC()})
	if err != nil {
		return "", nil, err
	}
	data := map[string]any{b.id: string(mine)}
	for id, k := range have {
		if id != b.id && !now.Before(k.Until) {
			data[id] = nil
		}
	}
	if err := s.patchConfig(ctx, cell.Behalf, data); err != nil {
		return "", nil, fmt.Errorf("configmap %s: %w", cell.Behalf, err)
	}
	b.said = now
	return b.id, b.key, nil
}

func (s *Server) publicKeys(ctx context.Context) (map[string]publicKey, error) {
	var cm corev1.ConfigMap
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Behalf}, &cm); err != nil {
		return nil, fmt.Errorf("configmap %s: %w", cell.Behalf, err)
	}
	out := make(map[string]publicKey, len(cm.Data))
	for id, raw := range cm.Data {
		var k publicKey
		_ = json.Unmarshal([]byte(raw), &k) // one that does not read counts as over
		out[id] = k
	}
	return out, nil
}

// behalfKeys answers the public halves that count now, for the identity (RFC
// 7517). They are no secret.
func (s *Server) behalfKeys(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	have, err := s.publicKeys(r.Context())
	if err != nil {
		return err
	}
	keys := []map[string]string{}
	for id, k := range have {
		if s.now().Before(k.Until) {
			keys = append(keys, map[string]string{"kid": id, "kty": "EC", "crv": "P-256", "alg": "ES256", "use": "sig", "x": k.X, "y": k.Y})
		}
	}
	slices.SortFunc(keys, func(a, b map[string]string) int { return cmp.Compare(a["kid"], b["kid"]) })
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
	return nil
}

// onBehalf is a token of p for of alone, which is app or what waits in it,
// without a sign-in of theirs. That it may be had, asPerson asked before
// (mayActFor, worksHere).
func (s *Server) onBehalf(ctx context.Context, app *cellv1.App, p whom, of string) (string, error) {
	token, err := s.Exchange.ForPerson(ctx, p.ID, of)
	if errors.Is(err, errNotThem) {
		// The identity has to know them first, once per account.
		if err := s.Identity.KnowPerson(ctx, p.ID); err != nil {
			return "", identityError(err)
		}
		token, err = s.Exchange.ForPerson(ctx, p.ID, of)
	}
	if errors.Is(err, keycloak.ErrAway) {
		return "", identityError(err)
	}
	if err != nil {
		return "", upstream(http.StatusBadGateway, err, "%s could not be signed in to %s", p.Username, app.Name)
	}
	return token, nil
}

// mayActFor refuses to work in app as p, who is not here to call it, unless it
// is for a conversation of theirs in which their word still holds, or for
// something of actingFor's. It answers what allows it, for the record.
func (s *Server) mayActFor(ctx context.Context, app *cellv1.App, p whom) (string, error) {
	u, err := s.worksHere(ctx, app, p)
	if err != nil {
		return "", err
	}
	if id, _ := ctx.Value(actingFor{}).(string); id != "" && id == p.ID {
		return "the move", nil
	}
	word, err := s.lastWord(ctx, workingIn(ctx), p.ID)
	switch {
	case err != nil:
		return "", err
	case word == nil:
		return "", &Error{Status: http.StatusConflict, Code: codeNoSignIn,
			Msg:    fmt.Sprintf("From here nothing works in %s for %s", titleOf(app), u.Username),
			Detail: fmt.Sprintf("%s shows each person only what is theirs, and this is no conversation %s began: an app or another agent did, or it is about something else.", titleOf(app), u.Username),
			Next:   []Step{{Text: "Ask " + u.Username + " to say it in a conversation of their own. Then it goes on there by itself, also when they have signed out."}}}
	}
	why := ""
	ends, err := s.wordEnds(ctx, u)
	switch {
	case err != nil:
		return "", err
	case !word.Said().After(ends):
		why = "they were signed out everywhere or have a new password since they last wrote here"
	case s.now().After(wordUntil(word)) && word.Via == ViaA2A:
		why = "an outside agent wrote here for them, more than an hour ago"
	case s.now().After(wordUntil(word)):
		why = "they last wrote here more than a week ago"
	case word.With != "":
		as, err := s.Identity.Assistants(ctx, u.Username)
		if err != nil {
			return "", identityError(err)
		}
		if !slices.ContainsFunc(as, func(a keycloak.Assistant) bool { return a.ID == word.With }) {
			why = "the assistant they last wrote through is signed out"
		}
	}
	if why != "" {
		return "", notHere(app, u.Username, why)
	}
	return u.Username + "'s word of " + word.At.UTC().Format(cell.Stamp), nil
}

// worksHere is the account of p, for whom something is to work in app: one
// that is open, of somebody who works here.
func (s *Server) worksHere(ctx context.Context, app *cellv1.App, p whom) (*keycloak.User, error) {
	u, err := s.requesterOf(ctx, cellv1.Requester{Kind: "Human", Name: p.Username, ID: p.ID})
	if err != nil {
		return nil, err
	}
	if u == nil || u.Machine || u.Support != nil || isGuest(u.Groups) {
		return nil, errorf(http.StatusForbidden, "Nothing works in %s for %s | Their account is locked, or it is none of somebody who works here. | An admin sees it under Team (listUsers)", titleOf(app), p.Username)
	}
	return u, nil
}

// goesOnFor is how long the agents work on for a person after they last wrote,
// however long that person stays signed in (E-1141).
const goesOnFor = 7 * 24 * time.Hour

// wordUntil is how long word holds, unless it ends before (wordEnds).
func wordUntil(word *cellv1.TaskWord) time.Time {
	if word.Via == ViaA2A {
		return word.At.Add(outsideFor)
	}
	return word.At.Add(goesOnFor)
}

// wordEnds is up to when nothing counts that u said: they were signed out
// everywhere, by an admin or because of a lost device, or got a new password.
// The identity keeps the one to the second and the other to the thousandth, and
// all of that time is before.
func (s *Server) wordEnds(ctx context.Context, u *keycloak.User) (time.Time, error) {
	have, err := s.Identity.CredentialsOf(ctx, u.Username)
	if err != nil {
		return time.Time{}, identityError(err)
	}
	out, password := u.SignedOut.Add(time.Second-1), have.PasswordSet.Add(time.Millisecond-1)
	if password.After(out) {
		return password, nil
	}
	return out, nil
}

// workingIn is the task a call is made for: the one its agent works in, or
// whose plan or call a person let go ahead.
func workingIn(ctx context.Context) string {
	name := taskOf(ctx).Name
	if name == "" {
		name, _ = ctx.Value(proposalTaskKey{}).(string)
	}
	return name
}

// wordOf is what c says now, as a word of theirs.
func wordOf(c *Caller, now time.Time) *cellv1.TaskWord {
	at := c.said(now)
	return &cellv1.TaskWord{At: metav1.NewTime(at), Nanos: int64(at.Nanosecond()), Via: c.Via, With: c.Client}
}

// said is when c said what is written down now: when it came in. They may have
// got a new password since.
func (c *Caller) said(now time.Time) time.Time {
	if c.At.IsZero() || c.At.After(now) {
		return now
	}
	return c.At
}

// openedWithAnnotation is the client of the assistant or outside agent a
// person opened a task with.
var openedWithAnnotation = cellv1.GroupVersion.Group + "/opened-with"

// openedAtAnnotation is when a task was given, to the part of a second its own
// time leaves out (TaskWord.Nanos).
var openedAtAnnotation = cellv1.GroupVersion.Group + "/opened-at"

// openedAfterAnnotation is how many seconds after they had signed in a person
// opened a task, where that says something (Task.Status.SaidAfter).
var openedAfterAnnotation = cellv1.GroupVersion.Group + "/opened-after"

// lastWord is what the person of account id last said in task name or, where
// an agent opened it, in the one it came from: they gave it, wrote in it, or
// agreed to its plan. It is nil unless the task is a conversation of theirs
// with an agent (theirHands) up to where it began: what an app writes in their
// name is not their word.
func (s *Server) lastWord(ctx context.Context, name, id string) (*cellv1.TaskWord, error) {
	if name == "" || id == "" {
		return nil, nil
	}
	if via, err := s.viaApp(ctx, name); err != nil || via {
		return nil, err
	}
	for name != "" {
		t, err := s.task(ctx, name)
		if e := (*Error)(nil); errors.As(err, &e) && e.Status == http.StatusNotFound {
			return nil, nil // the one it came from is gone
		}
		if err != nil {
			return nil, err
		}
		if t.Person().ID != id || !inTheirHands(t) {
			return nil, nil
		}
		if t.Status.LastWord != nil {
			return t.Status.LastWord, nil
		}
		if name = cmp.Or(t.Spec.Parent, t.Annotations[cellv1.AnnotationWrittenBy]); name == "" && t.Spec.Requester.Kind == "Human" {
			w := &cellv1.TaskWord{At: t.CreationTimestamp, Via: t.Annotations[openedAnnotation], With: t.Annotations[openedWithAnnotation]}
			// Never later than the task itself is.
			if at, err := time.Parse(time.RFC3339Nano, t.Annotations[openedAtAnnotation]); err == nil && at.Before(w.At.Add(time.Second)) {
				w.At, w.Nanos = metav1.NewTime(at), int64(at.Nanosecond())
			}
			return w, nil
		}
	}
	return nil, nil
}

// notHere is the failure of work in an app for somebody who is not signed in
// and whose word no longer holds.
func notHere(app *cellv1.App, username, why string) *Error {
	return &Error{Status: http.StatusConflict, Code: codeNoSignIn,
		Msg:    fmt.Sprintf("%s has to say a word before I go on in %s", username, titleOf(app)),
		Detail: fmt.Sprintf("%s shows each person only what is theirs, and %s.", titleOf(app), why),
		Next:   []Step{{Text: "Ask " + username + " to answer in this task. Then it goes on by itself, also when they have signed out."}}}
}
