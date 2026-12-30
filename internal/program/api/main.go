// Package api is the platform API server.
package api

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
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/go-logr/logr"
	corev1 "k8s.io/api/core/v1"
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

func Main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	ctrl.SetLogger(logr.FromSlogHandler(log.Handler()))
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
	// What it keeps in memory follows the cluster until the last request has
	// its answer, beyond the end of ctx (E-1242).
	kept, let := context.WithCancel(context.WithoutCancel(ctx))
	defer let()
	kube, err := cellapi.Keep(kept, log, cfg, scheme)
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
	mux := http.NewServeMux()
	mux.Handle("/", cellapi.Voice(""))
	// Pictures and films for apps (E-1731), once the API is up.
	pictures := &door{}
	pictures.ready.Store(true)
	mux.Handle("/v1/images/", pictures)
	mux.Handle(cell.SoundPath+"/", pictures)
	mux.Handle("/v1/videos", pictures)
	mux.Handle("/v1/videos/", pictures)
	// So does what the apps an admin looks into ask their models (E-777).
	mux.Handle("POST "+cell.ModelTracesPath, cellapi.ModelTraces(kube, log))
	// And the mail server says when mail came (E-1654).
	mux.Handle("POST "+cell.MailNewsPath, cellapi.MailNews(kube, log))
	speaks := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	silent := endsWith(ctx, speaks)
	go func() {
		if err := speaks.Serve(voice); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("the voice for apps stopped", "error", err)
		}
	}()
	// The page of an app that does not answer (E-1061): on a port of its own,
	// since any path of the app's address leads there.
	away, err := net.Listen("tcp", fmt.Sprintf(":%d", cell.DoorPort))
	if err != nil {
		return err
	}
	go func() {
		at := cell.Config{Domain: os.Getenv("CELL_DOMAIN")}
		page := &cellapi.Door{Kube: kube, Log: log, Console: at.Host("console"), SignIn: at.Host("auth"), Catalog: catalog.FS, Now: time.Now}
		if os.Getenv("START_DIR") != "" {
			page.Start = at.Host("start")
		}
		srv := &http.Server{Handler: page, ReadHeaderTimeout: 10 * time.Second}
		if err := srv.Serve(away); err != nil {
			log.Error("the page of apps that do not answer stopped", "error", err)
		}
	}()
	if err := serve(ctx, log, cfg, kube, clientset.CoreV1(), ln, pictures); err != nil {
		return err
	}
	<-silent
	return nil
}

// endWithin is how long what runs may take to finish once the API is to stop:
// an upload, a download, an answer somebody waits for (E-1242). The pod's
// terminationGracePeriodSeconds leaves it the time (deploy/base/api.yaml).
const endWithin = 5 * time.Minute

// endsWith stops srv once ctx ends: it takes nothing new, and what runs has
// endWithin to finish. The channel closes when that is over.
func endsWith(ctx context.Context, srv *http.Server) <-chan struct{} {
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		<-ctx.Done()
		end, cancel := context.WithTimeout(context.WithoutCancel(ctx), endWithin)
		defer cancel()
		_ = srv.Shutdown(end)
	}()
	return ended
}

// door answers for the API: while it starts, its liveness, and until it is
// ready, that it is not.
type door struct {
	api   atomic.Pointer[http.Handler]
	ready atomic.Bool
}

func (d *door) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h := d.api.Load(); h != nil && (d.ready.Load() || r.URL.Path != "/readyz") {
		(*h).ServeHTTP(w, r)
	} else if r.URL.Path == "/healthz" {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "ok\n")
	} else {
		http.Error(w, "the API is starting", http.StatusServiceUnavailable)
	}
}

// serve starts the API on the cluster. The mail passwords that wait to be
// revoked (E-215) need only the cluster and the mail server, so their passes
// start before the database and the identity, which may still be starting.
// Its readiness (/readyz) comes with the setup of the sign-in, or once the
// identity turns out to be away: then people see the console, which says so
// and goes on by itself, instead of nothing (E-1056).
func serve(ctx context.Context, log *slog.Logger, cfg *rest.Config, kube client.WithWatch, pods corev1client.PodsGetter, ln net.Listener, pictures *door) error {
	front := &door{}
	srv := &http.Server{Handler: front, ReadHeaderTimeout: 10 * time.Second}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	// A setup that fails stops the server; after a shutdown this does nothing.
	defer func() { _ = srv.Close() }()
	stopped := endsWith(ctx, srv)
	log.Info("api listening", "addr", ln.Addr().String())
	// The drain and the handlers share this server and so its mail lock; the
	// drain reads only Kube and Mailboxes, the rest is set further down.
	platform := &cellapi.Server{Kube: kube, Desk: &agent.Desk{Log: log}, Pods: pods, Log: log, RateLimits: true, ForkOf: cellapi.ForkOf, Ending: ctx}
	s := &setup{log: log, platform: platform, http: &http.Client{Timeout: 20 * time.Second}}
	// What requests that still run lean on goes on beyond ctx, until the last
	// of them is answered (E-1242).
	kept, let := context.WithCancel(context.WithoutCancel(ctx))
	defer let()
	if err := s.open(ctx, kept); err != nil {
		return err
	}
	defer func() { let(); s.db.Close() }()
	s.mail(ctx)
	if err := s.wire(cfg); err != nil {
		return err
	}
	s.detection(ctx)
	handler := platform.Handler()
	front.api.Store(&handler)
	makes := platform.MediaDoor()
	pictures.api.Store(&makes)
	// The identity side of the API: its login client and the role groups.
	asked, once := make(chan struct{}), sync.Once{}
	go func() {
		if cellapi.Retry(ctx, log, "identity setup", func() error {
			err := s.signIn(ctx)
			if err == nil || s.away(ctx, err) {
				once.Do(func() { close(asked) })
			}
			return err
		}) == nil {
			s.gates(ctx)
		}
	}()
	go platform.FollowSearch(ctx)
	lead(ctx, log, cfg, func(ctx context.Context) { platform.RunPasses(ctx, s.db) })
	// The first page that opens finds the memory filled; the API before this
	// one answers until then. It also runs without: slower, from the cluster.
	fill, filled := context.WithTimeout(ctx, 10*time.Second)
	if !cellapi.Filled(fill, kube) && ctx.Err() == nil {
		log.Warn("ready before the platform's objects are in memory")
	}
	filled()
	select {
	case <-asked:
		front.ready.Store(true)
		log.Info("api ready")
	case <-ctx.Done():
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	// Running requests finish before the API ends.
	<-stopped
	return nil
}

// setup brings the API's parts together.
type setup struct {
	log      *slog.Logger
	platform *cellapi.Server
	http     *http.Client
	cell     cell.Config
	secret   string
	db       *store.DB

	identity               *keycloak.Client
	authURL                string // the identity inside the cell
	authOrigin, consoleURL string
	// start is the start page (E-981), where everyone without a role in the
	// cell begins; nil without one.
	start *cellapi.StartPage
}

// open reads what the deployment says and opens the platform's database. What
// the pods tell each other and the record of what runs go on until kept ends.
func (s *setup) open(ctx, kept context.Context) (err error) {
	var dbURI string
	for name, into := range map[string]*string{"CELL_PLATFORM_SECRET": &s.secret, "CELL_DOMAIN": &s.cell.Domain, "CELL_DB_URI": &dbURI} {
		if *into = os.Getenv(name); *into == "" {
			return fmt.Errorf("%s is not set", name)
		}
	}
	if s.db, err = store.Open(ctx, dbURI); err != nil {
		return fmt.Errorf("platform database: %w", err)
	}
	defer func() {
		if err != nil {
			s.db.Close()
		}
	}()
	// Changes hold their locks in the database, in every API pod, and it
	// keeps the tasks' headers, so a restore brings conversations back
	// (E-537), and what ended long ago (E-1057).
	s.platform.Locks, s.platform.Headers, s.platform.History = s.db, s.db, s.db
	// What every API pod reads alike, and the words they tell each other
	// (E-620).
	s.platform.Shared = s.db
	s.db.Console = "https://" + s.cell.Host("console")
	s.platform.ModelsHost, s.platform.Domain = s.cell.Host(cell.ModelsSubdomain), s.cell.Domain
	s.authOrigin, s.consoleURL = "https://"+s.cell.Host("auth"), "https://"+s.cell.Host("console")+"/"
	s.authURL = env("KEYCLOAK_URL", "http://keycloak.cell-system.svc.cluster.local:8080")
	s.identity = &keycloak.Client{BaseURL: s.authURL, ClientSecret: s.secret, HTTP: s.http, ConsoleURL: s.consoleURL, Lock: s.db.Lock}
	tokens := &cellapi.Tokens{Introspect: keycloak.Issuer(s.authURL) + "/protocol/openid-connect/token/introspect", Secret: s.secret, Gateway: os.Getenv("GATEWAY_CLIENT_SECRET"),
		Issuer: keycloak.Issuer(s.authOrigin), Key: s.platform.BehalfKey,
		ClientIDs: append([]string{apiClient}, keycloak.PlatformClients...), HTTP: s.http, Since: s.identity.SignedInSince, TTL: 30 * time.Second}
	s.platform.Authenticate, s.platform.Forget, s.platform.SignInEnded, s.platform.Exchange = tokens.Check, tokens.Forget, tokens.Ended, tokens
	s.platform.SignOutsKey = cell.SignOutsKey(s.secret)
	go s.db.Listen(kept, s.platform.Heard, s.platform.Lost)
	// Ahead of the first use, so that the identity finds it (E-1211).
	go repeat(kept, s.log, "the key to act for people with", func(ctx context.Context) error {
		_, _, err := s.platform.BehalfKey(ctx)
		return err
	}, 10*time.Minute)
	go repeat(kept, s.log, "the record of what runs", s.db.KeepActions, time.Minute)
	files, err := page("START_DIR", "start page")
	if err != nil || files == nil {
		return err
	}
	s.start = &cellapi.StartPage{Host: s.cell.Host("start"), Assistant: s.cell.Host("assistant"), Files: files}
	s.identity.StartURL = "https://" + s.start.Host + "/"
	s.identity.AtStart = func(groups []string) bool { return cellapi.RoleOf(groups) == cellapi.RoleNone }
	return nil
}

// page are the files of what, in the directory the variable names; nil when it
// names none.
func page(variable, what string) (fs.FS, error) {
	dir := os.Getenv(variable)
	if dir == "" {
		return nil, nil
	}
	files := os.DirFS(dir)
	if _, err := fs.Stat(files, "index.html"); err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	return files, nil
}

// mail sets up the cell's own mail server (E-120) and keeps it so; its
// certificate comes later and renews in place.
func (s *setup) mail(ctx context.Context) {
	pw := os.Getenv("MAIL_ADMIN_PASSWORD")
	if pw == "" {
		return
	}
	mail := &stalwart.Client{URL: env("MAIL_URL", "http://mail.cell-system.svc.cluster.local:8080"), Password: pw, Domain: s.cell.Domain,
		Host: "mail." + s.cell.Domain, HTTP: cell.InsideHTTP(20 * time.Second),
		// People's own tokens open their mailboxes in apps (E-446).
		Issuer: keycloak.Issuer(s.authOrigin), Audience: keycloak.MailAudience, Log: s.log}
	s.platform.Mailboxes, mail.Asleep, mail.Starting = mail, s.platform.MailAsleep, s.platform.MailStarting
	go keepMail(ctx, s.log, func(ctx context.Context) error { return s.mailServer(ctx, mail) }, s.platform.DrainMail, s.mailWakes(ctx), 30*time.Second)
	// People's tokens work again soon after a restart of the cell (E-446).
	go repeat(ctx, s.log, "mail server without the identity", mail.ReloadIdentity, 30*time.Second)
}

// mailServer brings the mail server into the state the cell's settings say.
func (s *setup) mailServer(ctx context.Context, mail *stalwart.Client) error {
	// The mail domain may be the company's own (E-340).
	if err := s.platform.SyncMailDomain(ctx); err != nil {
		return err
	}
	// Its nightly copy is written at night where the company is (E-426).
	loc, err := cell.Zone(ctx, s.platform.Kube)
	if err != nil {
		return err
	}
	mail.SetZone(loc)
	// The reputation lists an admin switched on (E-553).
	lists, key, err := s.platform.Reputation(ctx)
	if err != nil {
		return err
	}
	mail.SetReputation(lists, key)
	// The company's own addresses, never kept out (E-952).
	office, err := s.platform.OfficeNets(ctx)
	if err != nil {
		return err
	}
	mail.SetOffice(office)
	if err := mail.Setup(ctx); err != nil {
		return err
	}
	// Apps reach exactly the mailboxes there are (E-446); a failure
	// retries on the short interval, after the server's own setup.
	if err := s.platform.SyncMailboxes(ctx, s.identity); err != nil {
		return fmt.Errorf("mailbox role: %w", err)
	}
	return s.platform.MailSetUp(ctx)
}

// signIn makes the API, the console and the start page clients of the cell's
// sign-in, with the groups that give people their roles.
func (s *setup) signIn(ctx context.Context) error {
	if err := s.identity.EnsureAPIClient(ctx, apiClient, "Platform API", 0); err != nil {
		return err
	}
	if err := s.identity.EnsureOIDC(ctx, keycloak.OIDC{Slug: consoleClient, Title: "Console", LaunchURL: s.consoleURL,
		RedirectURIs: []string{s.consoleURL}, Public: true, API: true, BackchannelLogoutURL: cell.SignOutsURL(s.secret), BackchannelSessionRequired: true}); err != nil {
		return err
	}
	if s.start != nil {
		at := []string{s.identity.StartURL, "https://" + s.start.Assistant + "/"}
		if err := s.identity.EnsureOIDC(ctx, keycloak.OIDC{Slug: startClient, Title: "Start", LaunchURL: s.identity.StartURL,
			RedirectURIs: at, Origins: at, Public: true, API: true, BackchannelLogoutURL: cell.SignOutsURL(s.secret), BackchannelSessionRequired: true}); err != nil {
			return err
		}
	}
	if err := s.platform.NoteAdmins(ctx, "admin"); err != nil {
		return err
	}
	if err := s.identity.EnsureGroup(ctx, cellapi.GroupAdmins, "admin"); err != nil {
		return err
	}
	if err := s.identity.EnsureGroup(ctx, cellapi.GroupAgents); err != nil {
		return err
	}
	for _, g := range []string{cellapi.GroupViewers, cellapi.GroupAuditors, cellapi.GroupManagers, cellapi.GroupSupport, cellapi.GroupGuests} {
		if err := s.identity.EnsureGroup(ctx, g); err != nil {
			return err
		}
	}
	// Every account signs in to the console: the people who run the cell
	// see it by their role, everyone else shares knowledge there (E-147).
	// The API stays the gate.
	if err := s.identity.EnsureAccess(ctx, consoleClient, nil, "", ""); err != nil {
		return err
	}
	if s.start != nil {
		if err := s.identity.EnsureAccess(ctx, startClient, nil, "", ""); err != nil {
			return err
		}
	}
	return s.mesh(ctx)
}

// away tells whether the setup of the sign-in failed because the identity is
// away. One that still tells its metadata is not: when it answers a call of the
// setup with a 5xx all the same, this API cannot work and gets not ready.
func (s *setup) away(ctx context.Context, err error) bool {
	if !errors.Is(err, keycloak.ErrAway) {
		return false
	}
	_, err = s.identity.Discovery(ctx)
	return errors.Is(err, keycloak.ErrAway)
}

// mesh lets members of cell-mesh and the admins join the mesh (E-56) with
// their cell login.
func (s *setup) mesh(ctx context.Context) error {
	secret := os.Getenv("MESH_CLIENT_SECRET")
	if secret == "" {
		return nil
	}
	url := "https://" + s.cell.Host("mesh")
	if err := s.identity.EnsureOIDC(ctx, keycloak.OIDC{Slug: meshClient, Title: "Mesh", LaunchURL: url,
		ClientSecret: secret, RedirectURIs: []string{url + "/oidc/callback"}}); err != nil {
		return err
	}
	if err := s.identity.EnsureGroup(ctx, meshGroup); err != nil {
		return err
	}
	return s.identity.EnsureAccess(ctx, meshClient, []string{cellapi.GroupAdmins, meshGroup}, "", "")
}

// wire hands the API what it works with.
func (s *setup) wire(cfg *rest.Config) error {
	issuer := keycloak.Issuer(s.authOrigin)
	files, err := page("CONSOLE_DIR", "console")
	if err != nil {
		return err
	}
	p := s.platform
	if files != nil {
		p.Console = &cellapi.Console{Host: s.cell.Host("console"), MCPHost: s.cell.Host("mcp"), Files: files, AuthOrigin: s.authOrigin, Start: s.start}
	}
	if os.Getenv("MESH_CLIENT_SECRET") != "" {
		p.Mesh = &cellapi.Mesh{Host: s.cell.Host("mesh"), URL: "http://cell-mesh." + cell.SystemNamespace + ".svc:8080", HTTP: cell.InsideHTTP(10 * time.Second)}
	}
	if p.Join, err = joining(cfg, s.cell); err != nil {
		return err
	}
	p.Identity = p.Noting(s.identity)
	p.Login = &cellapi.Login{
		Issuer:                issuer,
		AuthorizationEndpoint: issuer + "/protocol/openid-connect/auth",
		TokenEndpoint:         issuer + "/protocol/openid-connect/token",
		EndSessionEndpoint:    issuer + "/protocol/openid-connect/logout",
		ClientID:              consoleClient,
		RedirectURI:           s.consoleURL,
		Scope:                 "openid profile email",
	}
	p.A2A = &cellapi.A2A{URL: "https://" + s.cell.Host("api"), OpenIDConfig: issuer + "/.well-known/openid-configuration"}
	p.Catalog, p.OpenAPI = catalog.FS, api.OpenAPI
	p.APIHost, p.DeviceDir, p.CommandDir = s.cell.Host("api"), os.Getenv("DEVICE_DIR"), os.Getenv("COMMAND_DIR")
	p.Promises, p.Notices, p.Breaches, p.Devices, p.Transcripts, p.Notes, p.Usage, p.Actions = s.db, s.db, s.db, s.db, s.db, s.db, s.db, s.db
	p.Made = s.db
	p.ContextIndex, p.Attachments, p.Finds, p.Lookups, p.Traffic, p.Traces, p.Figures = s.db, s.db, s.db, s.db, s.db, s.db, s.db
	p.ModelKey = cell.PlatformModelKey(s.secret)
	if pw := os.Getenv("REGISTRY_PASSWORD"); pw != "" {
		p.Registry = &oci.Registry{Password: pw}
	}
	return nil
}

// joining is how more machines join on the server's address (E-44); a local
// cell has none.
func joining(cfg *rest.Config, c cell.Config) (*cellapi.Join, error) {
	server := os.Getenv("CELL_JOIN_SERVER")
	if server == "" {
		return nil, nil
	}
	ca := cfg.CAData
	if len(ca) == 0 {
		var err error
		if ca, err = os.ReadFile(cfg.CAFile); err != nil {
			return nil, fmt.Errorf("cluster CA: %w", err)
		}
	}
	sum := sha256.Sum256(ca)
	return &cellapi.Join{Server: server, APIHost: c.Host("api"), CAHash: hex.EncodeToString(sum[:]), Script: deploy.NodeScript}, nil
}

// detection reads what the edge catches (E-541), on a cell reachable from the
// internet; the API's password there comes from the platform's secret.
func (s *setup) detection(ctx context.Context) {
	token := os.Getenv("CROWDSEC_REGISTRATION")
	if token == "" {
		return
	}
	sum := sha256.Sum256([]byte("crowdsec\x00" + s.secret))
	s.platform.CrowdSec = &cellapi.CrowdSec{URL: env("CROWDSEC_URL", "http://cell-crowdsec.cell-system.svc.cluster.local:8080"),
		Token: token, Password: hex.EncodeToString(sum[:]), HTTP: s.http}
	// Counted while the API still starts; keepProtection tries again.
	go func() {
		if err := s.platform.CrowdSec.CountPast(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("what the detection caught on the days before is not counted yet", "error", err)
		}
	}()
}

// gates keep people from outside to what is theirs. Apart from the rest: until
// a gate stands, no one from support is let in, and everything else runs.
func (s *setup) gates(ctx context.Context) {
	// Support from outside signs in only to the platform's own pages and the
	// API (E-392).
	own := []string{apiClient, consoleClient}
	if s.start != nil {
		own = append(own, startClient)
	}
	go func() {
		if cellapi.Retry(ctx, s.log, "support gate", func() error {
			return s.identity.EnsureSupportGate(ctx, cellapi.GroupSupport, own)
		}) == nil {
			s.platform.SupportGate.Store(true)
		}
		// People from outside open only the apps they were let in to (E-939).
		if cellapi.Retry(ctx, s.log, "guest gate", func() error { return s.identity.EnsureGuestGate(ctx, cellapi.GroupGuests) }) == nil {
			s.platform.GuestGate.Store(true)
		}
	}()
	// An assistant is connected with the password each time (E-1142), and so
	// is a terminal (E-1891).
	go func() {
		if cellapi.Retry(ctx, s.log, "the sign-in of assistants", func() error { return s.identity.EnsureAssistantSignIn(ctx) }) == nil {
			_ = cellapi.Retry(ctx, s.log, "the sign-in of the terminal", func() error {
				return s.identity.EnsureCommand(ctx, "https://"+s.cell.Host("api")+cellapi.CommandCodePath, cell.SignOutsURL(s.secret))
			})
		}
	}()
	// Whoever forgot their password gets back in from the sign-in page
	// (E-933).
	go func() {
		_ = cellapi.Retry(ctx, s.log, "forgotten passwords", func() error { return s.identity.EnsureForgotten(ctx) })
	}()
	// Whoever wants to stays signed in on a device of their own (E-1141).
	go func() {
		_ = cellapi.Retry(ctx, s.log, "staying signed in", func() error { return s.identity.EnsureStaying(ctx) })
	}()
	// The sign-in pages and their mails speak for the company, in people's own
	// language (E-1130).
	go func() {
		_ = cellapi.Retry(ctx, s.log, "the company on the sign-in pages", func() error { return s.platform.EnsureCompany(ctx) })
	}()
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
				// An API that stops gives the lead back at once, so only one
				// whose machine went holds it for the minute.
				LeaseDuration: time.Minute, RenewDeadline: 40 * time.Second, RetryPeriod: 10 * time.Second,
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

// mailWakes tells when the operator starts the mail server (E-797), so that
// the first app that sends mail need not wait for the next look (E-1122).
func (s *setup) mailWakes(ctx context.Context) <-chan struct{} {
	woke, slept := make(chan struct{}, 1), true
	go repeat(ctx, s.log, "wait for the mail server to wake", func(ctx context.Context) error {
		w, err := s.platform.Kube.Watch(ctx, &corev1.ConfigMapList{}, client.InNamespace(cell.SystemNamespace), client.MatchingFields{"metadata.name": cell.OwnMail})
		if err != nil {
			return err
		}
		defer w.Stop()
		for e := range w.ResultChan() { // the first one tells how it is now
			own, ok := e.Object.(*corev1.ConfigMap)
			if !ok || own.Name != cell.OwnMail {
				continue
			}
			sleeps := own.Data[cell.OwnMailAsleep] != ""
			if slept && !sleeps {
				select {
				case woke <- struct{}{}:
				default: // the next look is due already
				}
			}
			slept = sleeps
		}
		return nil
	}, 10*time.Second)
	return woke
}

// keepMail sets the mail server up every 10 minutes; every 30 seconds until
// it is, at once when it wakes and every other second while it starts. Apart
// from that it revokes the mail passwords that wait for it every 30 seconds
// (E-215), so a setup that does not answer holds up no revocation.
func keepMail(ctx context.Context, log *slog.Logger, setup, drain func(context.Context) error, woke <-chan struct{}, every time.Duration) {
	go repeat(ctx, log, "mail passwords not revoked", drain, every)
	for {
		wait := every
		// One that fails, also with a panic, is followed like any other.
		switch err := cell.Try(ctx, setup); {
		case err == nil:
			wait = 10 * time.Minute
		case errors.Is(err, stalwart.ErrDown):
			wait = every / 15
		case !errors.Is(err, stalwart.ErrAsleep):
			log.Info("mail server setup", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-woke:
		case <-time.After(wait):
		}
	}
}

// repeat runs f now and after every pause until ctx ends and logs its errors
// as what.
func repeat(ctx context.Context, log *slog.Logger, what string, f func(context.Context) error, every time.Duration) {
	cell.Every(ctx, f, func() time.Duration { return every }, func(err error) { log.Error(what, "error", err) })
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
