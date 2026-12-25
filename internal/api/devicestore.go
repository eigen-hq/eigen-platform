package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// StoreApp is an app computers can get from the store.
type StoreApp struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	What string `json:"what" said:"platform"`
}

// deviceSuggested are what most offices put on a computer first, for the
// page before anyone searches. A computer has a browser already.
var deviceSuggested = []StoreApp{
	{"org.libreoffice.LibreOffice", "LibreOffice", "Documents, tables and slides"},
	{"org.mozilla.thunderbird", "Thunderbird", "Mail and calendar"},
	{"org.mozilla.firefox", "Firefox", "Browser"},
	{"org.keepassxc.KeePassXC", "KeePassXC", "Keeps passwords"},
	{"org.videolan.VLC", "VLC", "Plays every video"},
	{"org.gimp.GIMP", "GIMP", "Edits pictures"},
	{"org.inkscape.Inkscape", "Inkscape", "Draws graphics"},
	{"com.nextcloud.desktopclient.nextcloud", "Nextcloud", "Keeps files the same everywhere"},
	{"im.riot.Riot", "Element", "Chat"},
	{"org.signal.Signal", "Signal", "Private messages"},
}

// storeSearch is Flathub's own search: the store is a standard (Flatpak
// remotes), searching one is not, so this is the one place that knows it.
// Nothing goes out but the words an admin typed.
var storeSearch = "https://flathub.org/api/v2/search"

var storeClient = &http.Client{Timeout: 10 * time.Second}

func (s *Server) searchStore(ctx context.Context, q string) ([]StoreApp, error) {
	if q == "" {
		return deviceSuggested, nil
	}
	body, err := json.Marshal(map[string]string{"query": q[:min(len(q), 100)]})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, storeSearch, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := storeClient.Do(req)
	if err != nil {
		return nil, noStore(err)
	}
	defer func() { _ = res.Body.Close() }()
	var got struct {
		Hits []struct {
			ID      string `json:"app_id"`
			Name    string `json:"name"`
			Summary string `json:"summary"`
			Type    string `json:"type"`
		} `json:"hits"`
	}
	if res.StatusCode != http.StatusOK {
		return nil, noStore(fmt.Errorf("%s", res.Status))
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&got); err != nil {
		return nil, noStore(err)
	}
	out := []StoreApp{}
	for _, h := range got.Hits {
		if len(out) < 12 && deviceAppID.MatchString(h.ID) && (h.Type == "" || strings.HasPrefix(h.Type, "desktop")) {
			out = append(out, StoreApp{h.ID, plain(h.Name), plain(h.Summary)})
		}
	}
	return out, nil
}

func noStore(err error) error {
	return &Error{Status: http.StatusBadGateway, Code: "store-away", Msg: "The app store does not answer right now", Detail: "Computers get their apps from Flathub, and it did not answer the search. The apps you chose before are not affected.",
		Next: []Step{{Text: "Search again in a minute.", Operation: "findDeviceApps"}}, Raw: err.Error()}
}
