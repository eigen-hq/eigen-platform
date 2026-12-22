package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/device"
)

type devices interface {
	AddDeviceCode(ctx context.Context, code, personID, person string, until time.Time) error
	CheckDeviceCode(ctx context.Context, code string) error
	JoinDevice(ctx context.Context, code, id, host, key string) (Device, error)
	SeenDevice(ctx context.Context, key string, report *device.Report) (Device, error)
	ChangeDevice(ctx context.Context, id, personID string, change func(*Device) error) (Device, error)
	Devices(ctx context.Context, personID string) ([]Device, error)
	RemoveDevice(ctx context.Context, id, personID string) (Device, error)
}

func TestMemoryDevices(t *testing.T) { testDevices(t, &Memory{}) }

func TestDBDevices(t *testing.T) { testDevices(t, testDB(t)) }

// testDevices: a code works once and only in its time, a computer joining
// again stays the same device, and a person reaches only their own.
func testDevices(t *testing.T, s devices) {
	ctx, later := context.Background(), time.Now().Add(time.Hour)
	for code, until := range map[string]time.Time{"c1": later, "c2": later, "c3": later, "old": time.Now().Add(-time.Minute)} {
		if err := s.AddDeviceCode(ctx, code, map[bool]string{true: "uid-ben", false: "uid-anna"}[code == "c3"], "someone", until); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.CheckDeviceCode(ctx, "c1"); err != nil {
		t.Fatalf("a fresh code: %v", err)
	}
	first, err := s.JoinDevice(ctx, "c1", "d1", "host", "k1")
	if err != nil || first.PersonID != "uid-anna" || first.Report != nil {
		t.Fatalf("join: %+v, %v", first, err)
	}
	for _, code := range []string{"c1", "old", "never"} {
		if _, err := s.JoinDevice(ctx, code, "x", "other", "kx"); !errors.Is(err, ErrNoDeviceCode) {
			t.Errorf("code %s: %v", code, err)
		}
		if err := s.CheckDeviceCode(ctx, code); !errors.Is(err, ErrNoDeviceCode) {
			t.Errorf("check of code %s: %v", code, err)
		}
	}
	yes := true
	if d, err := s.SeenDevice(ctx, "k1", &device.Report{Name: "laptop", Encrypted: &yes}); err != nil || d.Report == nil || d.Report.Name != "laptop" || d.Reported == nil {
		t.Fatalf("report: %+v, %v", d, err)
	}
	if d, err := s.SeenDevice(ctx, "k1", nil); err != nil || d.Report == nil || !*d.Report.Encrypted || d.Report.Restart != nil {
		t.Fatalf("a call without a report keeps the last: %+v, %v", d, err)
	}
	// What is decided about it stays when it joins again.
	now := time.Now().UTC().Truncate(time.Second)
	if _, err := s.ChangeDevice(ctx, "d1", "uid-ben", func(*Device) error { return nil }); !errors.Is(err, ErrNoDevice) {
		t.Errorf("somebody else's: %v", err)
	}
	if d, err := s.ChangeDevice(ctx, "d1", "uid-anna", func(d *Device) error { d.Care.Lost = &now; return nil }); err != nil || d.Care.Lost == nil {
		t.Fatalf("lost: %+v, %v", d, err)
	}
	if _, err := s.ChangeDevice(ctx, "d1", "", func(d *Device) error { d.Care.Lost = nil; return errors.New("no") }); err == nil {
		t.Error("a refused change went through")
	}
	again, err := s.JoinDevice(ctx, "c2", "d2", "host", "k2")
	if err != nil || again.ID != "d1" || again.Report != nil || again.Care.Lost == nil || !again.Care.Lost.Equal(now) {
		t.Fatalf("join again: %+v, %v", again, err)
	}
	if _, err := s.SeenDevice(ctx, "k1", nil); !errors.Is(err, ErrNoDevice) {
		t.Errorf("the key from before still works: %v", err)
	}
	if ben, err := s.JoinDevice(ctx, "c3", "d3", "host", "k3"); err != nil || ben.ID != "d3" {
		t.Fatalf("the same computer with another person: %+v, %v", ben, err)
	}
	if all, _ := s.Devices(ctx, ""); len(all) != 2 {
		t.Errorf("everybody's devices: %+v", all)
	}
	if mine, _ := s.Devices(ctx, "uid-ben"); len(mine) != 1 || mine[0].ID != "d3" {
		t.Errorf("Ben's devices: %+v", mine)
	}
	if _, err := s.RemoveDevice(ctx, "d1", "uid-ben"); !errors.Is(err, ErrNoDevice) {
		t.Errorf("Ben removed Anna's: %v", err)
	}
	if d, err := s.RemoveDevice(ctx, "d1", ""); err != nil || d.PersonID != "uid-anna" {
		t.Errorf("remove: %+v, %v", d, err)
	}
	if _, err := s.SeenDevice(ctx, "k2", nil); !errors.Is(err, ErrNoDevice) {
		t.Errorf("a removed device still reports: %v", err)
	}
}
