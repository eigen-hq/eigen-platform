package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/webpush"
)

type notices interface {
	ConnectBrowser(ctx context.Context, b NoticeBrowser) (NoticeBrowser, error)
	NoticeBrowsers(ctx context.Context, personID string) ([]NoticeBrowser, error)
	DisconnectBrowser(ctx context.Context, personID string, id int64) error
	BrowserHeard(ctx context.Context, id int64, at time.Time) error
	Heard(ctx context.Context) (map[string]Heard, error)
	SetHeard(ctx context.Context, personID string, h Heard) error
	ForgetPerson(ctx context.Context, id string) error
}

func TestMemoryNotices(t *testing.T) { testNotices(t, &Memory{}) }

func TestDBNotices(t *testing.T) { testNotices(t, testDB(t)) }

// A browser belongs to who uses it now, a person sees and removes only their
// own, and what they know stays by day (E-1140).
func testNotices(t *testing.T, db notices) {
	ctx := context.Background()
	at := func(n string) webpush.Browser {
		return webpush.Browser{Endpoint: "https://push.example/" + n, Key: "k" + n, Auth: "a" + n}
	}
	connect := func(id, name string, b webpush.Browser) NoticeBrowser {
		t.Helper()
		out, err := db.ConnectBrowser(ctx, NoticeBrowser{PersonID: id, Name: name, Browser: b})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	of := func(id string) (names []string) {
		t.Helper()
		all, err := db.NoticeBrowsers(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range all {
			names = append(names, b.PersonID+"'s "+b.Name)
		}
		return names
	}
	phone := connect("lea", "iPhone", at("1"))
	connect("lea", "Firefox", at("2"))
	connect("ben", "Android", at("3"))
	if phone.ID == 0 || phone.At.IsZero() || phone.LastAt != nil || phone.Auth != "a1" {
		t.Fatalf("connected as %+v", phone)
	}
	// It connects again with new keys, then somebody else uses it.
	renewed := at("1")
	renewed.Key = "new"
	if again := connect("lea", "Lea's iPhone", renewed); again.ID != phone.ID || again.Key != "new" || again.Name != "Lea's iPhone" {
		t.Errorf("connected again as %+v", again)
	}
	connect("ben", "Firefox", at("2"))
	if got, want := of(""), []string{"lea's Lea's iPhone", "ben's Firefox", "ben's Android"}; !slices.Equal(got, want) {
		t.Errorf("everybody's: %v, want %v", got, want)
	}
	if err := db.DisconnectBrowser(ctx, "ben", phone.ID); !errors.Is(err, ErrNoNoticeBrowser) {
		t.Errorf("Ben removes Lea's: %v", err)
	}
	now := time.Date(2026, 12, 25, 7, 0, 0, 0, time.UTC)
	if err := db.BrowserHeard(ctx, phone.ID, now); err != nil {
		t.Fatal(err)
	}
	if got, _ := db.NoticeBrowsers(ctx, "lea"); len(got) != 1 || got[0].LastAt == nil || !got[0].LastAt.Equal(now) {
		t.Errorf("Lea's after a message: %+v", got)
	}
	if err := db.DisconnectBrowser(ctx, "lea", phone.ID); err != nil || len(of("lea")) != 0 {
		t.Errorf("Lea removes hers: %v, left %v", err, of("lea"))
	}
	for i := range MaxNoticeBrowsers {
		connect("mira", "Tab", at(fmt.Sprintf("m%d", i)))
	}
	if _, err := db.ConnectBrowser(ctx, NoticeBrowser{PersonID: "mira", Browser: at("more")}); !errors.Is(err, ErrNoticeBrowsers) {
		t.Errorf("one too many: %v", err)
	}
	connect("mira", "Tab", at("m0"))

	for _, h := range []Heard{{Items: []string{"change:a", "app:crm:1"}, Morning: "2026-12-25"}, {Items: []string{"app:crm:1"}}} {
		if err := db.SetHeard(ctx, "lea", h); err != nil {
			t.Fatal(err)
		}
	}
	if err := db.SetHeard(ctx, "ben", Heard{}); err != nil {
		t.Fatal(err)
	}
	heard, err := db.Heard(ctx)
	if err != nil || len(heard) != 2 || !slices.Equal(heard["lea"].Items, []string{"app:crm:1"}) || heard["lea"].Morning != "2026-12-25" || heard["ben"].Morning != "" {
		t.Errorf("heard %+v %v", heard, err)
	}
	for _, id := range []string{"mira", "lea"} {
		if err := db.ForgetPerson(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if heard, _ := db.Heard(ctx); len(of("mira")) != 0 || len(of("ben")) != 2 || len(heard) != 1 {
		t.Errorf("after Mira and Lea are forgotten: %v, %v, %+v", of("mira"), of("ben"), heard)
	}
}
