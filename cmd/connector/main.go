// The connector brings the content of one app into the cell's context index
// and tells the API who may read it (E-479): the operator runs it beside an
// app whose manifest names it (spec.connector).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/connector"
)

func main() {
	if err := run(); err != nil {
		slog.Error("connector", "error", err)
		os.Exit(1)
	}
}

func run() error {
	if len(os.Args) != 2 {
		return errors.New("usage: connector <name>")
	}
	for _, name := range []string{"APP_ADDRESS", "APP_URL", "APP_SECRET", "DOCUMENTS_URL", "CONTEXT_KEY"} {
		if os.Getenv(name) == "" {
			return fmt.Errorf("%s is not set", name)
		}
	}
	app, err := connector.New(os.Args[1], os.Getenv("APP_ADDRESS"), os.Getenv("APP_URL"), os.Getenv("APP_SECRET"))
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	c := &connector.Connector{App: app, Documents: os.Getenv("DOCUMENTS_URL"), Key: os.Getenv("CONTEXT_KEY"), Pace: 500 * time.Millisecond, Log: slog.Default()}
	mux := http.NewServeMux()
	mux.Handle("POST "+cell.ConnectorCheckPath, c)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("ok\n")) })
	srv := &http.Server{Addr: fmt.Sprintf(":%d", cell.ConnectorPort), Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go c.Run(ctx)
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
