package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// NamesAddress tells the naming service the address of a cell that has its
// name from it (E-55): once a day, and as soon as the address in the cell's
// config is another than the one the service took last (E-449). So a zone
// that was lost or loaded from a copy names the cell's address again within
// a day. A send that failed is tried again at the next tick; what came of
// it is in ConfigMap cell.NamesAddressStatus, which the health check reads.
type NamesAddress struct {
	Client client.Client
	HTTP   *http.Client
	Now    func() time.Time
}

func (n *NamesAddress) Start(ctx context.Context) error {
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	for {
		if err := n.Run(ctx); err != nil {
			ctrl.Log.Error(err, "cell address at the naming service")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// Run sends the address if it is due.
func (n *NamesAddress) Run(ctx context.Context) error {
	now := time.Now()
	if n.Now != nil {
		now = n.Now()
	}
	cfg, err := cell.LoadConfig(ctx, n.Client)
	if err != nil || cfg.TLS != "names" || cfg.PublicAddress == "" {
		return err
	}
	var status corev1.ConfigMap
	if err := n.Client.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.NamesAddressStatus}, &status); client.IgnoreNotFound(err) != nil {
		return err
	}
	if !namesAddressDue(status.Data, cfg, now) {
		return nil
	}
	sent := n.send(ctx, cfg)
	if sent == nil {
		status.Data = map[string]string{"at": now.UTC().Format(time.RFC3339), "address": cfg.PublicAddress, "address6": cfg.Address6}
	} else {
		if status.Data == nil {
			status.Data = map[string]string{}
		}
		status.Data["error"] = sent.Error()
	}
	if status.ResourceVersion == "" {
		status.ObjectMeta = metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.NamesAddressStatus}
		return errors.Join(sent, n.Client.Create(ctx, &status))
	}
	return errors.Join(sent, n.Client.Update(ctx, &status))
}

// namesAddressDue tells whether the naming service needs to hear the cell's
// address: it took another one last, or none for a day. taken is the data
// of cell.NamesAddressStatus, which a failed send leaves but for its error.
func namesAddressDue(taken map[string]string, cfg cell.Config, now time.Time) bool {
	at, _ := time.Parse(time.RFC3339, taken["at"])
	return taken["address"] != cfg.PublicAddress || taken["address6"] != cfg.Address6 || now.Sub(at) >= 24*time.Hour
}

// send is the call of install.sh: both send the same addresses.
func (n *NamesAddress) send(ctx context.Context, cfg cell.Config) error {
	var names corev1.Secret
	if err := n.Client.Get(ctx, client.ObjectKey{Namespace: namesNamespace, Name: namesSecret}, &names); err != nil {
		return err
	}
	to, err := url.JoinPath(string(names.Data["url"]), "v0/cells", string(names.Data["label"]))
	if err != nil {
		return fmt.Errorf("the naming service's address: %w", err)
	}
	body, err := json.Marshal(map[string]string{"address": cfg.PublicAddress, "address6": cfg.Address6})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, to, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+string(names.Data["token"]))
	req.Header.Set("Content-Type", "application/json")
	resp, err := n.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusOK {
		return nil
	}
	// Admins and agents read this in the warning: only the service's own
	// error, quoted, never what else a server on the way answers.
	said := fmt.Sprintf("the naming service answered %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	var answer struct {
		Error string `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&answer); err != nil || answer.Error == "" {
		return errors.New(said)
	}
	return fmt.Errorf("%s: %.200q", said, answer.Error)
}
