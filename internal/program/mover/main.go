// Package mover copies a company's mail, calendars, contacts and files from
// Microsoft 365 or Google Workspace into the cell (E-960). It runs only
// during such a move.
package mover

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/eigen-hq/eigen-platform/internal/memlimit"
	"github.com/eigen-hq/eigen-platform/internal/mover"
)

func Main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	api, err := url.Parse(os.Getenv("CELL_API"))
	mail, merr := url.Parse(os.Getenv("MAIL_SERVER"))
	if err != nil || merr != nil || api.Host == "" {
		log.Error("CELL_API and MAIL_SERVER are addresses", "error", err, "mail", merr)
		os.Exit(1)
	}
	hour, _ := time.ParseDuration(os.Getenv("HOUR"))
	m := &mover.Mover{API: api, Key: os.Getenv("CELL_API_KEY"), Mail: mail, MailPassword: os.Getenv("MAIL_PASSWORD"),
		Dir: os.Getenv("DIR"), Secrets: os.Getenv("SECRETS"), Vandelay: os.Getenv("VANDELAY"), Rclone: os.Getenv("RCLONE"),
		Front: "127.0.0.1:2580",
		HTTP:  &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
		Log:   log, Hour: hour}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	if err := m.Run(ctx); err != nil {
		log.Error("the move stands still", "error", err)
		os.Exit(1)
	}
}
