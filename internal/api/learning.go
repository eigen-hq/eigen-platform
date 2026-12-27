package api

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// What an agent learns from the admins (E-557): after learnYes yeses in a
// row to the same kind of change it asks first, it offers to do that kind
// alone; after learnUndos undos of that kind it did alone, it offers to
// ask first. It only offers: an admin decides, through the agent's
// askFirst (E-205), and decides again to take it back.
const (
	learnYes   = 5
	learnUndos = 2
)

// learnedAnnotation marks when an admin last decided on a kind of an
// agent's changes: only what came after counts towards a new offer.
const learnedAnnotation = "cell.internal/learned-"

// learnKinds are the kinds askFirst names.
var learnKinds = []string{"update", "restart"}

type learningOffer struct {
	Agent string `json:"agent"`
	Kind  string `json:"kind"`
	// Offer is alone (stop asking first) or askFirst.
	Offer string `json:"offer"`
	// Count is the yeses or undos it rests on, Changes their changes,
	// newest first, From and To the first and the last.
	Count   int       `json:"count"`
	Changes []string  `json:"changes"`
	From    time.Time `json:"from"`
	To      time.Time `json:"to"`
	Text    string    `json:"text" said:"platform"`
}

func changeKind(cr *cellv1.ChangeRequest) string { return cmp.Or(cr.Spec.Action, "update") }

// offers are what the agents learned from the changes.
func offers(agents []cellv1.Agent, changes []cellv1.ChangeRequest) []learningOffer {
	out := []learningOffer{}
	// Newest first.
	slices.SortFunc(changes, func(a, b cellv1.ChangeRequest) int { return b.CreationTimestamp.Compare(a.CreationTimestamp.Time) })
	byName := map[string]*cellv1.ChangeRequest{}
	for i := range changes {
		byName[changes[i].Name] = &changes[i]
	}
	for _, a := range agents {
		if !a.DeletionTimestamp.IsZero() {
			continue
		}
		for _, kind := range learnKinds {
			var since time.Time
			if v := a.Annotations[learnedAnnotation+kind]; v != "" {
				since, _ = time.Parse(time.RFC3339, v)
			}
			mine := func(cr *cellv1.ChangeRequest) bool {
				return cr.Spec.Requester.Kind == "Agent" && cr.Spec.Requester.Name == a.Name && changeKind(cr) == kind
			}
			o := learningOffer{Agent: a.Name, Kind: kind}
			if slices.Contains(a.Spec.AskFirst, kind) {
				// The last decisions of a person, all yes.
				for i := range changes {
					cr := &changes[i]
					ap := cr.Spec.Approval
					if !mine(cr) || ap.Decision == "" || strings.HasPrefix(ap.By, "policy:") || ap.At == nil || !ap.At.After(since) {
						continue
					}
					if ap.Decision != "Approved" {
						break
					}
					o.Changes = append(o.Changes, cr.Name)
					o.From, o.To = ap.At.UTC(), cmp.Or(o.To, ap.At.UTC())
					if len(o.Changes) == learnYes {
						break
					}
				}
				if len(o.Changes) < learnYes {
					continue
				}
				o.Offer, o.Count = "alone", learnYes
				o.Text = fmt.Sprintf("%s asked %d times whether to %s an app, and an admin approved it each time. It could do it alone where the platform can undo it.", a.Name, learnYes, kind)
			} else {
				// Its own changes that applied themselves, undone by a person.
				for i := range changes {
					u := &changes[i]
					done, ok := strings.CutPrefix(u.Spec.Reason, "Undo of ")
					if !ok || u.Spec.Requester.Kind != "Human" || !u.CreationTimestamp.After(since) {
						continue
					}
					if cr := byName[done]; cr != nil && mine(cr) && cr.Spec.Approval.By == cellv1.PolicyAutonomy {
						o.Changes = append(o.Changes, done)
						o.From, o.To = u.CreationTimestamp.UTC(), cmp.Or(o.To, u.CreationTimestamp.UTC())
					}
				}
				if len(o.Changes) < learnUndos {
					continue
				}
				o.Offer, o.Count = "askFirst", len(o.Changes)
				o.Text = fmt.Sprintf("An admin undid %d of the %ss %s made alone. It could ask first.", o.Count, kind, a.Name)
			}
			out = append(out, o)
		}
	}
	return out
}

func (s *Server) learningOffers(r *http.Request) ([]learningOffer, error) {
	var al cellv1.AgentList
	if err := s.Kube.List(r.Context(), &al); err != nil {
		return nil, err
	}
	var cl cellv1.ChangeRequestList
	if err := s.Kube.List(r.Context(), &cl); err != nil {
		return nil, err
	}
	return offers(al.Items, cl.Items), nil
}

func (s *Server) listLearning(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	out, err := s.learningOffers(r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// decideLearning sets whether an agent asks first before a kind of change:
// it takes an offer, keeps things as they are (the offer then waits for
// new evidence), or takes an earlier decision back. Admins only: an agent
// never widens what it may do.
func (s *Server) decideLearning(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		Agent    string `json:"agent"`
		Kind     string `json:"kind"`
		AskFirst bool   `json:"askFirst"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if !slices.Contains(learnKinds, req.Kind) {
		return errorf(http.StatusBadRequest, "kind is update or restart")
	}
	var a cellv1.Agent
	if err := s.Kube.Get(r.Context(), client.ObjectKey{Name: req.Agent}, &a); apierrors.IsNotFound(err) || err == nil && !a.DeletionTimestamp.IsZero() {
		return errorf(http.StatusNotFound, "There is no agent called %s | It was removed, or it has another name. | See who is there under AI (listAgents)", req.Agent)
	} else if err != nil {
		return err
	}
	ask := slices.DeleteFunc(slices.Clone(a.Spec.AskFirst), func(k string) bool { return k == req.Kind })
	if req.AskFirst {
		ask = append(ask, req.Kind)
	}
	slices.Sort(ask)
	patch, err := json.Marshal(map[string]any{
		"metadata": map[string]any{"resourceVersion": a.ResourceVersion, "annotations": map[string]string{learnedAnnotation + req.Kind: s.now().UTC().Format(time.RFC3339)}},
		"spec":     map[string]any{"askFirst": ask},
	})
	if err != nil {
		return err
	}
	if err := s.Kube.Patch(r.Context(), &a, client.RawPatch(types.MergePatchType, patch)); err != nil {
		if apierrors.IsConflict(err) {
			return errorf(http.StatusConflict, "Someone changed this agent at the same time | %s looks different by now. | Look at it again, then decide.", a.Name)
		}
		return err
	}
	affects(r.Context(), "agent/"+a.Name)
	actionDetail(r.Context(), fmt.Sprintf("%s: ask first before a %s: %t", a.Name, req.Kind, req.AskFirst))
	return s.listLearning(w, r, nil)
}
