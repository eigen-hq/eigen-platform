package api

import (
	"context"
	"maps"
	"net/http"
	"slices"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/notify"
)

// A channel the cell's warnings go to besides mail (E-267). Its URL holds
// the service's token, so the API never gives it out.
type channelView struct {
	Name    string `json:"name"`
	Service string `json:"service"`
}

func (s *Server) listChannels(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	channels, err := notify.Read(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	out := []channelView{}
	for _, name := range slices.Sorted(maps.Keys(channels)) {
		out = append(out, channelView{name, notify.Service(channels[name])})
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// setChannel adds or replaces a channel. It is saved only once a test
// message reached it.
func (s *Server) setChannel(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req struct {
		URL string `json:"url"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	name := r.PathValue("name")
	if !remoteName.MatchString(name) {
		return errorf(http.StatusBadRequest, "This name does not work | It takes small letters, digits and dashes, 40 at most. | Try one like office-1.")
	}
	u, err := notify.URL(req.URL)
	if err != nil {
		return errorf(http.StatusBadRequest, "This address does not work | The cell cannot send there. | Copy the whole webhook address from the service again. | raw: %v", err)
	}
	if err := s.sendTest(r.Context(), name, u); err != nil {
		return err
	}
	if err := s.setSecretKey(r.Context(), notify.Secret, name, []byte(u)); err != nil {
		return err
	}
	s.bringMissed(r.Context(), cell.ToChannel+name)
	writeJSON(w, http.StatusOK, channelView{name, notify.Service(u)})
	return nil
}

func (s *Server) removeChannel(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	if err := s.setSecretKey(r.Context(), notify.Secret, r.PathValue("name"), nil); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// testChannel sends a test message to a channel.
func (s *Server) testChannel(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	channels, err := notify.Read(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	name := r.PathValue("name")
	u, ok := channels[name]
	if !ok {
		return errorf(http.StatusNotFound, "This channel is not there any more | %s was removed. | Connect it again if you want messages there.", name)
	}
	if err := s.sendTest(r.Context(), name, u); err != nil {
		return err
	}
	s.bringMissed(r.Context(), cell.ToChannel+name)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// bringMissed has the warnings way missed come within a minute, now that it
// works. Not noted, they come with its next try, within a day.
func (s *Server) bringMissed(ctx context.Context, way string) {
	if err := notify.Retry(ctx, s.Kube, way); err != nil {
		s.log().Warn("what a way missed waits for its next try", "way", way, "error", err)
	}
}

func (s *Server) sendTest(ctx context.Context, name, u string) error {
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	send := s.SendChannel
	if send == nil {
		send = notify.Send
	}
	company, zone, err := cell.Reads(ctx, s.Kube)
	if err != nil {
		return err
	}
	subject, body := cell.Letter{Subject: "It works: your cell reaches you here", Feels: cell.Glad,
		Say: []string{"This is only a test. From now on you hear here when your cell needs you."}, Raw: "channel " + name, Domain: cfg.Domain}.In(company, zone)
	if err := send(ctx, u, subject, body); err != nil {
		return errorf(http.StatusBadRequest, "The test message did not reach %s | The server is there, but it did not take it. | Check the address and what the server allows. | raw: %v", name, err)
	}
	return nil
}
