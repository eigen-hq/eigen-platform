// Package sensor watches what apps do on its machine (E-515): it takes the
// hits of Falco's rules for apps on the machine and reads what the sandbox
// of own apps reports, and posts both to the platform API.
package sensor

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/eigen-hq/eigen-platform/internal/memlimit"
	"github.com/eigen-hq/eigen-platform/internal/sensor"
)

func Main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	r := &sensor.Relay{API: os.Getenv("CELL_API"), Key: os.Getenv("CELL_API_KEY"), HTTP: &http.Client{Timeout: 30 * time.Second}, Log: log}
	failed := make(chan error, 2)
	socket := os.Getenv("SANDBOX_SOCKET")
	go func() { failed <- sensor.Watch(ctx, socket, r.Found, log) }()
	// Sandboxes that started while the sensor was away report again, once
	// the socket listens.
	go func() {
		time.Sleep(2 * time.Second)
		sensor.Reattach(ctx, sensor.Runscs(os.Getenv("SANDBOX_DIR")), os.Getenv("SANDBOX_ROOT"), os.Getenv("SANDBOX_CONFIG"), log)
	}()
	go r.Run(ctx, 5*time.Second)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /falco", r.Falco)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	web := &http.Server{Addr: "127.0.0.1:2801", Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { failed <- web.ListenAndServe() }()
	select {
	case <-ctx.Done():
		_ = web.Close()
	case err := <-failed:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("sensor", "error", err)
			os.Exit(1)
		}
	}
}
