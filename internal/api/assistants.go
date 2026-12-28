package api

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// RegistrationPath is where an MCP client registers (RFC 7591), named by
// the realm's metadata on the identity's host (E-430).
const RegistrationPath = MetadataPath + "/client-registration"

// registerAssistant gives an assistant that registers a client of its own:
// public, code with PKCE, consent asked by the name the cell gives it.
// Anyone may register; nothing works until a person signs in and agrees.
func (s *Server) registerAssistant(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		RedirectURIs []string `json:"redirect_uris"`
		ClientName   string   `json:"client_name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_client_metadata", "error_description": "the body is no client metadata: " + err.Error()})
		return nil
	}
	id, name, err := s.Identity.RegisterAssistant(r.Context(), req.ClientName, req.RedirectURIs)
	if errors.Is(err, keycloak.ErrRedirect) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_redirect_uri", "error_description": err.Error()})
		return nil
	}
	if err != nil {
		return identityError(err)
	}
	s.pruneAssistants()
	writeJSON(w, http.StatusCreated, map[string]any{
		"client_id": id, "client_id_issued_at": s.now().Unix(), "client_name": name, "redirect_uris": req.RedirectURIs,
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"},
		"token_endpoint_auth_method": "none",
	})
	return nil
}

// pruneAssistants deletes, at most once an hour and in the background, the
// clients of assistants that registered over a day ago and have no
// sign-in: registration is open to anyone.
func (s *Server) pruneAssistants() {
	now := s.now()
	last := s.assistantsPruned.Load()
	if now.Unix()-last < 3600 || !s.assistantsPruned.CompareAndSwap(last, now.Unix()) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var apps cellv1.AppList
		err := s.Kube.List(ctx, &apps)
		var keep []string
		for _, a := range apps.Items {
			if a.Spec.IsAssistant() {
				keep = append(keep, keycloak.AssistantPrefix+a.Name)
			}
		}
		n := 0
		if err == nil {
			n, err = s.Identity.PruneAssistants(ctx, now.Add(-24*time.Hour), keep)
		}
		if err != nil {
			s.log().Error("pruning unused assistants' clients", "error", err)
			return
		}
		if n > 0 {
			s.log().Info("pruned unused assistants' clients", "count", n)
		}
	}()
}

// endOutsideAssistants signs people out of their assistants outside the cell
// after they gave themselves a new password (E-1600). The first look goes back
// a week, a later one to a little before the last.
func (s *Server) endOutsideAssistants() func(context.Context) error {
	since := s.now().Add(-7 * 24 * time.Hour)
	return func(ctx context.Context) error {
		now := s.now()
		n, err := s.Identity.EndOutsideAssistants(ctx, since)
		if n > 0 {
			s.log().Info("signed out outside assistants after a new password", "count", n)
		}
		if err == nil {
			since = now.Add(-5 * time.Minute)
		}
		return err
	}
}

// getAssistants lists the caller's assistants: each one they agreed to.
func (s *Server) getAssistants(w http.ResponseWriter, r *http.Request, c *Caller) error {
	as, err := s.Identity.Assistants(r.Context(), c.Username)
	if err != nil {
		return identityError(err)
	}
	own, err := s.assistantOf(r.Context(), c.Username)
	if err != nil {
		return err
	}
	name := ""
	if own != nil {
		name = own.Name
	} else if name, err = s.installing(r.Context(), c.Username); err != nil {
		return err
	}
	// They agree to their own before it is there: where that went no further,
	// nothing works in their name.
	as = slices.DeleteFunc(as, func(a keycloak.Assistant) bool {
		app, inCell := strings.CutPrefix(a.ID, keycloak.AssistantPrefix)
		return inCell && strings.HasPrefix(app, cell.AssistantAccountPrefix) && app != name
	})
	// Their own goes by the name they gave it.
	for i := range as {
		if own != nil && as[i].ID == keycloak.AssistantPrefix+own.Name {
			as[i].Name = cmp.Or(own.Spec.Title, own.Name)
		}
	}
	writeJSON(w, http.StatusOK, as)
	return nil
}

// signOutAssistant ends the caller's sign-in with one assistant.
func (s *Server) signOutAssistant(w http.ResponseWriter, r *http.Request, c *Caller) error {
	affects(r.Context(), "user/"+c.Username)
	if err := s.Identity.SignOutAssistant(r.Context(), c.Username, r.PathValue("id")); err != nil {
		return identityError(err)
	}
	s.askAnew(r.Context(), c.Username)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// signOutAssistants ends the caller's sign-ins with every assistant.
func (s *Server) signOutAssistants(w http.ResponseWriter, r *http.Request, c *Caller) error {
	affects(r.Context(), "user/"+c.Username)
	n, err := s.Identity.SignOutAssistants(r.Context(), c.Username)
	if err != nil {
		return identityError(err)
	}
	s.askAnew(r.Context(), c.Username)
	writeJSON(w, http.StatusOK, map[string]int{"signedOut": n})
	return nil
}
