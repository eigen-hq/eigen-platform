// cellctl is the admin CLI of a cell.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"time"

	"k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

const usage = `usage: cellctl <command>

commands:
  status                         state of the cell base services
  planned <machine> <for>|end    planned work on a machine for a while (such
                                 as 2h, at most 24h), or end it: its watchdog
                                 and the health checks leave it alone
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	switch os.Args[1] {
	case "status":
		c, err := kubeClient()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(status(ctx, c, os.Stdout))
	case "planned":
		c, err := kubeClient()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(planned(ctx, c, os.Args[2:], os.Stdout, time.Now()))
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
}

func kubeClient() (client.Client, error) {
	cfg, err := ctrl.GetConfig()
	if err != nil {
		return nil, fmt.Errorf("kubeconfig: %w", err)
	}
	// The health checks read apps and backups too.
	if err := cellv1.AddToScheme(scheme.Scheme); err != nil {
		return nil, err
	}
	return client.New(cfg, client.Options{})
}
