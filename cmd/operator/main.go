// The cell operator.
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/healthz"
	"sigs.k8s.io/controller-runtime/pkg/log/zap"
	"sigs.k8s.io/controller-runtime/pkg/manager"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/controller"
	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/notify"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
)

func main() {
	ctrl.SetLogger(zap.New())
	run := run
	if len(os.Args) == 2 && os.Args[1] == "format" {
		run = bringFormat
	}
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// bringFormat brings the cell's stored data into this release's format and
// names what the release no longer runs, for the installer to take away
// (E-670; deploy/base/format.yaml).
func bringFormat() error {
	cfg, err := ctrl.GetConfig()
	if err != nil {
		return err
	}
	c, err := client.New(cfg, client.Options{Scheme: clientgoscheme.Scheme})
	if err != nil {
		return err
	}
	if err := format.Update(context.Background(), c, func(f string, args ...any) { fmt.Printf(f+"\n", args...) }); err != nil {
		return err
	}
	for _, o := range format.Retired(format.Base) {
		fmt.Println("gone", strings.ReplaceAll(o, "/", " "))
	}
	return nil
}

func run() error {
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		return err
	}
	if err := cellv1.AddToScheme(scheme); err != nil {
		return err
	}
	opts := controller.ManagerOptions(scheme)
	opts.HealthProbeBindAddress = ":8081"
	mgr, err := ctrl.NewManager(ctrl.GetConfigOrDie(), opts)
	if err != nil {
		return err
	}
	systemCAs, err := os.ReadFile("/etc/ssl/certs/ca-certificates.crt")
	if err != nil {
		return fmt.Errorf("system CA bundle: %w", err)
	}
	secret := os.Getenv("CELL_PLATFORM_SECRET")
	if secret == "" {
		return fmt.Errorf("CELL_PLATFORM_SECRET is not set")
	}
	gatewaySecret := os.Getenv("GATEWAY_CLIENT_SECRET")
	if gatewaySecret == "" {
		return fmt.Errorf("GATEWAY_CLIENT_SECRET is not set")
	}
	if controller.LoginProxyImage = os.Getenv("OAUTH2_PROXY_IMAGE"); controller.LoginProxyImage == "" {
		return fmt.Errorf("OAUTH2_PROXY_IMAGE is not set")
	}
	if controller.AnubisImage = os.Getenv("ANUBIS_IMAGE"); controller.AnubisImage == "" {
		return fmt.Errorf("ANUBIS_IMAGE is not set")
	}
	if controller.GateImage = os.Getenv("GATE_IMAGE"); controller.GateImage == "" {
		return fmt.Errorf("GATE_IMAGE is not set")
	}
	if controller.RelayImage = os.Getenv("RELAY_IMAGE"); controller.RelayImage == "" {
		return fmt.Errorf("RELAY_IMAGE is not set")
	}
	if controller.RelayDNSImage = os.Getenv("RELAY_DNS_IMAGE"); controller.RelayDNSImage == "" {
		return fmt.Errorf("RELAY_DNS_IMAGE is not set")
	}
	identity := &keycloak.Client{
		BaseURL:      env("KEYCLOAK_URL", "http://keycloak.cell-system.svc.cluster.local:8080"),
		ClientSecret: secret,
		HTTP:         &http.Client{Timeout: 20 * time.Second},
	}
	r := &controller.AppReconciler{
		Client:      mgr.GetClient(),
		Reader:      mgr.GetAPIReader(),
		Identity:    identity,
		People:      identity,
		Teams:       identity,
		SystemCAs:   systemCAs,
		BridgeImage: os.Getenv("BRIDGE_IMAGE"),
	}
	// Apps' own mail logins on the cell's mail server (E-341); a cell
	// without one has no admin password for it.
	if pw := os.Getenv("MAIL_ADMIN_PASSWORD"); pw != "" {
		url := os.Getenv("MAIL_URL")
		if url == "" {
			url = "http://mail.cell-system.svc.cluster.local:8080"
		}
		r.Mail = &stalwart.Client{URL: url, Password: pw, HTTP: cell.InsideHTTP(20 * time.Second)}
	}
	// What apps hand their first admin (E-420).
	if r.Run, err = controller.PodRun(mgr.GetConfig()); err != nil {
		return err
	}
	if r.Logs, err = controller.PodLogs(mgr.GetConfig()); err != nil {
		return err
	}
	if err := r.SetupWithManager(mgr); err != nil {
		return err
	}
	agentImage := os.Getenv("AGENT_IMAGE")
	if agentImage == "" {
		return fmt.Errorf("AGENT_IMAGE is not set")
	}
	controller.ConnectorImage = agentImage
	if err := (&controller.AgentTaskReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader()}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.AgentReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Identity: identity, Image: agentImage}).SetupWithManager(mgr); err != nil {
		return err
	}
	// What every assistant's client shares (E-430); the identity may still be starting.
	if err := mgr.Add(manager.RunnableFunc(func(ctx context.Context) error {
		for {
			err := identity.EnsureAssistants(ctx, controller.GatewayClient, gatewaySecret)
			if err == nil {
				return nil
			}
			ctrl.Log.Info("waiting to set up the assistants' client scope", "error", err.Error())
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(10 * time.Second):
			}
		}
	})); err != nil {
		return err
	}
	if controller.PostgresImage = os.Getenv("POSTGRES_IMAGE"); controller.PostgresImage == "" {
		return fmt.Errorf("POSTGRES_IMAGE is not set")
	}
	if controller.CacheImage = os.Getenv("VALKEY_IMAGE"); controller.CacheImage == "" {
		return fmt.Errorf("VALKEY_IMAGE is not set")
	}
	if controller.BucketImage = os.Getenv("GARAGE_IMAGE"); controller.BucketImage == "" {
		return fmt.Errorf("GARAGE_IMAGE is not set")
	}
	if controller.SFUImage = os.Getenv("LIVEKIT_IMAGE"); controller.SFUImage == "" {
		return fmt.Errorf("LIVEKIT_IMAGE is not set")
	}
	if controller.MariaDBImage = os.Getenv("MARIADB_IMAGE"); controller.MariaDBImage == "" {
		return fmt.Errorf("MARIADB_IMAGE is not set")
	}
	if controller.MySQLImage = os.Getenv("MYSQL_IMAGE"); controller.MySQLImage == "" {
		return fmt.Errorf("MYSQL_IMAGE is not set")
	}
	if controller.PoolerImage = os.Getenv("PGBOUNCER_IMAGE"); controller.PoolerImage == "" {
		return fmt.Errorf("PGBOUNCER_IMAGE is not set")
	}
	rclone := os.Getenv("RCLONE_IMAGE")
	if rclone == "" {
		return fmt.Errorf("RCLONE_IMAGE is not set")
	}
	r.RcloneImage = rclone
	restic := os.Getenv("RESTIC_IMAGE")
	if restic == "" {
		return fmt.Errorf("RESTIC_IMAGE is not set")
	}
	barman := os.Getenv("BARMAN_IMAGE")
	if barman == "" {
		return fmt.Errorf("BARMAN_IMAGE is not set")
	}
	exec, err := controller.PodExec(mgr.GetConfig())
	if err != nil {
		return err
	}
	tail, err := controller.PodTail(mgr.GetConfig())
	if err != nil {
		return err
	}
	if err := (&controller.BackupReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), ResticImage: restic, RcloneImage: rclone, BarmanImage: barman, Exec: exec, Tail: tail}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.RestoreReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), ResticImage: restic, BarmanImage: barman, RcloneImage: rclone, Restored: r.ForgetLogin, Exec: exec, Run: r.Run, Tail: tail}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.ExportReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), RcloneImage: rclone, Exec: exec, Tail: tail}).SetupWithManager(mgr); err != nil {
		return err
	}
	// The platform database, its backups and its standby (E-537).
	if err := mgr.Add(&controller.PlatformDB{Client: mgr.GetClient(), Reader: mgr.GetAPIReader()}); err != nil {
		return err
	}
	// What people set in the cell, and a lost cell's back (E-872).
	if err := mgr.Add(&controller.SettingsBackup{Client: mgr.GetClient(), Reader: mgr.GetAPIReader()}); err != nil {
		return err
	}
	// A lost cell's backups (E-522).
	if err := mgr.Add(&controller.BackupFinder{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), ResticImage: restic, Logs: r.Logs}); err != nil {
		return err
	}
	// An app's own admin commands run in its container (E-531).
	command, err := controller.PodCommand(mgr.GetConfig())
	if err != nil {
		return err
	}
	// A new password for an app's admin goes in on the command's input (E-635).
	commandInput, err := controller.PodCommandInput(mgr.GetConfig())
	if err != nil {
		return err
	}
	if err := (&controller.ChangeReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), ResticImage: restic, Command: command, CommandInput: commandInput}).SetupWithManager(mgr); err != nil {
		return err
	}
	builder := &controller.Builder{BuildKit: os.Getenv("BUILDKIT_IMAGE"), Railpack: os.Getenv("RAILPACK_IMAGE"), Source: os.Getenv("SOURCE_IMAGE"), Scanner: os.Getenv("OSV_SCANNER_IMAGE"),
		Trivy: os.Getenv("TRIVY_IMAGE"), Registry: &oci.Registry{Password: os.Getenv("REGISTRY_PASSWORD")}}
	if builder.BuildKit == "" || builder.Railpack == "" || builder.Source == "" || builder.Scanner == "" || builder.Trivy == "" || builder.Registry.Password == "" {
		return fmt.Errorf("BUILDKIT_IMAGE, RAILPACK_IMAGE, SOURCE_IMAGE, OSV_SCANNER_IMAGE, TRIVY_IMAGE and REGISTRY_PASSWORD must be set")
	}
	if err := (&controller.DeployReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Builder: builder, Logs: r.Logs}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.GatewayReconciler{Client: mgr.GetClient(), Identity: identity, SystemCAs: systemCAs}).SetupWithManager(mgr); err != nil {
		return err
	}
	// recipients are the admins' addresses; awake leaves out those in their
	// quiet hours (E-554), for warnings that can wait: the console keeps
	// them. Emergencies (data at risk, nobody able to work) go to all, but
	// to a person who chose the cell's channels for them (E-568) only while
	// the cell has one; urgent leaves those out.
	recipients := func(awake, urgent bool) func(ctx context.Context) ([]string, error) {
		return func(ctx context.Context) ([]string, error) {
			users, err := identity.ListUsers(ctx)
			if err != nil {
				return nil, err
			}
			loc, err := cell.Zone(ctx, mgr.GetAPIReader())
			if err != nil {
				return nil, err
			}
			now := time.Now()
			var channels map[string]string
			if urgent {
				if channels, err = notify.Read(ctx, mgr.GetAPIReader()); err != nil {
					return nil, err
				}
			}
			var to []string
			for _, u := range users {
				// A locked or removed admin gets no warnings (E-271).
				if u.Active && u.Email != "" && slices.Contains(u.Groups, cell.AdminGroup) && (!awake || !u.Preferences.Quiet(now, loc)) &&
					(!urgent || len(channels) == 0 || u.Preferences.Emergency != "channels") {
					to = append(to, u.Email)
				}
			}
			return to, nil
		}
	}
	admins, awake, urgent := recipients(false, false), recipients(true, false), recipients(false, true)
	// The nightly malware check, which cuts an app off on a find (E-463).
	if err := mgr.Add(&controller.MalwareChecker{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Builder: builder, Recipients: urgent}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.VulnChecker{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Builder: builder, Catalog: catalog.FS}); err != nil {
		return err
	}
	if err := (&controller.MailReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Identity: identity}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.AlertReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Recipients: urgent}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.WarningReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Recipients: awake, Everyone: urgent}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.TodoReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader()}).SetupWithManager(mgr); err != nil {
		return err
	}
	email := func(ctx context.Context, username string) (string, error) {
		users, err := identity.ListUsers(ctx)
		for _, u := range users {
			if u.Username == username {
				return u.Email, nil
			}
		}
		return "", err
	}
	if err := (&controller.ExpiryReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), LastUse: identity.LastUse, Email: email}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.ModelsReconciler{Client: mgr.GetClient(), OpenModelImage: os.Getenv("LLM_IMAGE"), PlatformKey: cell.PlatformModelKey(secret)}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.OfferedReconciler{Client: mgr.GetClient()}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.ModelReconciler{Client: mgr.GetClient(), Image: os.Getenv("LLM_IMAGE")}).SetupWithManager(mgr); err != nil {
		return err
	}
	idle := &controller.IdleReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader()}
	if held, ok := r.Mail.(controller.MailHeld); ok {
		idle.Mail = held
	}
	if err := idle.SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.SearchReconciler{Client: mgr.GetClient(), Image: os.Getenv("SEARCH_IMAGE")}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.CertificateReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader()}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.JoinKeyReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader()}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.MeshReconciler{Client: mgr.GetClient()}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := (&controller.BackupTargetReconciler{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), RcloneImage: rclone}).SetupWithManager(mgr); err != nil {
		return err
	}
	if err := mgr.Add(&controller.HealthChecker{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Recipients: urgent,
		Metrics: health.StoreQuery(""), Record: func(ctx context.Context, nodes []corev1.Node, pods []corev1.Pod) error {
			return cell.RecordUnusedImages(ctx, "", nodes, pods)
		}}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.Summary{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Recipients: admins}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.Rounds{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Recipients: admins}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.RestoreTester{Client: mgr.GetClient(), Reader: mgr.GetAPIReader()}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.FileRoom{Client: mgr.GetClient(), Reader: mgr.GetAPIReader()}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.RoomKeeper{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Metrics: health.StoreQuery("")}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.MailHealth{Client: mgr.GetClient()}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.MailBackup{Client: mgr.GetClient(), ResticImage: restic}); err != nil {
		return err
	}
	knot := os.Getenv("KNOT_IMAGE")
	if knot == "" {
		return fmt.Errorf("KNOT_IMAGE is not set")
	}
	if err := mgr.Add(&controller.NamesBackup{Client: mgr.GetClient(), ResticImage: restic, KnotImage: knot}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.DNSRecords{Client: mgr.GetClient()}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.ServedHosts{Client: mgr.GetClient(), Reader: mgr.GetAPIReader()}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.NamesAddress{Client: mgr.GetClient(), HTTP: &http.Client{Timeout: 30 * time.Second}}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.ModelRoom{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Metrics: health.StoreQuery("")}); err != nil {
		return err
	}
	// The malware scanner for files and mail, while something uses it (E-470),
	// then voice input and reading aloud, while there is room (E-750).
	if err := mgr.Add(&controller.Scanner{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Image: os.Getenv("CLAMAV_IMAGE"), Front: agentImage,
		HTTP: &http.Client{Timeout: 45 * time.Second}, Logs: r.Logs,
		Extras: &controller.Extras{Client: mgr.GetClient(), Reader: mgr.GetAPIReader()}}); err != nil {
		return err
	}
	// What copies while a company moves over from Microsoft or Google (E-960).
	if err := mgr.Add(&controller.Switchover{Client: mgr.GetClient(), Reader: mgr.GetAPIReader()}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.ProbeTargets{Client: mgr.GetClient()}); err != nil {
		return err
	}
	if err := mgr.Add(&controller.Updater{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), Catalog: catalog.FS}); err != nil {
		return err
	}
	// The platform's own releases (E-750).
	if err := mgr.Add(&controller.PlatformUpdater{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), HTTP: &http.Client{Timeout: 30 * time.Second}}); err != nil {
		return err
	}
	// Apps that ask for the cell's people get them pushed over SCIM (E-428).
	if err := mgr.Add(&controller.Provisioner{Client: mgr.GetClient(), Reader: mgr.GetAPIReader(), People: identity,
		HTTP: &http.Client{Timeout: 20 * time.Second}}); err != nil {
		return err
	}
	if err := mgr.AddHealthzCheck("ping", healthz.Ping); err != nil {
		return err
	}
	if err := mgr.AddReadyzCheck("ping", healthz.Ping); err != nil {
		return err
	}
	return mgr.Start(ctrl.SetupSignalHandler())
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
