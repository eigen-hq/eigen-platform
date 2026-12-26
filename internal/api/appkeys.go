package api

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/util/retry"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A person's own keys for apps that take only keys they make themselves
// (E-535): the person makes one in the app's settings and gives it to the
// platform once, and agents and assistants then work there as them. The
// key goes from the person to the platform and from there to the app
// only: never to a model, never in an answer.

var keySchemes = []string{"Bearer", "token", "Token", "Basic"}

type appKeyView struct {
	App    string `json:"app"`
	Title  string `json:"title"`
	Scheme string `json:"scheme"`
	At     string `json:"at"`
}

// listMyAppKeys lists the apps the caller gave a key for, without the keys.
func (s *Server) listMyAppKeys(w http.ResponseWriter, r *http.Request, c *Caller) error {
	out, err := s.appKeysOf(r.Context(), c.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": out})
	return nil
}

// appKeysOf are the apps the account id gave a key for.
func (s *Server) appKeysOf(ctx context.Context, id string) ([]appKeyView, error) {
	out := []appKeyView{}
	sec, err := s.appKeys(ctx)
	if apierrors.IsNotFound(err) || id == "" {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	for name, raw := range sec.Data {
		app, ok := strings.CutSuffix(name, "."+id)
		if !ok {
			continue
		}
		var k cell.AppKey
		if json.Unmarshal(raw, &k) != nil || k.For != nil {
			continue // not one they gave
		}
		v := appKeyView{App: app, Title: app, Scheme: k.Scheme, At: k.At}
		if a, err := s.app(ctx, app); err == nil {
			v.Title = titleOf(a)
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b appKeyView) int { return strings.Compare(a.App, b.App) })
	return out, nil
}

// setMyAppKey keeps the caller's key for an app with its own sign-in.
func (s *Server) setMyAppKey(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Key    string `json:"key"`
		Scheme string `json:"scheme"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	app, err := s.app(ctx, r.PathValue("name"))
	if err != nil {
		return err
	}
	if c.ID == "" && c.Role != RoleAgent {
		return errorf(http.StatusForbidden, "Only a person can give a key | %s belongs to a program. | Do it from your own account.", c.Username)
	}
	if !signedIn(app) {
		return errorf(http.StatusBadRequest, "This needs no key | %s has no sign-in. | Leave the key empty.", titleOf(app))
	}
	if c.Role != RoleAgent {
		ok, err := s.mayUse(ctx, c.Username, app)
		if err != nil {
			return err
		}
		if err := stillComing(app); !ok && err != nil {
			return err
		}
		if !ok {
			return errorf(http.StatusForbidden, "You cannot open this | %s has no access to %s. | Ask an admin for it.", c.Username, calledTo(c.Username, app))
		}
	}
	if req.Scheme == "" {
		req.Scheme = "Bearer"
	}
	if !slices.Contains(keySchemes, req.Scheme) {
		return errorf(http.StatusBadRequest, "scheme %q: one of %s, as the app's docs say it takes a key", req.Scheme, strings.Join(keySchemes, ", "))
	}
	if c.Role == RoleAgent {
		// An agent never holds the key: it proposes it, and the person types
		// it into the approval, which keeps it as theirs (E-202).
		if req.Key != "" {
			return errorf(http.StatusBadRequest, "key: a credential only a person enters; propose without it, the person enters it as they approve")
		}
		raw, err := json.Marshal(appKeyProposal{App: app.Name, Scheme: req.Scheme})
		if err != nil {
			return err
		}
		return s.keepProposal(w, r, "setMyAppKey", raw, []string{"key"})
	}
	if n := len(req.Key); n == 0 || n > 4096 || strings.ContainsFunc(req.Key, func(r rune) bool { return !unicode.IsPrint(r) || r == ' ' && req.Scheme != "Basic" }) {
		return errorf(http.StatusBadRequest, "This is not a whole key | It is empty, or has spaces or line breaks in it. | Copy it again, all of it at once.")
	}
	if req.Scheme == "Basic" && !strings.Contains(req.Key, ":") {
		return errorf(http.StatusBadRequest, "This key needs two parts | A name and a password with a colon between, like anna:app-password. | Enter both.")
	}
	raw, err := json.Marshal(cell.AppKey{Scheme: req.Scheme, Key: req.Key, At: s.now().UTC().Format(time.RFC3339)})
	if err != nil {
		return err
	}
	if err := s.patchAppKeys(ctx, cell.AppKeyName(app.Name, c.ID), raw); err != nil {
		return err
	}
	actionDetail(ctx, "a key of "+c.Username+" for "+app.Name+" ("+req.Scheme+")")
	writeJSON(w, http.StatusOK, appKeyView{App: app.Name, Title: titleOf(app), Scheme: req.Scheme, At: s.now().UTC().Format(time.RFC3339)})
	return nil
}

// removeMyAppKey takes the caller's key for an app away.
func (s *Server) removeMyAppKey(w http.ResponseWriter, r *http.Request, c *Caller) error {
	if c.ID == "" {
		return errorf(http.StatusForbidden, "This account cannot do this | %s was not made by the cell's sign-in. | Sign out and in again.", c.Username)
	}
	if err := s.patchAppKeys(r.Context(), cell.AppKeyName(r.PathValue("name"), c.ID), nil); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// patchAppKeys sets one entry of the keys, or removes it for nil.
func (s *Server) patchAppKeys(ctx context.Context, name string, value []byte) error {
	return retry.RetryOnConflict(retry.DefaultRetry, func() error {
		sec, err := s.appKeys(ctx)
		if err != nil {
			return err
		}
		before := sec.DeepCopy()
		if value == nil {
			if _, ok := sec.Data[name]; !ok {
				return nil
			}
			delete(sec.Data, name)
		} else {
			if sec.Data == nil {
				sec.Data = map[string][]byte{}
			}
			sec.Data[name] = value
		}
		return s.Kube.Patch(ctx, sec, client.MergeFromWithOptions(before, client.MergeFromWithOptimisticLock{}))
	})
}

// appKeyProposal is an agent's proposal of a key: the person approving it
// enters the key, which becomes theirs.
type appKeyProposal struct {
	App    string `json:"app"`
	Scheme string `json:"scheme"`
	Key    string `json:"key,omitempty"`
}

// appKeyApproval makes the approval's request from the proposal and the
// key the person entered.
func appKeyApproval(_ *Server, r *http.Request, values []byte) (*http.Request, error) {
	var q appKeyProposal
	if err := json.Unmarshal(values, &q); err != nil {
		return nil, err
	}
	if q.Key == "" {
		return nil, errorf(http.StatusBadRequest, "The key is missing | The app gives it to you. | Enter it, then say yes.")
	}
	return askedWith(r, "name", q.App, map[string]string{"key": q.Key, "scheme": q.Scheme})
}

func appKeyDone(_ context.Context, _ *Server, answer []byte) (string, error) {
	var v appKeyView
	if err := json.Unmarshal(answer, &v); err != nil {
		return "", err
	}
	return "the person's key for " + v.Title + " is kept: calls there for them now go with it", nil
}
