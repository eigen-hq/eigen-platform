package api

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

// maxMailNews is the most the mail server says at once: a few hundred mails.
const maxMailNews = 1 << 20

// MailNews hears from the mail server that mail reached a mailbox, and nudges
// the assistant of whose it is (E-1654). Only the mail server and the model
// gateway reach its port.
func MailNews(kube client.WithWatch, log *slog.Logger) http.Handler {
	s := &Server{Kube: kube, Log: log}
	return http.HandlerFunc(s.takeMailNews)
}

func (s *Server) takeMailNews(w http.ResponseWriter, r *http.Request) {
	news, err := stalwart.ReadNews(http.MaxBytesReader(w, r.Body, maxMailNews))
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	var apps cellv1.AppList
	if err := s.Kube.List(r.Context(), &apps); err != nil {
		s.log().Warn("nobody heard of new mail", "error", err)
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusAccepted)
	for i := range apps.Items {
		a := &apps.Items[i]
		if !a.Spec.IsAssistant() || a.Spec.Assistant.Paused || a.Status.Phase != cellv1.PhaseReady {
			continue
		}
		if slices.ContainsFunc(news, func(n stalwart.News) bool {
			// The name of a mailbox is its person's; what it wrote them itself
			// is no news to it.
			from, _, _ := strings.Cut(n.From, "@")
			return from != a.Name && slices.ContainsFunc(n.To, func(to string) bool {
				name, _, _ := strings.Cut(to, "@")
				return strings.EqualFold(name, a.Spec.Owner)
			})
		}) {
			go s.nudge(context.WithoutCancel(r.Context()), a)
		}
	}
}

// nudge tells an assistant that something came. One that does not hear it
// finds it with its next look.
func (s *Server) nudge(ctx context.Context, a *cellv1.App) {
	ctx, stop := context.WithTimeout(ctx, 20*time.Second)
	defer stop()
	if _, status, err := s.deskCall(ctx, a, http.MethodPost, deskAt+"/news", strings.NewReader("{}"), maxTalk); err != nil {
		s.log().Info("an assistant did not hear that something came", "app", a.Name, "error", err)
	} else if status >= 300 && status != http.StatusNotFound { // 404: an older version of it
		s.log().Info("an assistant did not hear that something came", "app", a.Name, "status", status)
	}
}
