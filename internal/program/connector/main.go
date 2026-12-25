// Package connector brings the content of one app into the cell's context
// index.
// The operator runs it beside an app whose manifest names it (E-479,
// spec.connector), as `connector <name>`: it asks the app itself who may read
// what. Beside any other app a person turned Knowledge on for (E-920,
// spec.knowledge) it runs as `connector data` and reads the app's database,
// files and bucket. `connector text <file>` is a child of its own: it takes
// the words out of one file, with the rights of nobody.
package connector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/appdata"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/connector"
	"github.com/eigen-hq/eigen-platform/internal/s3"
)

func Main() {
	if len(os.Args) == 3 && os.Args[1] == "text" {
		if err := text(os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		slog.Error("connector", "error", err)
		os.Exit(1)
	}
}

func need(names ...string) error {
	for _, name := range names {
		if os.Getenv(name) == "" {
			return fmt.Errorf("%s is not set", name)
		}
	}
	return nil
}

func run() error {
	if len(os.Args) != 2 {
		return errors.New("usage: connector <name> | connector data")
	}
	if err := need("APP_URL", "DOCUMENTS_URL", "CONTEXT_KEY"); err != nil {
		return err
	}
	c := &connector.Connector{Documents: os.Getenv("DOCUMENTS_URL"), Key: os.Getenv("CONTEXT_KEY"), Log: slog.Default()}
	mux := http.NewServeMux()
	if os.Args[1] == "data" {
		// The garbage of a large round goes before the pod's limit is near.
		debug.SetMemoryLimit(96 << 20)
		cfg, err := dataConfig()
		if err != nil {
			return err
		}
		app := appdata.New(cfg)
		defer app.Close()
		c.App, c.Pace = app, 20*time.Millisecond
		mux.HandleFunc("POST "+cell.ConnectorLookPath, c.ServeLook)
	} else {
		if err := need("APP_ADDRESS", "APP_SECRET"); err != nil {
			return err
		}
		app, err := connector.New(os.Args[1], os.Getenv("APP_ADDRESS"), os.Getenv("APP_URL"), os.Getenv("APP_SECRET"))
		if err != nil {
			return err
		}
		c.App, c.Pace = app, 500*time.Millisecond
		mux.Handle("POST "+cell.ConnectorCheckPath, c)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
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

// dataConfig is where the operator says the app keeps its data
// (readerWorkload in internal/controller).
func dataConfig() (appdata.Config, error) {
	cfg := appdata.Config{URL: os.Getenv("APP_URL"), Volumes: os.Getenv("VOLUMES"), Tmp: os.TempDir(), Extract: extract, Log: slog.Default()}
	if left := os.Getenv("LEAVE_OUT"); left != "" {
		cfg.LeaveOut = strings.Split(left, "\n")
	}
	if shared := os.Getenv("SHARED"); shared != "" {
		if err := json.Unmarshal([]byte(shared), &cfg.Shared); err != nil {
			return cfg, fmt.Errorf("SHARED: %w", err)
		}
	}
	if engine := os.Getenv("DATABASE_ENGINE"); engine != "" {
		if err := need("DATABASE_ADDRESS", "DATABASE_NAME", "DATABASE_USER", "DATABASE_PASSWORD"); err != nil {
			return cfg, err
		}
		cfg.Database = &appdata.Server{Engine: engine, Addr: os.Getenv("DATABASE_ADDRESS"), Name: os.Getenv("DATABASE_NAME"),
			User: os.Getenv("DATABASE_USER"), Password: os.Getenv("DATABASE_PASSWORD"), Cert: []byte(os.Getenv("DATABASE_CERT"))}
	}
	if bucket := os.Getenv("BUCKET"); bucket != "" {
		if err := need("BUCKET_URL", "BUCKET_KEY", "BUCKET_SECRET"); err != nil {
			return cfg, err
		}
		cfg.Bucket = &s3.Client{URL: os.Getenv("BUCKET_URL"), Region: os.Getenv("BUCKET_REGION"), KeyID: os.Getenv("BUCKET_KEY"), Secret: os.Getenv("BUCKET_SECRET")}
		cfg.BucketName = bucket
	}
	return cfg, nil
}
