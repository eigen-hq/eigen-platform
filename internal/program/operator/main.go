// Package operator is the cell's operator.
package operator

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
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

func Main() {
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
// tells the installer (bring_format in deploy/lib.sh) whether people wait for
// this release's API (E-1580), and what the release no longer runs, for it to
// take away (E-670; deploy/base/format.yaml).
func bringFormat() error {
	cfg, err := ctrl.GetConfig()
	if err != nil {
		return err
	}
	c, err := client.New(cfg, client.Options{Scheme: clientgoscheme.Scheme})
	if err != nil {
		return err
	}
	waits, err := format.Update(context.Background(), c, func(f string, args ...any) { fmt.Printf(f+"\n", args...) })
	if err != nil {
		return err
	}
	if waits {
		fmt.Println("next cell-api")
	}
	for _, o := range format.Retired(format.Base) {
		fmt.Println("gone", strings.ReplaceAll(o, "/", " "))
	}
	return nil
}

// images are the images the operator runs things in, by the variable that
// names each; all must be set.
func images(s *settings) map[string]*string {
	return map[string]*string{
		"OAUTH2_PROXY_IMAGE":      &controller.LoginProxyImage,
		"ANUBIS_IMAGE":            &controller.AnubisImage,
		"GATE_IMAGE":              &controller.GateImage,
		"RELAY_IMAGE":             &controller.RelayImage,
		"RELAY_DNS_IMAGE":         &controller.RelayDNSImage,
		"AGENT_IMAGE":             &controller.ConnectorImage,
		"POSTGRES_IMAGE":          &controller.PostgresImage,
		"PLATFORM_POSTGRES_IMAGE": &controller.PlatformPostgresImage,
		"PGVECTOR_IMAGE":          &controller.VectorImage,
		"VALKEY_IMAGE":            &controller.CacheImage,
		"GARAGE_IMAGE":            &controller.BucketImage,
		"LIVEKIT_IMAGE":           &controller.SFUImage,
		"MARIADB_IMAGE":           &controller.MariaDBImage,
		"MYSQL_IMAGE":             &controller.MySQLImage,
		"PGBOUNCER_IMAGE":         &controller.PoolerImage,
		"RCLONE_IMAGE":            &s.rclone,
		"RESTIC_IMAGE":            &s.restic,
		"BARMAN_IMAGE":            &s.barman,
		"KNOT_IMAGE":              &s.knot,
	}
}

// settings are what the deployment tells the operator.
type settings struct {
	secret, gatewaySecret        string
	rclone, restic, barman, knot string
	builder                      *controller.Builder
	systemCAs                    []byte
}

func readSettings() (*settings, error) {
	s := &settings{}
	set := images(s)
	set["CELL_PLATFORM_SECRET"], set["GATEWAY_CLIENT_SECRET"] = &s.secret, &s.gatewaySecret
	for _, name := range slices.Sorted(maps.Keys(set)) {
		if *set[name] = os.Getenv(name); *set[name] == "" {
			return nil, fmt.Errorf("%s is not set", name)
		}
	}
	// None while every version a backup may be of is the current one.
	controller.PostgresBefore = strings.Fields(os.Getenv("POSTGRES_BEFORE"))
	s.builder = &controller.Builder{BuildKit: os.Getenv("BUILDKIT_IMAGE"), Railpack: os.Getenv("RAILPACK_IMAGE"), Source: os.Getenv("SOURCE_IMAGE"), Scanner: os.Getenv("OSV_SCANNER_IMAGE"),
		Trivy: os.Getenv("TRIVY_IMAGE"), Registry: &oci.Registry{Password: os.Getenv("REGISTRY_PASSWORD")}}
	if b := s.builder; b.BuildKit == "" || b.Railpack == "" || b.Source == "" || b.Scanner == "" || b.Trivy == "" || b.Registry.Password == "" {
		return nil, fmt.Errorf("BUILDKIT_IMAGE, RAILPACK_IMAGE, SOURCE_IMAGE, OSV_SCANNER_IMAGE, TRIVY_IMAGE and REGISTRY_PASSWORD must be set")
	}
	var err error
	if s.systemCAs, err = os.ReadFile("/etc/ssl/certs/ca-certificates.crt"); err != nil {
		return nil, fmt.Errorf("system CA bundle: %w", err)
	}
	return s, nil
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
	s, err := readSettings()
	if err != nil {
		return err
	}
	identity := &keycloak.Client{
		BaseURL:      env("KEYCLOAK_URL", "http://keycloak.cell-system.svc.cluster.local:8080"),
		ClientSecret: s.secret,
		HTTP:         &http.Client{Timeout: 20 * time.Second},
	}
	in, err := reachPods(mgr.GetConfig())
	if err != nil {
		return err
	}
	if err := setUp(mgr, s, identity, in); err != nil {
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

// pods is how the operator reaches into containers.
type pods struct {
	exec controller.Exec
	tail controller.TailLogs
	run  controller.Run
	logs controller.Logs
	// command runs an app's own admin commands in its container (E-531);
	// with commandInput a new password for an app's admin goes in on the
	// command's input (E-635).
	command      controller.Run
	commandInput controller.RunInput
	// input has an app make a person's key (E-1196): the key is its output.
	input controller.RunInput
}

func reachPods(cfg *rest.Config) (p pods, err error) {
	if p.exec, err = controller.PodExec(cfg); err != nil {
		return p, err
	}
	if p.tail, err = controller.PodTail(cfg); err != nil {
		return p, err
	}
	if p.run, err = controller.PodRun(cfg); err != nil {
		return p, err
	}
	if p.logs, err = controller.PodLogs(cfg); err != nil {
		return p, err
	}
	if p.command, err = controller.PodCommand(cfg); err != nil {
		return p, err
	}
	if p.commandInput, err = controller.PodCommandInput(cfg); err != nil {
		return p, err
	}
	p.input, err = controller.PodInput(cfg)
	return p, err
}

// setUp adds everything the operator does to its manager: what follows
// objects of the cell, and what looks at the cell by the clock.
func setUp(mgr ctrl.Manager, s *settings, identity *keycloak.Client, in pods) error {
	kube, live := mgr.GetClient(), controller.HistoryReader(mgr.GetAPIReader())
	apps := &controller.AppReconciler{Client: kube, Reader: live, Identity: identity, People: identity, SignIns: identity, Teams: identity,
		SystemCAs: s.systemCAs, BridgeImage: os.Getenv("BRIDGE_IMAGE"), RcloneImage: s.rclone,
		// What apps hand their first admin (E-420).
		Run: in.run, Logs: in.logs}
	// A service that nobody uses sleeps.
	idle := &controller.IdleReconciler{Client: kube, Reader: live}
	settings, uploads := &controller.SettingsBackup{Client: kube, Reader: live}, &controller.MailBackup{Client: kube, ResticImage: s.restic}
	programs := &controller.ProgramsKeeper{Client: kube, Reader: live, Registry: s.builder.Registry, ResticImage: s.restic, SourceImage: s.builder.Source}
	// The whole cell to a new server (E-1862).
	moves := &controller.MoveOut{Client: kube, Reader: live, Settings: settings, Uploads: uploads}
	// Apps' own mail logins on the cell's mail server (E-341); a cell
	// without one has no admin password for it.
	if pw := os.Getenv("MAIL_ADMIN_PASSWORD"); pw != "" {
		mail := &stalwart.Client{URL: env("MAIL_URL", "http://mail.cell-system.svc.cluster.local:8080"), Password: pw, HTTP: cell.InsideHTTP(20 * time.Second)}
		apps.Mail, idle.Mail, moves.Mail = mail, mail, mail
	}
	idle.Mesh = controller.CountMesh("http://cell-mesh."+cell.SystemNamespace+".svc:9090/metrics", cell.InsideHTTP(10*time.Second))
	to := addresses{kube: kube, live: live, identity: identity}

	for _, c := range []interface {
		SetupWithManager(mgr ctrl.Manager) error
	}{
		apps,
		&controller.AgentTaskReconciler{Client: kube, Reader: live},
		&controller.AgentReconciler{Client: kube, Reader: live, Identity: identity, Image: controller.ConnectorImage},
		&controller.BackupReconciler{Client: kube, Reader: live, ResticImage: s.restic, RcloneImage: s.rclone, BarmanImage: s.barman, Exec: in.exec, Tail: in.tail},
		&controller.RestoreReconciler{Client: kube, Reader: live, ResticImage: s.restic, BarmanImage: s.barman, RcloneImage: s.rclone, Restored: apps.ForgetLogin, Exec: in.exec, Run: in.run, Tail: in.tail},
		&controller.ExportReconciler{Client: kube, Reader: live, RcloneImage: s.rclone, Exec: in.exec, Tail: in.tail},
		&controller.ChangeReconciler{Client: kube, Reader: live, ResticImage: s.restic, Command: in.command, CommandInput: in.commandInput},
		&controller.DeployReconciler{Client: kube, Reader: live, Builder: s.builder, Logs: in.logs},
		&controller.GatewayReconciler{Client: kube, Identity: identity, SystemCAs: s.systemCAs},
		&controller.MailReconciler{Client: kube, Reader: live, Identity: identity},
		&controller.AlertReconciler{Client: kube, Reader: live, Recipients: to.urgent},
		&controller.WarningReconciler{Client: kube, Reader: live, Recipients: to.awake, Everyone: to.urgent},
		&controller.TodoReconciler{Client: kube, Reader: live},
		&controller.ExpiryReconciler{Client: kube, Reader: live, LastUse: identity.LastUse, Email: to.of},
		&controller.ModelsReconciler{Client: kube, PlatformKey: cell.PlatformModelKey(s.secret), Lists: controller.GatewayModels(cell.PlatformModelKey(s.secret))},
		&controller.OfferedReconciler{Client: kube},
		&controller.PersonKeyReconciler{Client: kube, Reader: live, Input: in.input},
		&controller.ModelReconciler{Client: kube, Image: os.Getenv("LLM_IMAGE")},
		idle,
		&controller.SearchReconciler{Client: kube, Image: os.Getenv("SEARCH_IMAGE")},
		&controller.CertificateReconciler{Client: kube, Reader: live},
		&controller.DoorReconciler{Client: kube},
		// Apps that ask for the cell's people get them pushed over SCIM (E-428).
		&controller.Provisioner{Client: kube, Reader: live, People: identity, HTTP: &http.Client{Timeout: 20 * time.Second}},
		&controller.JoinKeyReconciler{Client: kube, Reader: live},
		&controller.MeshReconciler{Client: kube},
		&controller.BackupTargetReconciler{Client: kube, Reader: live, RcloneImage: s.rclone, Rule: controller.BucketRule},
	} {
		if err := c.SetupWithManager(mgr); err != nil {
			return err
		}
	}

	metrics := health.StoreQuery("")
	for _, r := range []manager.Runnable{
		// What every assistant's client shares (E-430).
		assistants(identity, s.gatewaySecret),
		// The platform database, its backups and its standby (E-537).
		&controller.PlatformDB{Client: kube, Reader: live},
		// What people set in the cell, and a lost cell's back (E-872).
		settings,
		// A lost cell's backups (E-522).
		&controller.BackupFinder{Client: kube, Reader: live, ResticImage: s.restic, Logs: in.logs},
		// The nightly malware check, which cuts an app off on a find (E-463).
		&controller.MalwareChecker{Client: kube, Reader: live, Builder: s.builder, Recipients: to.urgent},
		&controller.VulnChecker{Client: kube, Reader: live, Builder: s.builder, Catalog: catalog.FS},
		&controller.HealthChecker{Client: kube, Reader: live, Recipients: to.urgent, Metrics: metrics,
			Record: func(ctx context.Context, nodes []corev1.Node, pods []corev1.Pod) error {
				return cell.RecordUnusedImages(ctx, "", nodes, pods)
			}},
		&controller.Later{Client: kube, Recipients: to.awake, Everyone: to.urgent},
		&controller.Summary{Client: kube, Reader: live, Recipients: to.all},
		&controller.Rounds{Client: kube, Reader: live, Recipients: to.all},
		&controller.RestoreTester{Client: kube, Reader: live},
		&controller.FileRoom{Client: kube, Reader: live},
		&controller.RoomKeeper{Client: kube, Reader: live, Metrics: metrics},
		&controller.ImageKeeper{Client: kube, Reader: live, Registry: &oci.Registry{User: oci.Keeper, Password: os.Getenv("REGISTRY_KEEPER_PASSWORD")}},
		&controller.MailHealth{Client: kube},
		uploads,
		// The programs the cell built itself, and a lost cell's back (E-1863).
		programs,
		moves,
		&controller.NamesBackup{Client: kube, ResticImage: s.restic, KnotImage: s.knot},
		&controller.DNSRecords{Client: kube},
		&controller.ServedHosts{Client: kube, Reader: live},
		&controller.NamesAddress{Client: kube, HTTP: &http.Client{Timeout: 30 * time.Second}},
		&controller.ModelRoom{Client: kube, Reader: live, Metrics: metrics},
		// The malware scanner for files and mail, while something uses it (E-470),
		// then voice input and reading aloud, while there is room (E-750).
		&controller.Scanner{Client: kube, Reader: live, Image: os.Getenv("CLAMAV_IMAGE"), Front: controller.ConnectorImage,
			HTTP: &http.Client{Timeout: 45 * time.Second}, Logs: in.logs, Extras: &controller.Extras{Client: kube, Reader: live}},
		// What copies while a company moves over from Microsoft or Google (E-960).
		&controller.Switchover{Client: kube, Reader: live},
		&controller.ProbeTargets{Client: kube},
		&controller.Updater{Client: kube, Reader: live, Catalog: catalog.FS},
		// The platform's own releases (E-750).
		&controller.PlatformUpdater{Client: kube, Reader: live, HTTP: &http.Client{Timeout: 30 * time.Second}},
	} {
		if err := mgr.Add(r); err != nil {
			return err
		}
	}
	return nil
}

// assistants sets up the client scope of people's assistants once; the
// identity may still be starting.
func assistants(identity *keycloak.Client, secret string) manager.RunnableFunc {
	return func(ctx context.Context) error {
		for {
			err := cell.Try(ctx, func(ctx context.Context) error {
				return identity.EnsureAssistants(ctx, secret)
			})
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
	}
}

// addresses finds whom the operator writes to.
type addresses struct {
	kube     client.Client
	live     client.Reader
	identity *keycloak.Client
}

// all are the admins with an address, and the language each reads.
func (a addresses) all(ctx context.Context) ([]cell.Reader, error) {
	return a.admins(ctx, false, false)
}

// awake leaves out those in their quiet hours (E-554), for warnings that can
// wait: the console keeps them.
func (a addresses) awake(ctx context.Context) ([]cell.Reader, error) {
	return a.admins(ctx, true, false)
}

// urgent is for emergencies (data at risk, nobody able to work). They go to
// all, but to a person who chose the cell's channels for them (E-568) only
// while the cell has one.
func (a addresses) urgent(ctx context.Context) ([]cell.Reader, error) {
	return a.admins(ctx, false, true)
}

func (a addresses) admins(ctx context.Context, awake, urgent bool) ([]cell.Reader, error) {
	admins, err := notify.Admins(ctx, a.kube, a.identity.ListUsers)
	if err != nil {
		return nil, err
	}
	loc, err := cell.Zone(ctx, a.live)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	var channels map[string]string
	if urgent {
		if channels, err = notify.Read(ctx, a.live); err != nil {
			return nil, err
		}
	}
	var to []cell.Reader
	for _, u := range admins {
		if (!awake || !u.Preferences.Quiet(now, loc)) && (!urgent || u.Urgent(len(channels))) {
			to = append(to, u.Reader())
		}
	}
	return to, nil
}

// of is one person's.
func (a addresses) of(ctx context.Context, username string) (cell.Reader, error) {
	users, err := a.identity.ListUsers(ctx)
	for _, u := range users {
		if u.Username == username {
			return cell.Reader{Address: u.Email, Language: u.Preferences.Language}, nil
		}
	}
	return cell.Reader{}, err
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
