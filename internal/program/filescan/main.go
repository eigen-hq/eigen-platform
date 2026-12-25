// Package filescan is the scan-only front of the cell's malware scanner
// (E-470): what apps and the mail server reach of it.
package filescan

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/filescan"
	_ "github.com/eigen-hq/eigen-platform/internal/memlimit"
)

func Main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	s := filescan.New(&filescan.Server{Clamd: os.Getenv("CLAMD"), Spool: os.Getenv("SPOOL"), State: os.Getenv("STATE"),
		API: os.Getenv("CELL_API"), Key: os.Getenv("CELL_API_KEY"), HTTP: &http.Client{Timeout: 2 * time.Minute}, Log: log})
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	failed := make(chan error, 4)
	for port, serve := range map[int]func(context.Context, net.Conn) error{cell.ScanICAP: s.ICAP, cell.ScanClamd: s.Stream, cell.ScanMilter: s.Milter} {
		go func() { failed <- s.Listen(ctx, ":"+strconv.Itoa(port), serve) }()
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /status", s.Status)
	web := &http.Server{Addr: ":" + strconv.Itoa(cell.ScanHTTP), Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { failed <- web.ListenAndServe() }()
	select {
	case <-ctx.Done():
		_ = web.Close()
	case err := <-failed:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("serve", "error", err)
			os.Exit(1)
		}
	}
}
