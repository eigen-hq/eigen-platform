package api

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// Events for apps (E-495): that something of a person changed, as a
// CloudEvent signed as a Standard Webhook. The app reads what changed with
// that person's rights.

// eventRequestChanged is the type of the event of a request's change.
const eventRequestChanged = "internal.cell.request.changed"

// eventsFor is how long the platform tries to tell an app of a change; what
// is older it finds in listMyRequests.
const eventsFor = 3 * 24 * time.Hour

// cloudEvent is a CloudEvent 1.0 in the JSON format's structured mode.
type cloudEvent struct {
	SpecVersion     string    `json:"specversion"`
	ID              string    `json:"id"`
	Source          string    `json:"source"`
	Type            string    `json:"type"`
	Subject         string    `json:"subject"`
	Time            time.Time `json:"time"`
	DataContentType string    `json:"datacontenttype"`
	Data            eventData `json:"data"`
}

// eventData says whose it is: the sub of the person's sign-in, and their
// account's name.
type eventData struct {
	Request  string `json:"request"`
	Person   string `json:"person"`
	Username string `json:"username"`
}

var eventClient = &http.Client{Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// tellApp sends app the changes it has not taken, oldest first, of people
// who may open it. One it does not take holds back those after it until its
// next try.
func (s *Server) tellApp(ctx context.Context, now *requestsNow, app *cellv1.App) error {
	if s.waitsFor("app/" + app.Name) {
		return nil
	}
	since := s.now().Add(-eventsFor)
	if app.CreationTimestamp.After(since) {
		since = app.CreationTimestamp.Time
	}
	for i := range now.reqs {
		q := &now.reqs[i]
		if last := q.Status.Heard[app.Name]; !q.Status.ChangedAt.After(last.Time) || !q.Status.ChangedAt.After(since) {
			continue
		}
		// Someone who may not open the app is none of its business; it reads
		// their requests when they first sign in to it.
		ok, err := s.opens(ctx, q.Spec.Person.Name, app)
		if err != nil {
			return err
		}
		if ok {
			err = s.sendEvent(ctx, app, cloudEvent{SpecVersion: "1.0", ID: q.Name + "-" + cursorOf(q), Source: "https://api." + s.Domain, Type: eventRequestChanged,
				Subject: q.Name, Time: q.Status.ChangedAt.UTC(), DataContentType: "application/json",
				Data: eventData{Request: q.Name, Person: q.Spec.Person.ID, Username: q.Spec.Person.Name}})
			s.heard("app/"+app.Name, err)
			if err != nil {
				s.log().Warn("an app did not take an event", "app", app.Name, "request", q.Name, "error", err)
				return nil // tried again
			}
		}
		at := q.Status.ChangedAt
		if _, err := s.onRequest(ctx, q.Name, func(q *cellv1.Request) error {
			if q.Status.Heard == nil {
				q.Status.Heard = map[string]metav1.MicroTime{}
			}
			q.Status.Heard[app.Name] = at
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// sendEvent posts e to the app's own service inside the cell.
func (s *Server) sendEvent(ctx context.Context, app *cellv1.App, e cloudEvent) error {
	var sec corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: "app-" + app.Name, Name: cell.AppEventsSecret}, &sec); err != nil {
		return fmt.Errorf("its key: %w", err)
	}
	body, err := json.Marshal(e)
	if err != nil {
		return err
	}
	base := s.Apps
	if base == "" {
		svc, err := cellv1.ServiceName(app.Spec.Access.Service, app.Name)
		if err != nil {
			return err
		}
		base = fmt.Sprintf("http://%s.app-%s.svc.cluster.local:%d", svc, app.Name, app.Spec.Access.Port)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+app.Spec.Access.PlatformEvents.Path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	at := strconv.FormatInt(time.Now().Unix(), 10)
	sig, err := signWebhook(string(sec.Data[cell.AppEventsKey]), e.ID, at, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/cloudevents+json")
	req.Header.Set("webhook-id", e.ID)
	req.Header.Set("webhook-timestamp", at)
	req.Header.Set("webhook-signature", sig)
	res, err := eventClient.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	_ = res.Body.Close()
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("it answered %s", res.Status)
	}
	return nil
}

// signWebhook signs a message as Standard Webhooks 1.0 does: HMAC-SHA256
// over id, time and body with the bytes of a whsec_ key.
func signWebhook(key, id, at string, body []byte) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(key, "whsec_"))
	if err != nil || len(raw) == 0 {
		return "", errors.New("the key of its events is none (whsec_ and base64)")
	}
	m := hmac.New(sha256.New, raw)
	_, _ = fmt.Fprintf(m, "%s.%s.", id, at)
	_, _ = m.Write(body)
	return "v1," + base64.StdEncoding.EncodeToString(m.Sum(nil)), nil
}
