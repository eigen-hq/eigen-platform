// The platform API server.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/client-go/kubernetes"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	corev1client "k8s.io/client-go/kubernetes/typed/core/v1"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/leaderelection"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/api"
	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/catalog"
	"github.com/eigen-hq/eigen-platform/deploy"
	"github.com/eigen-hq/eigen-platform/internal/agent"
	cellapi "github.com/eigen-hq/eigen-platform/internal/api"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/stalwart"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// The identity's OAuth2 clients (and their slugs): cell-api for logins with
// app passwords (CLI, agents), cell-console for the web console, cell-start for
// the start page.
const (
	apiClient     = "cell-api"
	consoleClient = keycloak.ConsoleClient
	startClient   = keycloak.StartClient
	meshClient    = "cell-mesh"
	meshGroup     = "cell-mesh"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	if err := run(log); err != nil {
		log.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		return err
	}
	if err := cellv1.AddToScheme(scheme); err != nil {
		return err
	}
	cfg, err := ctrl.GetConfig()
	if err != nil {
		return err
	}
	kube, err := cellapi.Keep(ctx, log, cfg, scheme)
	if err != nil {
		return err
	}
	clientset, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", ":8080")
	if err != nil {
		return err
	}
	// The voice for apps (E-447): on a port of its own, which only the
	// model gateway reaches; it needs no setup.
	voice, err := net.Listen("tcp", fmt.Sprintf(":%d", cell.VoicePort))
	if err != nil {
		return err
	}
	go func() {
		mux := http.NewServeMux()
		mux.Handle("/", cellapi.Voice(""))
		// So does what the apps an admin looks into ask their models (E-777).
		mux.Handle("POST "+cell.ModelTracesPath, cellapi.ModelTraces(kube, log))
		srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
		if err := srv.Serve(voice); err != nil {
			log.Error("the voice for apps stopped", "error", err)
		}
	}()
	return serve(ctx, log, cfg, kube, clientset.CoreV1(), ln)
}

// serve starts the API on the cluster. The mail passwords that wait to be
// revoked (E-215) need only the cluster and the mail server, so their passes
// start before the database and the identity, which may still be starting.
// Meanwhile the API answers only its liveness (/healthz), so the kubelet does
// not restart it while it waits; its readiness (/readyz) and every other
// route come with the setup.
func serve(ctx context.Context, log *slog.Logger, cfg *rest.Config, kube client.WithWatch, pods corev1client.PodsGetter, ln net.Listener) error {
	var ready atomic.Pointer[http.Handler]
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if h := ready.Load(); h != nil {
				(*h).ServeHTTP(w, r)
			} else if r.URL.Path == "/healthz" {
				w.Header().Set("Content-Type", "text/plain")
				_, _ = io.WriteString(w, "ok\n")
			} else {
				http.Error(w, "the API is starting", http.StatusServiceUnavailable)
			}
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	// A setup that fails stops the server; after a shutdown this does nothing.
	defer func() { _ = srv.Close() }()
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Info("api listening", "addr", ln.Addr().String())
	secret := os.Getenv("CELL_PLATFORM_SECRET")
	if secret == "" {
		return fmt.Errorf("CELL_PLATFORM_SECRET is not set")
	}
	domain := os.Getenv("CELL_DOMAIN")
	if domain == "" {
		return fmt.Errorf("CELL_DOMAIN is not set")
	}
	dbURI := os.Getenv("CELL_DB_URI")
	if dbURI == "" {
		return fmt.Errorf("CELL_DB_URI is not set")
	}
	hc := &http.Client{Timeout: 20 * time.Second}
	// The drain and the handlers share this server and so its mail lock; the
	// drain reads only Kube and Mailboxes, the rest is set further down.
	platform := &cellapi.Server{Kube: kube, Desk: &agent.Desk{Log: log}, Pods: pods, Log: log, RateLimits: true, ForkOf: cellapi.ForkOf}
	db, err := store.Open(ctx, dbURI)
	if err != nil {
		return fmt.Errorf("platform database: %w", err)
	}
	defer db.Close()
	// Changes hold their locks in the database, in every API pod, and it
	// keeps the tasks' headers, so a restore brings conversations back
	// (E-537).
	platform.Locks, platform.Headers = db, db
	// What every API pod reads alike, and the words they tell each other
	// (E-620).
	platform.Shared = db
	go db.Listen(ctx, platform.Heard, platform.Lost)
	cellCfg := cell.Config{Domain: domain}
	db.Console = "https://" + cellCfg.Host("console")
	platform.ModelsHost, platform.Domain = cellCfg.Host(cell.ModelsSubdomain), domain
	authOrigin := "https://" + cellCfg.Host("auth")
	consoleURL := "https://" + cellCfg.Host("console") + "/"
	authURL := env("KEYCLOAK_URL", "http://keycloak.cell-system.svc.cluster.local:8080")
	identity := &keycloak.Client{BaseURL: authURL, ClientSecret: secret, HTTP: hc, ConsoleURL: consoleURL, Lock: db.Lock}
	// The start page (E-981), where everyone without a role in the cell begins.
	var start *cellapi.StartPage
	if dir := os.Getenv("START_DIR"); dir != "" {
		files := os.DirFS(dir)
		if _, err := fs.Stat(files, "index.html"); err != nil {
			return fmt.Errorf("start page: %w", err)
		}
		start = &cellapi.StartPage{Host: cellCfg.Host("start"), Files: files}
		identity.StartURL = "https://" + start.Host + "/"
		identity.AtStart = func(groups []string) bool { return cellapi.RoleOf(groups) == cellapi.RoleNone }
	}

	// The own mail server (E-120): the API sets it up and keeps it so; its
	// certificate comes later and renews in place.
	if pw := os.Getenv("MAIL_ADMIN_PASSWORD"); pw != "" {
		mail := &stalwart.Client{URL: env("MAIL_URL", "http://mail.cell-system.svc.cluster.local:8080"), Password: pw, Domain: domain,
			Host: "mail." + domain, HTTP: cell.InsideHTTP(20 * time.Second),
			// People's own tokens open their mailboxes in apps (E-446).
			Issuer: keycloak.Issuer(authOrigin), Audience: keycloak.MailAudience, Log: log}
		platform.Mailboxes, mail.Asleep, mail.Starting = mail, platform.MailAsleep, platform.MailStarting
		setup := func(ctx context.Context) error {
			// The mail domain may be the company's own (E-340).
			if err := platform.SyncMailDomain(ctx); err != nil {
				return err
			}
			// Its nightly copy is written at night where the company is (E-426).
			loc, err := cell.Zone(ctx, kube)
			if err != nil {
				return err
			}
			mail.SetZone(loc)
			// The reputation lists an admin switched on (E-553).
			lists, key, err := platform.Reputation(ctx)
			if err != nil {
				return err
			}
			mail.SetReputation(lists, key)
			// The company's own addresses, never kept out (E-952).
			office, err := platform.OfficeNets(ctx)
			if err != nil {
				return err
			}
			mail.SetOffice(office)
			if err := mail.Setup(ctx); err != nil {
				return err
			}
			// Apps reach exactly the mailboxes there are (E-446); a failure
			// retries on the short interval, after the server's own setup.
			if err := platform.SyncMailboxes(ctx, identity); err != nil {
				return fmt.Errorf("mailbox role: %w", err)
			}
			return nil
		}
		go keepMail(ctx, log, setup, platform.DrainMail, 30*time.Second)
		// People's tokens work again soon after a restart of the cell (E-446).
		go repeat(ctx, log, "mail server without the identity", mail.ReloadIdentity, 30*time.Second)
	}

	// The identity side of the API: its login client and the role groups.
	if err := retry(ctx, log, "identity setup", func() error {
		if err := identity.EnsureAPIClient(ctx, apiClient, "Platform API", 0); err != nil {
			return err
		}
		if err := identity.EnsureOIDC(ctx, keycloak.OIDC{Slug: consoleClient, Title: "Console", LaunchURL: consoleURL,
			RedirectURIs: []string{consoleURL}, Public: true, API: true}); err != nil {
			return err
		}
		if start != nil {
			if err := identity.EnsureOIDC(ctx, keycloak.OIDC{Slug: startClient, Title: "Start", LaunchURL: identity.StartURL,
				RedirectURIs: []string{identity.StartURL}, Public: true, API: true}); err != nil {
				return err
			}
		}
		if err := identity.EnsureGroup(ctx, cellapi.GroupAdmins, "admin"); err != nil {
			return err
		}
		if err := identity.EnsureGroup(ctx, cellapi.GroupAgents); err != nil {
			return err
		}
		for _, g := range []string{cellapi.GroupViewers, cellapi.GroupAuditors, cellapi.GroupManagers, cellapi.GroupSupport, cellapi.GroupGuests} {
			if err := identity.EnsureGroup(ctx, g); err != nil {
				return err
			}
		}
		// Every account signs in to the console: the people who run the cell
		// see it by their role, everyone else shares knowledge there (E-147).
		// The API stays the gate.
		if err := identity.EnsureAccess(ctx, consoleClient, nil, "", ""); err != nil {
			return err
		}
		if start != nil {
			if err := identity.EnsureAccess(ctx, startClient, nil, "", ""); err != nil {
				return err
			}
		}
		// The mesh (E-56): members of cell-mesh and the admins join it with
		// their cell login.
		if mesh := os.Getenv("MESH_CLIENT_SECRET"); mesh != "" {
			meshURL := "https://" + cellCfg.Host("mesh")
			if err := identity.EnsureOIDC(ctx, keycloak.OIDC{Slug: meshClient, Title: "Mesh", LaunchURL: meshURL,
				ClientSecret: mesh, RedirectURIs: []string{meshURL + "/oidc/callback"}}); err != nil {
				return err
			}
			if err := identity.EnsureGroup(ctx, meshGroup); err != nil {
				return err
			}
			return identity.EnsureAccess(ctx, meshClient, []string{cellapi.GroupAdmins, meshGroup}, "", "")
		}
		return nil
	}); err != nil {
		return err
	}
	tokens := &cellapi.Tokens{Introspect: keycloak.Issuer(authURL) + "/protocol/openid-connect/token/introspect", Secret: secret,
		ClientIDs: []string{apiClient, consoleClient, startClient}, HTTP: hc, TTL: 30 * time.Second}
	issuer := keycloak.Issuer(authOrigin)
	login := &cellapi.Login{
		Issuer:                issuer,
		AuthorizationEndpoint: issuer + "/protocol/openid-connect/auth",
		TokenEndpoint:         issuer + "/protocol/openid-connect/token",
		EndSessionEndpoint:    issuer + "/protocol/openid-connect/logout",
		ClientID:              consoleClient,
		RedirectURI:           consoleURL,
		Scope:                 "openid profile email",
	}
	var console *cellapi.Console
	if dir := os.Getenv("CONSOLE_DIR"); dir != "" {
		files := os.DirFS(dir)
		if _, err := fs.Stat(files, "index.html"); err != nil {
			return fmt.Errorf("console: %w", err)
		}
		console = &cellapi.Console{Host: cellCfg.Host("console"), MCPHost: cellCfg.Host("mcp"), Files: files, AuthOrigin: authOrigin, Start: start}
	}

	// More machines join on the server's address (E-44); a local cell has none.
	var join *cellapi.Join
	if server := os.Getenv("CELL_JOIN_SERVER"); server != "" {
		ca := cfg.CAData
		if len(ca) == 0 {
			if ca, err = os.ReadFile(cfg.CAFile); err != nil {
				return fmt.Errorf("cluster CA: %w", err)
			}
		}
		sum := sha256.Sum256(ca)
		join = &cellapi.Join{Server: server, APIHost: cellCfg.Host("api"), CAHash: hex.EncodeToString(sum[:]), Script: deploy.NodeScript}
	}

	platform.Identity, platform.Authenticate, platform.Exchange = identity, tokens.Check, tokens
	platform.Catalog, platform.OpenAPI, platform.Login, platform.Console, platform.Join = catalog.FS, api.OpenAPI, login, console, join
	platform.A2A = &cellapi.A2A{URL: "https://" + cellCfg.Host("api"), OpenIDConfig: issuer + "/.well-known/openid-configuration"}
	platform.Promises, platform.Devices, platform.APIHost = db, db, cellCfg.Host("api")
	platform.DeviceDir = os.Getenv("DEVICE_DIR")
	platform.Transcripts, platform.Notes, platform.Usage, platform.Actions, platform.ContextIndex, platform.Attachments, platform.Finds, platform.Lookups, platform.Traffic, platform.Traces = db, db, db, db, db, db, db, db, db, db
	platform.ModelKey = cell.PlatformModelKey(secret)
	// The detection at the edge (E-541), on a cell reachable from the
	// internet; the API's password there comes from the platform's secret.
	if token := os.Getenv("CROWDSEC_REGISTRATION"); token != "" {
		sum := sha256.Sum256([]byte("crowdsec\x00" + secret))
		platform.CrowdSec = &cellapi.CrowdSec{URL: env("CROWDSEC_URL", "http://cell-crowdsec.cell-system.svc.cluster.local:8080"),
			Token: token, Password: hex.EncodeToString(sum[:]), HTTP: hc}
		// Counted while the API still starts; KeepProtection tries again.
		go func() {
			if err := platform.CrowdSec.CountPast(ctx); err != nil && ctx.Err() == nil {
				log.Warn("what the detection caught on the days before is not counted yet", "error", err)
			}
		}()
	}
	if pw := os.Getenv("REGISTRY_PASSWORD"); pw != "" {
		platform.Registry = &oci.Registry{Password: pw}
	}
	// Support from outside signs in only to the platform's own pages and the
	// API (E-392). Apart from the rest: until the gate stands, no one from
	// support is let in, and everything else runs.
	own := []string{apiClient, consoleClient}
	if start != nil {
		own = append(own, startClient)
	}
	go func() {
		if retry(ctx, log, "support gate", func() error {
			return identity.EnsureSupportGate(ctx, cellapi.GroupSupport, own)
		}) == nil {
			platform.SupportGate.Store(true)
		}
		// People from outside open only the apps they were let in to (E-939).
		if retry(ctx, log, "guest gate", func() error { return identity.EnsureGuestGate(ctx, cellapi.GroupGuests) }) == nil {
			platform.GuestGate.Store(true)
		}
	}()
	// Whoever forgot their password gets back in from the sign-in page
	// (E-933).
	go func() {
		_ = retry(ctx, log, "forgotten passwords", func() error { return identity.EnsureForgotten(ctx) })
	}()
	// The passes over the cell run in one API pod, the one that holds the
	// Lease (E-537): two would record, mail and meter everything twice.
	go platform.FollowSearch(ctx, 10*time.Second)
	lead(ctx, log, cfg, func(ctx context.Context) {
		platform.Leads(ctx)
		go platform.RecordRuns(ctx, 30*time.Second)
		go platform.KeepTaskHeaders(ctx, 30*time.Second)
		go platform.WarnSecurity(ctx, 30*time.Second)
		go platform.MeterKeys(ctx, time.Minute)
		// Apps that ask for them get what the agents did (E-774).
		go platform.SendTraces(ctx, time.Minute)
		go platform.MeterLookups(ctx, time.Minute)
		go platform.MeterTraffic(ctx, time.Minute)
		// The edge as its settings say, the flood rule and the mail guard
		// (E-541).
		go platform.KeepProtection(ctx, time.Minute)
		go platform.WatchCommits(ctx, 5*time.Minute)
		go platform.WatchPush(ctx)
		// What staff asked for moves on and is told of (E-494 to E-496).
		go platform.KeepRequests(ctx, 5*time.Second)
		// Who leaves today loses their access on time (E-627).
		go platform.RunLeaves(ctx, time.Minute)
		// The cell's host hears which release runs (E-750).
		go platform.TellHost(ctx, time.Minute)
		// What agents promised comes due (E-555).
		go platform.KeepPromises(ctx, 30*time.Second)
		// The calls rules let run by themselves go once their app is backed
		// up (E-618).
		go platform.SendCalls(ctx, 3*time.Second)
		go platform.KeepExports(ctx, 15*time.Second)
		// A move an API restart interrupted goes on (E-631).
		go platform.KeepMoving(ctx, 15*time.Second)
		// A company's move from Microsoft or Google (E-960).
		go platform.KeepSwitchover(ctx, 3*time.Second)
		go platform.SweepAppEntries(ctx, time.Minute)
		go platform.KeepMeaning(ctx)
		// What belongs together goes by the rules of this release (E-466).
		go func() {
			_ = retry(ctx, log, "the links in the context index", func() error {
				err := db.RelinkContext(ctx)
				if err != nil {
					log.Error("the links in the context index are not made anew", "error", err)
				}
				return err
			})
		}()
		// The guide of this release with this cell's addresses (E-406); the
		// domain changes only with a new install, which starts the API again.
		go func() {
			_ = retry(ctx, log, "the guide in the context index", func() error {
				err := platform.WriteGuide(ctx, domain)
				if err != nil {
					log.Error("the guide is not in the context index", "error", err)
				}
				return err
			})
		}()
		// Removed people go 20 days after their removal (E-271).
		go platform.DeleteRemoved(ctx, time.Hour)
		go platform.ExpireSupport(ctx, 30*time.Second)
		// The hosting profile's support account (E-473) and the first person's
		// invite (E-474); without either it has nothing to do.
		go platform.KeepHosting(ctx, 15*time.Second)
		// The link the installation ended with goes once someone runs the cell (E-681).
		go platform.KeepFirstLink(ctx, time.Minute)
		// The machines booked at the host come in by themselves (E-660).
		go platform.KeepBookings(ctx, 15*time.Second)
		// postmaster@ and abuse@ reach the admins (E-273).
		go platform.KeepAdminMail(ctx, time.Minute)
		// Everyone who may open an app has an address there (E-540).
		go platform.KeepAddresses(ctx, time.Minute)
		// Files whose time is over go within the hour, sent or read or not (E-209).
		go func() {
			for tick := time.NewTicker(time.Hour); ; {
				if err := db.PruneAttachments(ctx); err != nil && ctx.Err() == nil {
					log.Error("pruning files", "error", err)
				}
				if err := db.PruneQuarantine(ctx); err != nil && ctx.Err() == nil {
					log.Error("pruning the quarantine", "error", err)
				}
				if err := platform.PruneShared(ctx); err != nil && ctx.Err() == nil {
					log.Error("pruning what the API pods share", "error", err)
				}
				select {
				case <-ctx.Done():
					return
				case <-tick.C:
				}
			}
		}()
	})
	// The first page that opens finds the memory filled; the API before this
	// one answers until then. It also runs without: slower, from the cluster.
	fill, filled := context.WithTimeout(ctx, 10*time.Second)
	if !cellapi.Filled(fill, kube) && ctx.Err() == nil {
		log.Warn("ready before the platform's objects are in memory")
	}
	filled()
	handler := platform.Handler()
	ready.Store(&handler)
	log.Info("api ready")
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	// Running requests get the shutdown's 10 seconds before the API ends.
	<-stopped
	return nil
}

// lead runs passes, with a context that ends with its lead, while this
// process holds Lease cell-api in the platform's namespace; it takes the
// lead again when it lost it. An update's new pod takes over within
// seconds of the old one's end, which gives the Lease up.
func lead(ctx context.Context, log *slog.Logger, cfg *rest.Config, passes func(context.Context)) {
	clients, err := kubernetes.NewForConfig(cfg)
	if err != nil {
		log.Error("no lead: the passes over the cell do not run", "error", err)
		return
	}
	id, err := os.Hostname()
	if err != nil {
		log.Error("no lead: the passes over the cell do not run", "error", err)
		return
	}
	lock := &resourcelock.LeaseLock{
		LeaseMeta:  metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-api"},
		Client:     clients.CoordinationV1(),
		LockConfig: resourcelock.ResourceLockConfig{Identity: id},
	}
	go func() {
		for ctx.Err() == nil {
			leaderelection.RunOrDie(ctx, leaderelection.LeaderElectionConfig{
				Lock: lock, Name: "cell-api", ReleaseOnCancel: true,
				LeaseDuration: 15 * time.Second, RenewDeadline: 10 * time.Second, RetryPeriod: 2 * time.Second,
				Callbacks: leaderelection.LeaderCallbacks{
					OnStartedLeading: func(ctx context.Context) {
						log.Info("leading the passes over the cell")
						passes(ctx)
					},
					OnStoppedLeading: func() { log.Info("no longer leading the passes over the cell") },
				},
			})
		}
	}()
}

// retry runs f until it succeeds or the context ends (the identity may
// still be starting).
func retry(ctx context.Context, log *slog.Logger, what string, f func() error) error {
	for {
		err := f()
		if err == nil {
			return nil
		}
		log.Info("waiting", "for", what, "error", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
		}
	}
}

// keepMail sets the mail server up every 10 minutes, every 30 seconds
// until it is, and apart from that revokes the mail passwords that wait for
// it every 30 seconds (E-215), so a setup that does not answer holds up no
// revocation.
func keepMail(ctx context.Context, log *slog.Logger, setup, drain func(context.Context) error, every time.Duration) {
	go repeat(ctx, log, "mail passwords not revoked", drain, every)
	for {
		wait := 10 * time.Minute
		if err := setup(ctx); err != nil {
			// Asleep, it is looked at as often: it is set up once it starts.
			if !errors.Is(err, stalwart.ErrAsleep) {
				log.Info("mail server setup", "error", err)
			}
			wait = every
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// repeat runs f now and after every pause until ctx ends and logs its errors
// as what.
func repeat(ctx context.Context, log *slog.Logger, what string, f func(context.Context) error, every time.Duration) {
	for {
		if err := f(ctx); err != nil {
			log.Error(what, "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
