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

const usage = `usage: cellctl <command> [--json]

commands:
  status                         state of the cell base services
  planned <machine> <for>|end    planned work on a machine for a while (such
                                 as 2h, at most 24h), or end it: its watchdog
                                 and the health checks leave it alone

  --json                         the result as one JSON document, for programs
`

func main() {
	args, asJSON := takeJSON(os.Args[1:])
	out := output{os.Stdout, asJSON}
	if len(args) == 0 {
		os.Exit(out.fail(2, usage))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	switch args[0] {
	case "status":
		c, err := kubeClient()
		if err != nil {
			os.Exit(out.fail(1, "%v", err))
		}
		os.Exit(status(ctx, c, out))
	case "planned":
		c, err := kubeClient()
		if err != nil {
			os.Exit(out.fail(1, "%v", err))
		}
		os.Exit(planned(ctx, c, args[1:], out, time.Now()))
	default:
		os.Exit(out.fail(2, usage))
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
