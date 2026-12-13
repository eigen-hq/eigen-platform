package controller

import (
	"context"
	"time"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/dnszone"
)

// DNSRecords keeps the cell's records at the company's connected DNS zones
// in line (E-538): every 10 minutes it adds what is missing and corrects
// what the cell set or owns, such as its wildcard after the address moved
// (E-453) or a new app's own domain. A change of what someone else set
// waits for a person (setDNSRecords). What came of it is in ConfigMap
// dnszone.StatusConfigMap, which the health check reads.
type DNSRecords struct {
	Client client.Client
	Now    func() time.Time
}

func (d *DNSRecords) Start(ctx context.Context) error {
	tick := time.NewTicker(10 * time.Minute)
	defer tick.Stop()
	for {
		if err := d.Run(ctx); err != nil {
			ctrl.Log.Error(err, "DNS records at the company's zones")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
		}
	}
}

// Run looks at every needed record once; a cell without a connected zone
// keeps no run.
func (d *DNSRecords) Run(ctx context.Context) error {
	now := time.Now()
	if d.Now != nil {
		now = d.Now()
	}
	zones, err := dnszone.LoadZones(ctx, d.Client)
	if err != nil || len(zones) == 0 {
		return err
	}
	needed, err := dnszone.Needed(ctx, d.Client)
	if err != nil {
		return err
	}
	managed, _, err := dnszone.LoadStatus(ctx, d.Client)
	if err != nil {
		return err
	}
	at, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	steps := dnszone.Plan(at, zones, needed, managed)
	done := dnszone.Apply(at, steps, dnszone.Step.Auto)
	run := &dnszone.Run{At: now}
	for _, s := range steps {
		switch {
		case s.State == dnszone.Unknown:
			run.Failed = append(run.Failed, s)
		case s.State == dnszone.Change && !s.Auto():
			run.Waiting++
		}
	}
	for _, s := range done {
		if s.Error != "" {
			run.Failed = append(run.Failed, s)
		}
	}
	return dnszone.Remember(ctx, d.Client, done, run, now)
}
