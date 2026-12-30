// Package api is the platform API: the only door into a cell for the UI,
// the CLI and agents. It is a thin layer over the cell's resources and its
// identity. Everything that changes an app becomes a ChangeRequest, which
// an admin approves in a call of its own. The contract is api/openapi.yaml.
package api

import (
	"context"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sync/singleflight"
	corev1client "k8s.io/client-go/kubernetes/typed/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Identity is what the API needs from the identity provider.
type Identity interface {
	ListUsers(ctx context.Context) ([]keycloak.User, error)
	Account(ctx context.Context, id string) (*keycloak.User, error)
	CreateUser(ctx context.Context, u keycloak.User, password string) (keycloak.User, error)
	RemoveUser(ctx context.Context, username string) error
	UpdateUser(ctx context.Context, username string, name, email *string) (keycloak.User, error)
	GiveAddresses(ctx context.Context, domain string, taken, mailboxes []string) error
	CheckPerson(ctx context.Context, username string) error
	LockUser(ctx context.Context, username string) (keycloak.User, error)
	RemoveLater(ctx context.Context, username string, at time.Time, dropMailbox bool) (keycloak.User, error)
	UnlockUser(ctx context.Context, username string) (keycloak.User, error)
	SetLeave(ctx context.Context, username string, l *keycloak.Leave) (keycloak.User, error)
	EndSessions(ctx context.Context, username string) (int, error)
	EndSession(ctx context.Context, username, id string) error
	Sessions(ctx context.Context, username string) ([]keycloak.Session, error)
	EndStays(ctx context.Context, username string, before time.Time) (int, error)
	ResetSecondFactor(ctx context.Context, username string) (int, error)
	CredentialsOf(ctx context.Context, username string) (keycloak.Credentials, error)
	RemoveFactor(ctx context.Context, username, id string) error
	ReplacePassword(ctx context.Context, username string) error
	SecondFactors(ctx context.Context) (map[string]bool, error)
	LoginPolicy(ctx context.Context) (keycloak.LoginPolicy, error)
	SetLoginPolicy(ctx context.Context, p keycloak.LoginPolicy) (keycloak.LoginPolicy, error)
	CreateAppPassword(ctx context.Context, username string) (string, error)
	ListGroups(ctx context.Context) ([]keycloak.Group, error)
	// GroupParents names each group's parent, without reading any members.
	GroupParents(ctx context.Context) (map[string]string, error)
	CreateGroup(ctx context.Context, g keycloak.Group) (keycloak.Group, error)
	RenameGroup(ctx context.Context, name, title string) (keycloak.Group, error)
	SetGroupStructure(ctx context.Context, name, kind, parent string) (keycloak.Group, error)
	DeleteGroup(ctx context.Context, name string) error
	ChangeGroupMembers(ctx context.Context, group string, add, remove []string) (keycloak.Group, error)
	GetMail(ctx context.Context) (*keycloak.Mail, error)
	InviteUser(ctx context.Context, username string, valid time.Duration, mail bool) (keycloak.Invite, error)
	// What the link of an invite is for, and the one-time password behind it (E-1132).
	Invitation(ctx context.Context, shown string) (keycloak.Invitation, error)
	OpenInvitation(ctx context.Context, shown string) (username, password string, err error)
	CheckAccess(ctx context.Context, app, username string) (bool, error)
	// The apps someone from outside opens (E-939): clients are the ones
	// people sign in to app with, groups those it is open to.
	LetIn(ctx context.Context, app string, clients, groups []string, username string) error
	ShutOut(ctx context.Context, app, username string) error
	GuestApps(ctx context.Context, username string) ([]string, error)
	// SignedIn are the ids of who signed in to each app since then (E-464).
	SignedIn(ctx context.Context, apps []string, since time.Time) (map[string][]string, error)
	// SignIns are the sign-ins to the clients and failed tries since then
	// (E-533).
	SignIns(ctx context.Context, clients []string, since time.Time) ([]keycloak.SignIn, error)
	// SignInsOf are those of one account, everywhere (E-1261).
	SignInsOf(ctx context.Context, id string) ([]keycloak.SignIn, error)
	// SetMailboxes gives the mailbox role to exactly the accounts of these
	// ids (E-446).
	SetMailboxes(ctx context.Context, ids []string) error
	// A person's own assistants, each a client of its own (E-430).
	RegisterAssistant(ctx context.Context, clientName string, redirects []string) (string, string, error)
	Assistants(ctx context.Context, username string) ([]keycloak.Assistant, error)
	AssistantsOf(ctx context.Context, ids []string) ([][]keycloak.Assistant, error)
	SignOutAssistant(ctx context.Context, username, clientID string) error
	SignOutAssistants(ctx context.Context, username string) (int, error)
	PruneAssistants(ctx context.Context, before time.Time, keep []string) (int, error)
	SignedInAssistant(ctx context.Context, id, clientID string, signedOut time.Time) (bool, error)
	EndOutsideAssistants(ctx context.Context, since time.Time) (int, error)
	// The client of a person's assistant in the cell (E-504).
	OwnAssistant(ctx context.Context, clientID, name, redirect string) error
	KeepAssistant(ctx context.Context, clientID, refresh string) error
	RedeemAssistant(ctx context.Context, clientID, code, verifier, redirect string) (refresh, username string, err error)
	RemoveOwnAssistant(ctx context.Context, clientID string) error
	// Assistants known by their client ID metadata document (E-438).
	DocumentFetched(ctx context.Context, address string) (time.Time, bool, error)
	EnsureDocument(ctx context.Context, d keycloak.Document) error
	Discovery(ctx context.Context) (map[string]any, error)
	ListSSO(ctx context.Context) ([]keycloak.SSOClient, error)
	CreateSSO(ctx context.Context, c keycloak.SSOClient) (string, error)
	UpdateSSO(ctx context.Context, c keycloak.SSOClient) error
	RemoveSSO(ctx context.Context, name string) error
	// Support access (E-392).
	Support(ctx context.Context, username string) (*keycloak.SupportGrant, error)
	GrantSupport(ctx context.Context, username string, g keycloak.SupportGrant) (keycloak.User, error)
	EndSupport(ctx context.Context, username string) (keycloak.User, error)
	// AdminChanges are changes to who may do what made in the identity
	// itself, not through the platform (E-264).
	AdminChanges(ctx context.Context, since time.Time) ([]keycloak.AdminChange, error)
	// PolicyChanged and AdminMade are when, and by whom, the sign-in rules
	// became what they are and an account became an admin; Admins are the ids
	// of those by username (E-1783).
	PolicyChanged(ctx context.Context, before, now keycloak.LoginPolicy, since time.Time) (*keycloak.PolicyChange, error)
	Admins(ctx context.Context) (map[string]string, error)
	AdminMade(ctx context.Context, id string) (*keycloak.AdminChange, error)
	// SetPreferences keeps a person's preferences on their account (E-554).
	SetPreferences(ctx context.Context, username string, p cell.Preferences) (keycloak.User, error)
	// SetCompanies keeps the other companies a person switches to (E-1420).
	SetCompanies(ctx context.Context, username string, l []cell.OtherCompany) (keycloak.User, error)
	// SetLanguage keeps the language a person reads; EnsureCompany has the
	// sign-in show the company's name and speak its language where nobody's
	// own is known (E-1130).
	SetLanguage(ctx context.Context, username, language string) error
	EnsureCompany(ctx context.Context, name, language string) error
	// A person's own mail address (E-785).
	SetAddress(ctx context.Context, username, address string, mailbox bool, next *keycloak.NewAddress) (keycloak.User, error)
	SetNewAddress(ctx context.Context, username string, next *keycloak.NewAddress) (keycloak.User, error)
	// KnowPerson lets the platform act for the person of account id while
	// they are not signed in (E-1211).
	KnowPerson(ctx context.Context, id string) error
}

type Server struct {
	Kube client.WithWatch
	// Desk lets a person's own assistant do the agents' work (E-893).
	Desk Desk
	// behalf is what this process signs with that it acts for somebody.
	behalf behalfKey
	// insideAPI is this API as its own parts call it.
	insideOnce sync.Once
	insideAPI  http.Handler
	// talkKeys are the keys of the assistants' programs and talkFine is when
	// each was last seen to answer its person, both by the app's UID.
	talkKeys, talkFine sync.Map
	// asked is what several parts of one page read now, together.
	asked singleflight.Group
	// zoned is the cell's time zone as it was read last (zone).
	zoned atomic.Pointer[zoneRead]
	// ModelHub is where the pages of open models are, ModelHubClient reads
	// them (E-1560); empty and nil are the real one, over public addresses.
	ModelHub       string
	ModelHubClient *http.Client
	// Lookup looks up the device names apps reach (E-424); nil is the
	// cell's DNS.
	Lookup cellv1.Lookup
	// Public looks a device's name up in public DNS (E-538); nil asks
	// the cell's public resolvers.
	Public func(ctx context.Context, name string) ([]netip.Addr, error)
	// Country tells the country of an address (E-547); nil looks it up in
	// the cell's country data.
	Country func(ctx context.Context, addr netip.Addr) (string, error)
	geo     geoData
	// Pods reads container logs (the controller-runtime client cannot).
	Pods     corev1client.PodsGetter
	Identity Identity
	// SupportGate is set once the identity keeps support accounts to the
	// console and the API (E-392); until then nobody from support is let in.
	SupportGate atomic.Bool
	// GuestGate is set once the identity keeps people from outside to the
	// apps they were let in to; no one is from outside before (E-939).
	GuestGate atomic.Bool
	// Authenticate turns a bearer token into a caller, or answers
	// keycloak.ErrAway when nobody can tell now; Forget drops what it
	// remembers of the tokens (nil: nothing), SignInEnded what it does of the
	// sign-in with that session id (nil: nothing).
	Authenticate func(ctx context.Context, token string) (*Caller, error)
	Forget       func()
	SignInEnded  func(sid string)
	// SignOutsKey is what the identity shows with that word; without one
	// nobody is heard.
	SignOutsKey string
	// Locks hold a change's lock across every API process (E-537); nil
	// holds it in this one (tests).
	Locks Locks
	// Headers keeps the tasks' headers, so a restore brings conversations
	// back read-only (E-537); nil keeps none.
	Headers Headers
	// History keeps the changes and tasks that ended long ago and left the
	// cluster (E-1057); nil keeps them all there.
	History History
	// Shared is what every API pod reads alike (E-620); nil keeps it in
	// this process (tests).
	Shared    Shared
	local     *store.Memory
	localOnce sync.Once
	// leading is set while this pod runs the passes over the cell.
	leading atomic.Bool
	// lostSaid is when this pod last said it hears the others no more, in
	// Unix seconds.
	lostSaid atomic.Int64
	// cellIDs holds this cell's id once read (cellID).
	cellIDs atomic.Value
	// Exchange trades a person's token at the identity, so the platform
	// acts in an app as them (E-535); nil: it cannot.
	Exchange Exchanger
	// Transcripts keeps what agents and models said in tasks (E-98); nil
	// answers 503.
	Transcripts Transcripts
	// Notes keeps what agents learn across tasks (E-105); nil answers 503,
	// and tasks start without notes.
	Notes Notes
	// Promises keeps what agents promised to come back to (E-555); nil
	// answers 503 and wakes nobody.
	Promises Promises
	// Notices keeps the browsers people connected to hear what waits for
	// them (E-1140); nil answers 503 and tells nobody.
	Notices Notices
	// Breaches keeps the cases of data that may have got out (E-1263); nil
	// answers 503 and opens none.
	Breaches Breaches
	// lookedAt is what each person saw waiting when they last looked, by their
	// id: a page that asks again writes nothing.
	lookedAt sync.Map
	// Devices keeps people's computers (E-623); nil answers 503.
	Devices Devices
	// DeviceDir holds the program for people's computers per system and
	// processor, such as linux-amd64 (E-830); empty offers none.
	DeviceDir string
	// APIHost is the host the API answers on (api.<domain>), for the line
	// that joins a computer.
	APIHost string
	// Actions records every changing call and what the operator ran; nil
	// records nothing.
	Actions Actions
	// Registry takes uploaded sources (E-188); nil answers 503.
	Registry *oci.Registry
	// ContextIndex keeps what people share with people and agents (E-147);
	// nil answers 503.
	ContextIndex ContextIndex
	// Usage keeps the tokens of agents' model calls for their budget
	// (E-169); nil records nothing and bounds nothing priced.
	Usage Usage
	// Made keeps the pictures and films the cell had made (E-1731).
	Made MadeStore
	// MediaGateway is where the model gateway passes on what the API asks a
	// provider; empty is cell.ProvidersURL.
	MediaGateway string
	rests        resting
	// mediaWork are the pictures and films being made for a request.
	mediaWork sync.WaitGroup
	sounds    soundsDue
	// Traces keeps what apps got of the agents' traces (E-774).
	Traces Traces
	// Lookups keeps the outside names the cell's DNS answered (E-512); nil
	// records nothing, and the page of what leaves shows no names.
	Lookups Lookups
	// Traffic keeps who uses which app (E-530); nil records nothing, and
	// the wiring shows what is declared alone.
	Traffic Traffic
	// Attachments keeps the files people send to agents (E-209); nil
	// answers 503.
	Attachments Attachments
	// Figures keeps how people's assistants look (E-1720). Studio, if set,
	// makes them in place of the cell's AI for pictures and films (tests).
	Figures Figures
	Studio  func(ctx context.Context, account string) (Studio, error)
	// Finds keeps what the malware scanner found (E-471); nil answers 503.
	Finds Quarantine
	// MailAddress is where a released mail goes; empty means the cell's own
	// mail server.
	MailAddress string
	// SearchURL is the cell's search engine (E-359); empty means its
	// Service. Fetch reads pages for agents; nil means a client that
	// reaches public addresses only.
	SearchURL string
	Fetch     *http.Client
	// Companies asks another company's platform for its sign-in (E-1420);
	// nil means a client that reaches public addresses only.
	Companies *http.Client
	// SearchWait is how long a search waits for an engine that still starts
	// (E-943); 0 means 30 seconds.
	SearchWait time.Duration
	// Domain is the cell's domain, filled into the guide (E-412).
	Domain string
	// ModelsHost is where clients outside the cell reach its model gateway
	// (E-231); empty leaves the addresses out of a new key's answer.
	ModelsHost string
	// Catalog holds <app>/manifest.yaml files.
	Catalog fs.FS
	OpenAPI []byte
	// CommandDir holds the command for the terminal, one file per system
	// ("darwin-arm64"); empty: this cell hands out none (E-1890).
	CommandDir string
	// Login describes the identity login of first-party clients
	// (GET /v0/login); Console, if set, is served on its own host.
	Login   *Login
	Console *Console
	// Mesh, if set, is the people's network, which wakes for a device.
	Mesh *Mesh
	// A2A, if set, serves each agent's A2A card (E-145).
	A2A *A2A
	// Join, if set, lets more machines join the cell; a local cell has none.
	Join *Join
	// CheckMail checks a mail server before it is taken; nil means a real
	// SMTP check.
	CheckMail func(ctx context.Context, m keycloak.Mail) error
	// CheckDelivery checks that the cell's own mail server can reach the
	// mail servers of the given domains; nil means a real connection.
	CheckDelivery func(ctx context.Context, domains []string) error
	// DNS looks up the own mail server's records; nil means the system's.
	DNS Resolver
	// Resolve reads an image at its registry (E-417); nil means
	// oci.Resolver, the cell's built images where its machines pull them.
	Resolve cell.Resolve
	// ForkOf asks a repository's host which one it is a copy of (E-497);
	// nil asks nobody.
	ForkOf func(ctx context.Context, url, token string) string
	// Mailboxes keeps people's mailboxes on the own mail server (E-120);
	// nil answers 409.
	Mailboxes Mailboxes
	// ExportsURL is where the API reaches the exports in the backup target
	// (E-507); empty means the backup gateway (tests set it).
	ExportsURL string
	// moving is the move-in under way (E-508).
	moving moving
	// switching is what this pod keeps of a move from Microsoft or Google
	// (E-960).
	switching switching
	// ListModels asks a model provider for its models, and AskModel puts one
	// question to one of them, which proves its key before it is taken
	// (E-1138); nil means a real request to the provider.
	ListModels func(ctx context.Context, p cell.ModelProvider) ([]cell.OfferedModel, error)
	AskModel   func(ctx context.Context, p cell.ModelProvider, model string) error
	// ModelsMetrics is the model gateway's metrics address; empty means the
	// one in the cell.
	ModelsMetrics string
	// Metrics is the metrics store's address; empty means the one in the
	// cell.
	Metrics string
	// CrowdSec is the detection at the cell's edge (E-541); nil on a cell
	// without it.
	CrowdSec *CrowdSec
	// Logs is the log store's address; empty means the one in the cell.
	Logs string
	// DBMetrics is the database exporters' address, for tests; empty means
	// each instance's own.
	DBMetrics string
	Now       func() time.Time
	Log       *slog.Logger
	// Send is cell.Mail.Send for the budget warning; tests replace it.
	Send func(ctx context.Context, m cell.Mail, to []string, subject, body string) error
	// SendChannel sends to a warning channel (E-267); nil means
	// notify.Send.
	SendChannel func(ctx context.Context, url, title, body string) error
	// AppTools is the MCP gateway's listener for the API (E-143); empty
	// means the one in the cell.
	AppTools string
	// Apps, if set, is where the API reaches every app's service instead of
	// http://<service>.app-<name>.svc.cluster.local:<port> (tests).
	Apps string
	// Speech is the speech model's address (E-162); empty means the one in
	// the cell.
	Speech string
	// TTS is the voice's address (E-210); empty means the one in the cell.
	TTS string
	// Models is the model gateway's address for what the platform itself
	// asks a model (E-482), empty for the one in the cell; ModelKey is its key.
	Models   string
	ModelKey string
	// meaning is the model the search of the knowledge uses, nil while it
	// finds words alone; meaningFails is why it does not go on.
	meaning      atomic.Pointer[meaning]
	meaningFails atomic.Pointer[string]
	meaningOnce  sync.Once
	meaningNew   chan struct{}
	// ownSeen are the own apps with models and their owners at the key
	// meter's last tick; only the meter's goroutine uses it (E-492).
	ownSeen map[string]string
	// searchSpent tells that the search reached its budget (E-483).
	searchSpent atomic.Bool
	// mailLooks keeps where companies' mail is (E-680).
	mailLooks mailLooks
	// searchSent is what this pod last told the others of the search.
	searchSent atomic.Pointer[string]

	grown      grown
	turns      wakes
	rights     rights
	teamKept   teamKept
	groupsKept groupsKept
	// reach tells the event streams whose access moved: a username, or ""
	// for everybody.
	reach grown
	// signedOuts tells the answers that stream which sign-in ended.
	signedOuts grown
	apiDocs    apiDocs
	requests   requestWork
	devices    deviceWork
	// commandSums are the checksums of what CommandDir holds.
	commandSums sync.Map
	// toolOffers keeps what each app offers each person's AI (E-1204).
	toolOffers offerCache
	// waits keeps what each app said waits for each person (E-1210).
	waits waitsCache
	// warning holds the budget warnings under way; lockBudget lets one at
	// a time check, send and mark.
	warning sync.WaitGroup
	// warnWaits is set while one warning waits for lockBudget.
	warnWaits atomic.Bool
	// assistantsPruned is when registration last pruned unused
	// assistants' clients, in Unix seconds.
	assistantsPruned atomic.Int64
	// FetchDocument reads an assistant's client document; nil reads it from
	// the internet (E-438). Tests set it.
	FetchDocument func(ctx context.Context, address string) ([]byte, error)
	firstAccount  sync.Mutex
	meta          atomic.Pointer[metadata]
	// Ending ends once this pod is to stop: what streams then ends with it
	// (following), what else runs has minutes to finish. nil: never.
	Ending context.Context
	// RateLimits turns the rate limits on (E-437): the cell does, a test
	// only when it tests them.
	RateLimits bool
	// limits keeps the rate limits' buckets of this pod alone; limitsWarned
	// is when it last said it counts alone, in Unix seconds.
	limits       limiter
	limitsWarned atomic.Int64
}

// savedModels is the model provider an admin saved, told as pending until
// the operator tells the settings it wrote (E-211): an agent never reads
// the provider before after its switch. Every API pod reads it (E-620).
type savedModels struct {
	// At is the settings version the save wrote.
	At   string          `json:"at"`
	View cell.ModelsView `json:"view"`
}

// modelsSaved names it in the shared state.
const modelsSaved = "models-saved"

// Handler serves the API.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	for _, rt := range s.routes() {
		mux.HandleFunc(rt.method+" "+rt.path, s.wrap(rt))
	}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if files := s.pageFiles(r); files != nil {
			s.servePage(w, r, files)
			return
		}
		if s.onMCPHost(r) {
			s.serveMCPHost(w, r)
			return
		}
		if s.onMesh(r) {
			s.serveMesh(w, r)
			return
		}
		writeError(speaking(w, r), errorf(http.StatusNotFound, "There is nothing at this address | It may be old or mistyped. | Go back and start from the overview. | raw: %s %s", r.Method, r.URL.Path))
	})
	return asCall(compress(mux))
}

func (s *Server) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

func (s *Server) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Server) healthz(w http.ResponseWriter, _ *http.Request, _ *Caller) error {
	w.Header().Set("Content-Type", "text/plain")
	_, err := io.WriteString(w, "ok\n")
	return err
}

func (s *Server) openapi(w http.ResponseWriter, _ *http.Request, _ *Caller) error {
	w.Header().Set("Content-Type", "application/yaml")
	_, err := w.Write(s.OpenAPI)
	return err
}
