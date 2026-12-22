package api

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/mailcheck"
)

// checkOutsidePorts asks the naming service, which runs outside the cell,
// which of the cell's public ports the internet reaches now (E-538), and
// says each in words: open, blocked before the cell, refused at its
// address, or its mail server down.
func (s *Server) checkOutsidePorts(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	cfg, err := cell.LoadConfig(r.Context(), s.Kube)
	if err != nil {
		return err
	}
	if cfg.NamesURL == "" {
		return &Error{Status: http.StatusConflict, Code: "no-outside-check", Msg: "The cell has no checker outside it",
			Detail: "Only a service outside the cell sees its ports as the internet does, and this cell names no naming service.",
			Next:   []Step{{Text: "Set CELL_NAMES_URL to the naming service's https address and run the installer again."}}}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	mail, up := "", false
	if o != nil && o.asleep == 0 {
		// Inside the cell: does the mail server take its port?
		mail = o.address
		var d net.Dialer
		at, stop := context.WithTimeout(ctx, 3*time.Second)
		c, err := d.DialContext(at, "tcp", net.JoinHostPort(cell.OwnMailHost, strconv.Itoa(465)))
		stop()
		if up = err == nil; up {
			_ = c.Close()
		}
	}
	p, err := mailcheck.OutsidePorts(ctx, nil, cfg.NamesURL, cfg.PublicAddress, mail, cfg.Address, up, s.now())
	if err != nil {
		return upstream(http.StatusBadGateway, err, "The check from outside the cell did not answer")
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}
