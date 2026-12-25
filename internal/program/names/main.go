// Package names is the naming service (E-55): addresses and certificate challenges for cells
// under a zone on any DNS server that takes signed dynamic updates (RFC 2136,
// E-439). Configuration from the environment: NAMES_ZONE, NAMES_DNS_SERVER
// (the zone's primary, host:port), NAMES_DNS_KEY (TSIG key,
// [algorithm:]name:secret), NAMES_NAMESERVERS (the zone's nameservers, E-443:
// "ns1=IPv4[,IPv6] ns2=..."), NAMES_KEYS (registration keys, comma separated),
// NAMES_SECRET (signs the cells' tokens), NAMES_BLOCKED (labels taken away
// from their cells, E-453, separated by spaces), NAMES_PORT_CONTROL (host:port
// of a server known to take port 25, E-538).
package names

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	_ "github.com/eigen-hq/eigen-platform/internal/memlimit"
	"github.com/eigen-hq/eigen-platform/internal/names"
)

func Main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	need := func(k string) string {
		v := os.Getenv(k)
		if v == "" {
			log.Error("missing setting", "name", k)
			os.Exit(1)
		}
		return v
	}
	zone := need("NAMES_ZONE")
	key := need("NAMES_DNS_KEY")
	if _, _, _, err := names.ParseKey(key); err != nil {
		log.Error("NAMES_DNS_KEY", "error", err)
		os.Exit(1)
	}
	s := &names.Server{
		Zone:    zone,
		Keys:    strings.Split(need("NAMES_KEYS"), ","),
		Secret:  []byte(need("NAMES_SECRET")),
		Blocked: strings.Fields(os.Getenv("NAMES_BLOCKED")),
		DNS:     &names.RFC2136{Server: need("NAMES_DNS_SERVER"), Zone: zone, Key: key},
		Ports:   &names.Ports{Control: os.Getenv("NAMES_PORT_CONTROL")},
		Log:     log,
	}
	srv := &http.Server{Addr: ":8080", Handler: s.Handler(), ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	go func() {
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
	}()
	// The zone's own nameservers, at the machines' current addresses (E-443);
	// tried until the DNS server takes them, as it may start after us.
	if spec := os.Getenv("NAMES_NAMESERVERS"); spec != "" {
		ns, err := names.ParseNameservers(spec)
		if err != nil {
			log.Error("NAMES_NAMESERVERS", "error", err)
			os.Exit(1)
		}
		go func() {
			for {
				err := s.Nameservers(ctx, ns)
				if err == nil {
					log.Info("nameservers set", "nameservers", spec)
					return
				}
				log.Error("setting the nameservers", "error", err)
				select {
				case <-ctx.Done():
					return
				case <-time.After(10 * time.Second):
				}
			}
		}()
	}
	// The names of cells that are gone or blocked go: now, and every hour.
	go func() {
		for {
			wait := time.Hour
			if err := s.Sweep(ctx); err != nil {
				log.Error("removing the names of gone cells", "error", err)
				wait = time.Minute
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
	}()
	log.Info("naming service", "zone", zone)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		log.Error("serve", "error", err)
		os.Exit(1)
	}
}
