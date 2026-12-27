// Package api is the platform API: the only door into a cell for the UI,
// the CLI and agents. It is a thin layer over the cell's resources and its
// identity. Everything that changes an app becomes a ChangeRequest, which
// an admin approves in a call of its own. The contract is api/openapi.yaml.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"net/http"
	"net/netip"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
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
	"github.com/eigen-hq/eigen-platform/internal/say"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// Roles, from identity groups. An account in none of the groups logs in
// but has no role: the identity also holds everyone who only uses apps.
const (
	RoleAdmin   = "admin"
	RoleManager = "manager"
	RoleAuditor = "auditor"
	RoleAgent   = "agent"
	RoleViewer  = "viewer"
	RoleNone    = "none"

	GroupAdmins   = cell.AdminGroup
	GroupManagers = "cell-managers"
	GroupAuditors = "cell-auditors"
	GroupViewers  = "cell-viewers"
	GroupAgents   = cell.AgentGroup
)

// Managers and auditors read what viewers read, and more on the routes in
// granted: an auditor reads who may do what and what was done, a manager
// decides on changes to their departments' apps (decider says which).
// Neither changes anything else.
var rank = map[string]int{RoleNone: 0, RoleViewer: 1, RoleManager: 1, RoleAuditor: 1, RoleAgent: 2, RoleAdmin: 3}

var granted = map[string]map[string]bool{
	RoleAuditor: {"GET /v0/users": true, "GET /v0/users/{name}": true, "GET /v0/groups": true, "GET /v0/security": true, "GET /v0/login-policy": true, "GET /v0/actions": true, "GET /v0/sso-clients": true,
		"GET /v0/support": true, "GET /v0/malware": true, "GET /v0/devices": true, "GET /v0/vulnerabilities": true, "GET /v0/quarantine": true, "GET /v0/boundary": true, "GET /v0/processing": true, "GET /v0/breaches": true, "GET /v0/wiring": true, "GET /v0/sign-ins": true, "GET /v0/alerts": true, "GET /v0/alerts/{name}": true,
		"GET /v0/protection": true, "GET /v0/protection/bans": true, "GET /v0/mail/senders": true, "GET /v0/certificates": true,
		"GET /v0/apps/{name}/rules": true, "POST /v0/apps/{name}/rules/check": true, "GET /v0/places": true},
	RoleManager: {"POST /v0/changes/{name}/approve": true, "POST /v0/changes/{name}/reject": true},
}

// Caller is the authenticated user of a request.
type Caller struct {
	// ID is the account's id, which a later account of the same name does
	// not get.
	ID       string   `json:"-"`
	Username string   `json:"username"`
	Role     string   `json:"role"`
	Groups   []string `json:"groups"`
	// Via is ViaAssistant for a call of the person's own assistant, ViaApp
	// for one of an app for the person signed in to it.
	Via string `json:"via,omitempty"`
	// App is the app whose client the token is from, for ViaApp (E-445).
	App string `json:"app,omitempty"`
	// Language is the one of cell.Languages they read (E-1130); empty until
	// their browser or they themselves said one.
	Language string `json:"language,omitempty"`
	// Checked is when the identity last vouched for the login; zero when not known.
	Checked time.Time `json:"-"`
	// SignedIn is when they last typed their password (auth_time); a renewal
	// of the token keeps it (E-1141). Zero for an account that has none.
	SignedIn time.Time `json:"-"`
	// Session is the browser session they signed in to, which an app's token
	// for them names too; empty without one.
	Session string `json:"-"`
	// Token is the bearer token of the request, which the platform
	// exchanges for one of an app when it acts there as the caller (E-535).
	Token string `json:"-"`
	// Client is the assistant's own at the identity, for ViaAssistant.
	Client string `json:"-"`
	// For is the role of the person an agent's task works for, when that
	// person is no admin: the agent reads as they would (E-234).
	For string `json:"-"`
	// Support describes a support account's access for the record; empty
	// for everyone else (E-392).
	Support string `json:"-"`
	// Desk is whose assistant does an agent's work (E-893), for the record.
	Desk string `json:"-"`
}

// toModel tells whether what c reads goes on to a model or an app that is
// not the cell's to answer for: an agent's reads, and those of an assistant
// or app that acts for a person. No secret does (E-103).
func (c *Caller) toModel() bool { return c.Role == RoleAgent || c.Via != "" }

// ViaAssistant marks a call a person's assistant makes through the MCP
// gateway (E-141).
const ViaAssistant = "assistant"

// ViaApp marks a call an app makes for the person signed in to it, with a
// token its own client exchanged (E-445).
const ViaApp = "app"

// ViaA2A marks what an outside agent sends through A2A (E-99): its words,
// not the person's whose token it holds.
const ViaA2A = "a2a"

// RoleOf maps identity groups to an API role: admins may do everything,
// managers decide on their departments' changes, auditors read the record,
// agents read and propose changes, viewers read, everyone else nothing. A
// person in more than one group gets the role that may do most; one among
// the people's roles stays one also in cell-agents: agents are the
// platform's own accounts, and a person reads outside of tasks.
func RoleOf(groups []string) string {
	switch {
	case slices.Contains(groups, GroupAdmins):
		return RoleAdmin
	case slices.Contains(groups, GroupManagers):
		return RoleManager
	case slices.Contains(groups, GroupAuditors):
		return RoleAuditor
	case slices.Contains(groups, GroupViewers):
		return RoleViewer
	case slices.Contains(groups, GroupAgents):
		return RoleAgent
	}
	return RoleNone
}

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
	PruneAssistants(ctx context.Context, before time.Time) (int, error)
	// The client of a person's assistant in the cell (E-504).
	OwnAssistant(ctx context.Context, clientID, name, redirect string) error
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
	// asked is what several parts of one page read now, together.
	asked singleflight.Group
	// zoned is the cell's time zone as it was read last (zone).
	zoned atomic.Pointer[zoneRead]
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
	// remembers of the tokens (nil: nothing).
	Authenticate func(ctx context.Context, token string) (*Caller, error)
	Forget       func()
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
	// Login describes the identity login of first-party clients
	// (GET /v0/login); Console, if set, is served on its own host.
	Login   *Login
	Console *Console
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
	reach    grown
	apiDocs  apiDocs
	requests requestWork
	devices  deviceWork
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

// route is one operation of the API; the tests check the table against
// the OpenAPI document.
type route struct {
	method, path string
	role         string // minimum role; "" means no authentication
	handle       func(w http.ResponseWriter, r *http.Request, c *Caller) error
}

// Viewers read the state of the cell only (E-63): apps, changes, backups,
// machines and the backup target. Tasks, pods, events and logs are for
// agents and admins, people and groups for admins; viewerRoutes in the tests
// pins that list.
func (s *Server) routes() []route {
	return []route{
		{"GET", "/healthz", "", s.healthz},
		{"GET", "/readyz", "", s.healthz},
		{"GET", cell.BehalfKeysPath, "", s.behalfKeys},
		{"GET", "/openapi.yaml", "", s.openapi},
		{"GET", "/v0/login", "", s.getLogin},
		// Whoever holds the link the installation ended with (E-681).
		{"GET", "/v0/first-account", "", s.getFirstAccount},
		{"POST", "/v0/first-account", "", s.makeFirstAccount},
		{"GET", "/v0/whoami", RoleNone, s.whoami},
		{"POST", toolsPath, RoleNone, s.serveTools},
		{"GET", "/v0/catalog", RoleViewer, s.listCatalog},
		{"GET", "/v0/catalog/{name}", RoleViewer, s.getCatalogEntry},
		{"GET", "/v0/apps", RoleViewer, s.listApps},
		{"POST", "/v0/apps", RoleAgent, s.installApp},
		{"GET", "/v0/apps/{name}", RoleViewer, s.getApp},
		{"PATCH", "/v0/apps/{name}", RoleAgent, s.updateApp},
		{"DELETE", "/v0/apps/{name}", RoleAgent, s.removeApp},
		{"PUT", "/v0/apps/{name}/setup", RoleAgent, s.setAppSetup},
		{"GET", "/v0/backups", RoleViewer, s.listAllBackups},
		{"POST", "/v0/backups", RoleAgent, s.createBackups},
		{"PUT", "/v0/backups/{name}/keep", RoleAgent, s.keepBackup},
		{"GET", "/v0/backups/{name}/changes", RoleAdmin, s.getBackupChanges},
		{"POST", "/v0/backups/{name}/changes", RoleAdmin, s.lookBackupChanges},
		{"DELETE", "/v0/backups/{name}/keep", RoleAdmin, s.releaseBackup},
		{"GET", "/v0/apps/{name}/adaptation", RoleNone, s.getAdaptation},
		{"PUT", "/v0/apps/{name}/adaptation", RoleAdmin, s.setAdaptation},
		{"DELETE", "/v0/apps/{name}/adaptation", RoleAdmin, s.removeAdaptation},
		{"PUT", "/v0/apps/{name}/source", RoleAdmin, s.switchSource},
		{"GET", "/v0/git-access", RoleAdmin, s.getGitAccess},
		{"PUT", "/v0/git-access", RoleAdmin, s.setGitAccess},
		{"DELETE", "/v0/git-access", RoleAdmin, s.removeGitAccess},
		{"GET", "/v0/apps/{name}/backups", RoleViewer, s.listBackups},
		{"GET", "/v0/apps/{name}/wishes", RoleViewer, s.listWishes},
		{"POST", "/v0/apps/{name}/backups", RoleAgent, s.createBackup},
		{"POST", "/v0/apps/{name}/restore", RoleAgent, s.restoreApp},
		{"POST", "/v0/apps/{name}/database/restore", RoleAgent, s.restoreDatabase},
		{"POST", "/v0/apps/{name}/copy", RoleAgent, s.copyApp},
		{"GET", "/v0/apps/{name}/data-copy", RoleViewer, s.listDataSources},
		{"POST", "/v0/apps/{name}/data-copy", RoleViewer, s.askDataCopy},
		{"POST", "/v0/apps/{name}/restart", RoleAgent, s.restartApp},
		{"POST", "/v0/apps/{name}/commands", RoleAgent, s.runAppCommand},
		{"POST", "/v0/apps/{name}/help", RoleAgent, s.readAppHelp},
		{"POST", "/v0/apps/{name}/files/list", RoleAgent, s.listAppFiles},
		{"POST", "/v0/apps/{name}/files/read", RoleAgent, s.readAppFile},
		{"POST", "/v0/apps/{name}/files/edit", RoleAgent, s.editAppFile},
		{"POST", "/v0/apps/{name}/database/sql", RoleAgent, s.runAppSql},
		{"GET", "/v0/apps/{name}/access", RoleViewer, s.getAccess},
		{"GET", "/v0/own-apps", RoleAdmin, s.listOwnApps},
		{"PUT", "/v0/own-apps/policy", RoleAdmin, s.setOwnPolicy},
		{"GET", "/v0/deploys", RoleAdmin, s.listDeploys},
		{"POST", "/v0/deploys", RoleAdmin, s.createDeploy},
		{"POST", "/v0/deploys/upload", RoleAdmin, s.uploadDeploy},
		{"GET", "/v0/deploys/{name}", RoleAgent, s.getDeploy},
		{"GET", "/v0/deploys/{name}/files", RoleAgent, s.listDeployFiles},
		{"GET", "/v0/deploys/{name}/tree", RoleAdmin, s.getDeployTree},
		{"POST", "/v0/deploys/{name}/start", RoleAdmin, s.startDeploy},
		{"POST", "/v0/deploys/{name}/adjust", RoleAdmin, s.adjustDeploy},
		{"POST", "/v0/deploys/{name}/allow", RoleAdmin, s.allowDeploy},
		{"POST", "/v0/deploys/{name}/cancel", RoleAdmin, s.cancelDeploy},
		{"POST", "/v0/deploys/{name}/again", RoleAdmin, s.againDeploy},
		{"PUT", "/v0/deploys/{name}/updates", RoleAdmin, s.setDeployUpdates},
		{"PUT", "/v0/deploys/{name}/credentials", RoleAdmin, s.setDeployCredentials},
		{"PUT", "/v0/deploys/{name}/manifest", RoleAgent, s.setDeployManifest},
		{"POST", "/v0/deploys/{name}/malware/accept", RoleAdmin, s.acceptDeployMalware},
		{"POST", "/v0/deploys/{name}/malware/replace", RoleAdmin, s.replaceDeployMalware},
		{"PUT", "/v0/deploys/{name}/malware/edits", RoleAgent, s.replaceDeployPackages},
		{"GET", "/v0/capabilities", RoleAgent, s.getCapabilityMap},
		{"PUT", "/v0/apps/{name}/capabilities", RoleAdmin, s.setAppCapabilities},
		{"DELETE", "/v0/apps/{name}/capabilities", RoleAdmin, s.resetAppCapabilities},
		{"PUT", "/v0/deploys/{name}/capabilities", RoleAgent, s.setDeployCapabilities},
		{"GET", "/v0/malware", RoleAgent, s.getMalware},
		{"GET", "/v0/devices", RoleAgent, s.listDevices},
		{"PUT", "/v0/devices/switch", RoleAdmin, s.switchDevices},
		{"PUT", "/v0/devices/settings", RoleAdmin, s.setDeviceSettings},
		{"PUT", "/v0/devices/wifi", RoleAdmin, s.setDeviceWiFi},
		{"DELETE", "/v0/devices/wifi", RoleAdmin, s.removeDeviceWiFi},
		{"GET", "/v0/device-apps", RoleAgent, s.findDeviceApps},
		{"PUT", "/v0/device-apps/{app}", RoleAdmin, s.setDeviceApp},
		{"DELETE", "/v0/device-apps/{app}", RoleAdmin, s.removeDeviceApp},
		{"DELETE", "/v0/devices/{id}", RoleAdmin, s.removeDevice},
		{"PUT", "/v0/devices/{id}/lost", RoleAdmin, s.loseDevice},
		{"DELETE", "/v0/devices/{id}/lost", RoleAdmin, s.findDevice},
		{"POST", "/v0/devices/{id}/erase", RoleAdmin, s.eraseDevice},
		{"PUT", "/v0/devices/{id}/allowed", RoleAdmin, s.allowDevice},
		{"GET", "/v0/me/devices", RoleNone, s.listMyDevices},
		{"POST", "/v0/me/devices/codes", RoleNone, s.createDeviceCode},
		{"DELETE", "/v0/me/devices/{id}", RoleNone, s.removeMyDevice},
		{"PUT", "/v0/me/devices/{id}/lost", RoleNone, s.loseMyDevice},
		{"DELETE", "/v0/me/devices/{id}/lost", RoleNone, s.findMyDevice},
		{"GET", "/v0/devices/install.sh", "", s.deviceInstallScript},
		{"GET", "/v0/devices/packages/{kind}/{arch}", "", s.devicePackage},
		{"GET", "/v0/devices/program/{os}/{arch}", "", s.deviceProgramFile},
		{"POST", "/v0/devices/join", "", s.joinDevice},
		{"POST", "/v0/devices/report", "", s.reportDevice},
		{"GET", "/v0/vulnerabilities", RoleAgent, s.getVulnerabilities},
		{"POST", "/v0/malware/check", RoleViewer, s.checkPackages},
		{"PUT", "/v0/malware/scanner", RoleAdmin, s.setScanner},
		{"GET", "/v0/quarantine", RoleAgent, s.getQuarantine},
		{"POST", "/v0/quarantine", "", s.holdFind},
		{"POST", "/v0/quarantine/{id}/release", RoleAdmin, s.releaseFind},
		{"GET", "/v0/quarantine/{id}/content", RoleAdmin, s.getFindContent},
		{"DELETE", "/v0/quarantine/{id}", RoleAdmin, s.deleteFind},
		{"POST", "/v0/apps/{name}/reconnect", RoleAdmin, s.reconnectApp},
		{"PUT", "/v0/apps/{name}/sensor", RoleAdmin, s.setSensorAllowed},
		{"POST", "/v0/sensor/hits", "", s.takeSensorHits},
		{"GET", "/v0/alerts", RoleAgent, s.listAlerts},
		{"GET", "/v0/alerts/{name}", RoleAgent, s.getAlert},
		{"POST", "/v0/alerts/{name}/sort", RoleAgent, s.sortAlert},
		{"POST", "/v0/alerts/{name}/decide", RoleAdmin, s.decideAlert},
		{"PUT", "/v0/apps/{name}/access", RoleAdmin, s.setAccess},
		{"DELETE", "/v0/apps/{name}/command-rules/{n}", RoleAdmin, s.takeBackCommandRule},
		{"PUT", "/v0/apps/{name}/reach", RoleAgent, s.setReach},
		{"GET", "/v0/apps/{name}/rules", RoleAgent, s.getReachRules},
		{"PUT", "/v0/apps/{name}/rules", RoleAgent, s.setReachRules},
		{"POST", "/v0/apps/{name}/rules/check", RoleAgent, s.checkReach},
		{"GET", "/v0/places", RoleAgent, s.listPlaces},
		{"PUT", "/v0/places/{place}", RoleAdmin, s.setPlace},
		{"DELETE", "/v0/places/{place}", RoleAdmin, s.removePlace},
		{"PUT", "/v0/apps/{name}/limits", RoleAgent, s.setRouteLimits},
		{"PUT", "/v0/apps/{name}/bandwidth", RoleAgent, s.setAppBandwidth},
		{"PUT", "/v0/apps/{name}/under-attack", RoleAgent, s.setUnderAttack},
		{"GET", "/v0/protection", RoleAgent, s.getProtection},
		{"PUT", "/v0/protection", RoleAdmin, s.setProtection},
		{"GET", "/v0/protection/bans", RoleAgent, s.listBans},
		{"DELETE", "/v0/protection/bans/{address}", RoleAdmin, s.liftBan},
		{"GET", "/v0/mail/senders", RoleAgent, s.listMailSenders},
		{"POST", "/v0/mail/senders/{address}/hold", RoleAgent, s.holdMailSender},
		{"POST", "/v0/mail/senders/{address}/release", RoleAdmin, s.releaseMailSender},
		{"POST", "/v0/mail/senders/{address}/lock", RoleAdmin, s.lockMailSender},
		{"PUT", "/v0/mail/sender-limits", RoleAdmin, s.setSenderLimit},
		{"GET", "/v0/refused/{status}", "", s.getRefused},
		{"GET", "/v0/geo/pass", "", s.geoPass},
		{"PUT", "/v0/apps/{name}/app-tools", RoleAgent, s.setAppTools},
		{"PUT", "/v0/apps/{name}/credentials", RoleAdmin, s.setAppCredentials},
		{"GET", "/v0/users", RoleAdmin, s.listUsers},
		{"POST", "/v0/users", RoleAdmin, s.createUser},
		{"DELETE", "/v0/users/{name}", RoleAdmin, s.removeUser},
		{"PUT", "/v0/users/{name}/apps", RoleAdmin, s.setGuestApps},
		{"PUT", "/v0/users/{name}/leave", RoleAdmin, s.setLeave},
		{"DELETE", "/v0/users/{name}/leave", RoleAdmin, s.cancelLeave},
		{"GET", "/v0/users/{name}", RoleAdmin, s.getUser},
		{"PATCH", "/v0/users/{name}", RoleAdmin, s.updateUser},
		{"POST", "/v0/users/{name}/tokens", RoleAdmin, s.createUserToken},
		{"POST", "/v0/users/{name}/invite", RoleAdmin, s.inviteUser},
		{"POST", "/v0/users/{name}/lock", RoleAdmin, s.lockUser},
		{"POST", "/v0/users/{name}/unlock", RoleAdmin, s.unlockUser},
		{"GET", "/v0/users/{name}/sessions", RoleAdmin, s.listSessions},
		{"DELETE", "/v0/users/{name}/sessions", RoleAdmin, s.endSessions},
		{"DELETE", "/v0/users/{name}/authenticators", RoleAdmin, s.resetSecondFactor},
		{"POST", "/v0/users/{name}/password", RoleAdmin, s.replacePassword},
		{"GET", "/v0/mailboxes", RoleAdmin, s.listMailboxes},
		{"POST", "/v0/users/{name}/mailbox", RoleAdmin, s.createMailbox},
		{"DELETE", "/v0/users/{name}/mailbox", RoleAdmin, s.removeMailbox},
		{"POST", "/v0/users/{name}/mailbox/passwords", RoleAdmin, s.createMailPassword},
		{"DELETE", "/v0/users/{name}/mailbox/passwords/{id}", RoleAdmin, s.removeMailPassword},
		{"POST", "/v0/users/{name}/mailbox/share", RoleAdmin, s.shareMailbox},
		{"POST", "/v0/shared-mailboxes", RoleAdmin, s.createSharedMailbox},
		{"DELETE", "/v0/shared-mailboxes/{name}", RoleAdmin, s.removeSharedMailbox},
		{"PUT", "/v0/shared-mailboxes/{name}/people/{username}", RoleAdmin, s.setSharedPerson},
		{"DELETE", "/v0/shared-mailboxes/{name}/people/{username}", RoleAdmin, s.removeSharedPerson},
		{"PUT", "/v0/shared-mailboxes/{name}/apps/{app}", RoleAdmin, s.setSharedApp},
		{"DELETE", "/v0/shared-mailboxes/{name}/apps/{app}", RoleAdmin, s.removeSharedApp},
		{"GET", "/v0/security", RoleAdmin, s.security},
		{"GET", "/v0/actions", RoleAdmin, s.listActions},
		// Audit evidence (E-607): agents read the summary in a task of an admin.
		{"GET", "/v0/evidence", RoleAdmin, s.getEvidence},
		{"POST", "/v0/evidence", RoleAdmin, s.createEvidence},
		{"GET", "/v0/boundary", RoleAdmin, s.getBoundary},
		// The record of processing (E-1262).
		{"GET", "/v0/processing", RoleAdmin, s.getProcessing},
		{"PATCH", "/v0/processing", RoleAdmin, s.setProcessing},
		{"POST", "/v0/processing", RoleAdmin, s.createProcessingRecord},
		// When people's data may have got out (E-1263).
		{"GET", "/v0/breaches", RoleAdmin, s.listBreaches},
		{"POST", "/v0/breaches", RoleNone, s.createBreach},
		{"POST", "/v0/breaches/register", RoleAdmin, s.createBreachRegister},
		{"PATCH", "/v0/breaches/{id}", RoleAdmin, s.updateBreach},
		{"POST", "/v0/breaches/{id}/report", RoleAdmin, s.createBreachReport},
		{"GET", "/v0/wiring", RoleAgent, s.getWiring},
		{"GET", "/v0/sign-ins", RoleAgent, s.getSignIns},
		{"PUT", "/v0/apps/{name}/expected-hosts", RoleAdmin, s.setExpectedHosts},
		{"GET", "/v0/actions/{id}/impact", RoleAdmin, s.actionImpact},
		{"POST", "/v0/actions/{id}/undo", RoleAdmin, s.undoAction},
		{"GET", "/v0/login-policy", RoleAdmin, s.getLoginPolicy},
		{"PUT", "/v0/login-policy", RoleAdmin, s.setLoginPolicy},
		{"GET", "/v0/mail", RoleAgent, s.getMail},
		{"GET", "/v0/dns", RoleAgent, s.getDNS},
		{"GET", "/v0/certificates", RoleAgent, s.listCertificates},
		{"GET", "/v0/ports/outside", RoleAgent, s.checkOutsidePorts},
		{"PUT", "/v0/dns/zones/{zone}", RoleAdmin, s.setDNSZone},
		{"DELETE", "/v0/dns/zones/{zone}", RoleAdmin, s.removeDNSZone},
		{"POST", "/v0/dns/records", RoleAdmin, s.setDNSRecords},
		{"GET", "/v0/mail/domain", RoleAgent, s.getMailDomain},
		{"PUT", "/v0/mail/domain", RoleAdmin, s.setMailDomain},
		// Mail waits at its senders from the final export on (E-630).
		{"DELETE", "/v0/mail/pause", RoleAdmin, s.takeMailAgain},
		{"GET", "/v0/channels", RoleAdmin, s.listChannels},
		{"PUT", "/v0/channels/{name}", RoleAdmin, s.setChannel},
		{"DELETE", "/v0/channels/{name}", RoleAdmin, s.removeChannel},
		{"POST", "/v0/channels/{name}/test", RoleAdmin, s.testChannel},
		{"GET", "/v0/health/ping", RoleAdmin, s.getPingAddress},
		{"PUT", "/v0/health/ping", RoleAdmin, s.setPingAddress},
		{"DELETE", "/v0/health/ping", RoleAdmin, s.removePingAddress},
		{"GET", "/v0/mail/revoking", RoleAdmin, s.getRevoking},
		{"GET", "/v0/mail/backup", RoleAdmin, s.getMailBackup},
		{"POST", "/v0/mail/restore", RoleAdmin, s.restoreMail},
		{"PUT", "/v0/mail", RoleAdmin, s.setMail},
		{"GET", "/v0/models", RoleAgent, s.getModels},
		// Web access for agents (E-359).
		{"GET", "/v0/web-access", RoleAgent, s.getWebAccess},
		{"PUT", "/v0/web-access", RoleAdmin, s.setWebAccess},
		// People's assistants search too (E-505); a page stays the agents'.
		{"GET", "/v0/web/search", RoleNone, s.webSearch},
		{"GET", "/v0/web/page", RoleAgent, s.readWebPage},
		{"PUT", "/v0/models", RoleAdmin, s.setModels},
		{"PUT", "/v0/models/routing", RoleAdmin, s.setModelRouting},
		{"DELETE", "/v0/models/providers/{name}", RoleAdmin, s.removeModelProvider},
		{"GET", "/v0/models/usage", RoleAdmin, s.modelsUsage},
		{"GET", "/v0/models/prices", RoleAdmin, s.getModelPrices},
		{"GET", "/v0/models/offered", RoleAdmin, s.getOffered},
		{"POST", "/v0/models/offered", RoleAdmin, s.askOffered},
		{"GET", "/v0/models/budget", RoleAdmin, s.getBudget},
		{"GET", "/v0/models/spend", RoleAgent, s.getModelsSpend},
		// How the agents' work went (E-772).
		{"GET", "/v0/ai/report", RoleAgent, s.getAIReport},
		{"GET", "/v0/models/tokens", RoleAgent, s.getModelsTokens},
		{"PUT", "/v0/models/budget", RoleAdmin, s.setBudget},
		{"GET", "/v0/models/cell", RoleAgent, s.listLocalModels},
		{"GET", "/v0/models/room", RoleAgent, s.getModelRoom},
		{"PUT", "/v0/models/cell/{name}", RoleAdmin, s.setLocalModel},
		{"DELETE", "/v0/models/cell/{name}", RoleAdmin, s.removeLocalModel},
		{"GET", "/v0/models/keys", RoleAdmin, s.listModelKeys},
		{"POST", "/v0/models/keys", RoleAdmin, s.addModelKey},
		{"DELETE", "/v0/models/keys/{name}", RoleAdmin, s.removeModelKey},
		{"GET", "/v0/databases", RoleAgent, s.listDatabases},
		{"GET", "/v0/databases/clients", RoleAdmin, s.listDBClients},
		{"POST", "/v0/apps/{name}/database/clients", RoleAdmin, s.addDBClient},
		{"DELETE", "/v0/apps/{name}/database/clients/{client}", RoleAdmin, s.removeDBClient},
		{"GET", "/v0/groups", RoleAdmin, s.listGroups},
		{"POST", "/v0/groups", RoleAdmin, s.createGroup},
		{"POST", "/v0/plans", RoleAdmin, s.runPlan},
		{"PATCH", "/v0/groups/{name}", RoleAdmin, s.setGroupStructure},
		{"DELETE", "/v0/groups/{name}", RoleAdmin, s.deleteGroup},
		{"GET", "/v0/groups/{name}/removal", RoleAdmin, s.getGroupRemoval},
		{"PATCH", "/v0/groups/{name}/members", RoleAdmin, s.changeGroupMembers},
		{"GET", "/v0/sso-clients", RoleAdmin, s.listSSO},
		{"GET", "/v0/support", RoleAdmin, s.listSupport},
		{"POST", "/v0/support", RoleAdmin, s.grantSupport},
		{"POST", "/v0/support/{name}/end", RoleAdmin, s.endSupport},
		{"POST", "/v0/sso-clients", RoleAdmin, s.createSSO},
		{"PUT", "/v0/sso-clients/{name}", RoleAdmin, s.updateSSO},
		{"DELETE", "/v0/sso-clients/{name}", RoleAdmin, s.removeSSO},
		{"GET", "/v0/changes", RoleNone, s.listChanges},
		{"GET", "/v0/changes/{name}", RoleViewer, s.getChange},
		{"POST", "/v0/changes/{name}/approve", RoleAdmin, s.approveChange},
		{"POST", "/v0/changes/{name}/reject", RoleAdmin, s.rejectChange},
		{"POST", "/v0/changes/{name}/undo", RoleAdmin, s.undoChange},
		{"GET", "/v0/events", RoleNone, s.events},
		{"GET", "/v0/inbox", RoleNone, s.listInbox},
		{"POST", "/v0/inbox/snooze", RoleNone, s.snoozeInbox},
		{"GET", "/v0/apps/{name}/pods", RoleAgent, s.listPods},
		{"GET", "/v0/apps/{name}/logs", RoleAgent, s.appLogs},
		{"GET", "/v0/apps/{name}/first-sign-in", RoleNone, s.firstSignIn},
		{"POST", "/v0/apps/{name}/first-sign-in/done", RoleAdmin, s.finishSetup},
		{"POST", "/v0/apps/{name}/first-sign-in/password", RoleNone, s.newPassword},
		{"GET", "/v0/apps/{name}/events", RoleAgent, s.appEvents},
		{"GET", "/v0/apps/{name}/usage", RoleAgent, s.appUsage},
		{"GET", "/v0/tasks", RoleAgent, s.listTasks},
		{"POST", "/v0/tasks", RoleAdmin, s.createTask},
		{"POST", "/v0/transcriptions", RoleAdmin, s.transcribe},
		{"POST", "/v0/speech", RoleAdmin, s.speak},
		{"POST", "/v0/attachments", RoleAdmin, s.uploadAttachment},
		{"GET", "/v0/tasks/{name}", RoleAgent, s.getTask},
		{"DELETE", "/v0/tasks/{name}", RoleAdmin, s.deleteTask},
		{"POST", "/v0/tasks/{name}/claim", RoleAgent, s.claimTask},
		{"GET", "/v0/duty", RoleAdmin, s.getDuty},
		{"DELETE", "/v0/duty", RoleAdmin, s.endDuty},
		{"POST", "/v0/duty/work", RoleAdmin, s.takeWork},
		{"POST", "/v0/duty/steps", RoleAdmin, s.doWork},
		{"POST", "/v0/tasks/{name}/finish", RoleAgent, s.finishTask},
		{"POST", "/v0/tasks/{name}/reply", RoleAdmin, s.replyTask},
		{"POST", "/v0/tasks/{name}/stop", RoleAdmin, s.stopTask},
		// A person brought in where the agent cannot go on (E-556).
		{"POST", "/v0/tasks/{name}/handover", RoleAgent, s.handOver},
		{"GET", "/v0/todos", RoleAgent, s.listTodos},
		{"POST", "/v0/todos", RoleAgent, s.createTodo},
		{"POST", "/v0/todos/{id}/check", RoleAgent, s.checkTodo},
		{"POST", "/v0/tasks/{name}/todos/{id}/answer", RoleAdmin, s.answerTodo},
		{"POST", "/v0/rights", RoleAgent, s.requestRight},
		{"POST", "/v0/tasks/{name}/rights/{id}", RoleAdmin, s.answerRight},
		{"DELETE", "/v0/tasks/{name}/rights/{id}", RoleAdmin, s.takeRight},
		{"DELETE", "/v0/agents/{name}/rights/{tool}", RoleAdmin, s.takeAgentRight},
		{"POST", "/v0/tasks/{name}/proposal/approve", RoleAdmin, s.approveProposal},
		{"GET", "/v0/tasks/{name}/items", RoleAgent, s.listItems},
		{"GET", "/v0/tasks/{name}/attachments/{id}", RoleAgent, s.getAttachment},
		{"POST", "/v0/tasks/{name}/items", RoleAgent, s.appendItems},
		// What a person thinks of an answer (E-771).
		{"PUT", "/v0/tasks/{name}/ratings/{at}", RoleAdmin, s.rateAnswer},
		{"DELETE", "/v0/tasks/{name}/ratings/{at}", RoleAdmin, s.removeRating},
		{"GET", "/v0/tasks/{name}/stream", RoleAgent, s.taskStream},
		{"POST", "/v0/tasks/{name}/progress", RoleAgent, s.postProgress},
		{"GET", "/v0/notes", RoleAdmin, s.listNotes},
		{"POST", "/v0/notes", RoleAgent, s.createNote},
		{"PUT", "/v0/notes/{id}", RoleAgent, s.updateNote},
		{"DELETE", "/v0/notes/{id}", RoleAgent, s.deleteNote},
		{"POST", "/v0/notes/{id}/restore", RoleAdmin, s.restoreNote},
		{"POST", "/v0/notes/{id}/purge", RoleAdmin, s.purgeNote},
		// What agents and people kept about a person, for that person (E-558).
		{"POST", "/v0/me/data", RoleNone, s.createMyData},
		{"POST", "/v0/users/{name}/data", RoleAdmin, s.createUserData},
		{"GET", "/v0/me/notes", RoleNone, s.listMyNotes},
		{"DELETE", "/v0/me/notes/{id}", RoleNone, s.forgetMyNote},
		{"POST", "/v0/me/notes/{id}/restore", RoleNone, s.restoreMyNote},
		// How a person wants to be spoken to and when (E-554).
		{"GET", "/v0/me/preferences", RoleNone, s.getMyPreferences},
		{"PUT", "/v0/me/preferences", RoleNone, s.setMyPreferences},
		// The other companies they work at, each with a platform of its own (E-1420).
		{"GET", "/v0/me/companies", RoleNone, s.listMyCompanies},
		{"POST", "/v0/me/companies", RoleNone, s.addMyCompany},
		{"DELETE", "/v0/me/companies/{domain}", RoleNone, s.removeMyCompany},
		{"GET", "/v0/me/notices", RoleNone, s.getMyNotices},
		{"POST", "/v0/me/notices", RoleNone, s.connectMyNotices},
		{"DELETE", "/v0/me/notices/{id}", RoleNone, s.disconnectMyNotices},
		{"POST", "/v0/me/notices/{id}/try", RoleNone, s.tryMyNotices},
		{"GET", "/v0/me/mail-address", RoleNone, s.getMyMailAddress},
		{"PUT", "/v0/me/mail-address", RoleNone, s.setMyMailAddress},
		// Their own password and phones, without an admin (E-933).
		{"GET", "/v0/me/sign-in", RoleNone, s.getMySignIn},
		{"DELETE", "/v0/me/sign-in/phones/{id}", RoleNone, s.removeMyPhone},
		// What does not work for someone who is no admin (E-892).
		{"POST", "/v0/problems", RoleAgent, s.reportProblem},
		// What agents promised to come back to (E-555).
		{"POST", "/v0/promises", RoleAgent, s.createPromise},
		{"GET", "/v0/promises", RoleAdmin, s.listPromises},
		{"GET", "/v0/me/promises", RoleNone, s.listMyPromises},
		{"POST", "/v0/me/promises/{id}/release", RoleNone, s.endPromise(store.PromiseOpen, store.PromiseReleased)},
		{"POST", "/v0/me/promises/{id}/restore", RoleNone, s.endPromise(store.PromiseReleased, store.PromiseOpen)},
		// What agents learned from the admins' decisions (E-557).
		{"GET", "/v0/learning", RoleAdmin, s.listLearning},
		{"POST", "/v0/learning", RoleAdmin, s.decideLearning},
		{"GET", "/v0/health", RoleViewer, s.cellHealth},
		{"GET", "/v0/health/public", "", s.publicHealth},
		{"GET", "/v0/nodes", RoleViewer, s.listNodes},
		{"GET", "/v0/nodes/{name}/usage", RoleViewer, s.nodeHistory},
		{"GET", "/v0/trends", RoleViewer, s.trends},
		{"POST", "/v0/nodes/joins", RoleAdmin, s.createJoin},
		{"POST", "/v0/nodes/{name}/gone", RoleAdmin, s.declareGone},
		{"PATCH", "/v0/nodes/{name}", RoleAdmin, s.describeMachine},
		{"PUT", "/v0/nodes/{name}/planned", RoleAdmin, s.planMachine},
		{"DELETE", "/v0/nodes/{name}/planned", RoleAdmin, s.endPlanned},
		{"GET", "/v0/nodes/{name}/removal", RoleViewer, s.removalPlanOf},
		{"GET", "/v0/capacity", RoleViewer, s.capacity},
		{"POST", "/v0/room", RoleViewer, s.judgeRoom},
		{"GET", "/v0/extras", RoleViewer, s.listExtras},
		{"PUT", "/v0/extras/{name}", RoleAdmin, s.setExtra},
		{"GET", "/v0/hosting", RoleViewer, s.hosting},
		{"GET", "/v0/bookings", RoleViewer, s.listBookings},
		{"POST", "/v0/bookings", RoleAdmin, s.bookMachine},
		{"POST", "/v0/bookings/budget", RoleAdmin, s.askMachineBudget},
		{"DELETE", "/v0/bookings/budget", RoleAdmin, s.endMachineBudget},
		// What takes the disks' room, and what could go (E-564).
		{"GET", "/v0/storage", RoleViewer, s.storage},
		{"PUT", "/v0/storage/files", RoleAdmin, s.setFileRoom},
		{"DELETE", "/v0/leftovers/{name}", RoleAgent, s.removeLeftover},
		{"POST", "/v0/nodes/{name}/removal", RoleAdmin, s.removeMachine},
		{"DELETE", "/v0/nodes/{name}/removal", RoleAdmin, s.keepMachine},
		{"GET", "/v0/nodes/join.sh", "", s.joinScript},
		{"GET", "/v0/backup-gaps", RoleViewer, s.listBackupGaps},
		{"GET", "/v0/backup-target", RoleViewer, s.getBackupTarget},
		{"PUT", "/v0/backup-target", RoleAdmin, s.setBackupTarget},
		{"PUT", "/v0/backup-places/{name}", RoleAdmin, s.setBackupPlace},
		{"DELETE", "/v0/backup-places/{name}", RoleAdmin, s.removeBackupPlace},
		{"GET", "/v0/backup-settings", RoleViewer, s.getBackupSettings},
		{"PUT", "/v0/backup-settings", RoleAdmin, s.setBackupSettings},
		// Move out with all data (E-507), and into another cell (E-508).
		{"GET", "/v0/switchover", RoleAdmin, s.getSwitchover},
		{"POST", "/v0/switchover", RoleAdmin, s.startSwitchover},
		{"DELETE", "/v0/switchover", RoleAdmin, s.stopSwitchover},
		{"PUT", "/v0/switchover/access", RoleAdmin, s.giveSwitchoverAccess},
		{"PUT", "/v0/switchover/google", "", s.takeSwitchoverKey},
		{"PUT", "/v0/switchover/people", RoleAdmin, s.chooseSwitchover},
		{"POST", "/v0/switchover/copy", RoleAdmin, s.copySwitchover},
		{"POST", "/v0/switchover/switch", RoleAdmin, s.switchOver},
		{"POST", "/v0/switchover/finish", RoleAdmin, s.finishSwitchover},
		{"POST", "/v0/switchover/work", "", s.switchWork},
		{"POST", "/v0/switchover/app", "", s.switchApp},
		{"GET", "/v0/exports", RoleAdmin, s.listExports},
		{"POST", "/v0/exports", RoleAdmin, s.createExport},
		{"PUT", "/v0/exports/schedule", RoleAdmin, s.setExportSchedule},
		{"GET", "/v0/exports/{folder}", RoleAdmin, s.getExport},
		{"DELETE", "/v0/exports/{folder}", RoleAdmin, s.deleteExport},
		{"GET", exportDownload, RoleAdmin, s.downloadExport},
		{"POST", exportDownload, RoleAdmin, s.startExportDownload},
		// Moving the whole cell, or leaving for good (E-616).
		{"GET", "/v0/move-out", RoleAdmin, s.moveOutPlan},
		{"POST", "/v0/move-out/name", RoleAdmin, s.moveOutName},
		{"GET", "/v0/end", RoleAdmin, s.endPlan},
		{"POST", "/v0/end", RoleAdmin, s.endCell},
		{"POST", "/v0/emergency-sheet", RoleAdmin, s.createEmergencySheet},
		{"GET", "/v0/move-in", RoleAdmin, s.getMoveIn},
		{"POST", "/v0/move-in", RoleAdmin, s.startMoveIn},
		{"POST", "/v0/move-in/check", RoleAdmin, s.checkMoveIn},
		{"GET", "/v0/move-in/backups", RoleAdmin, s.listFoundBackups},
		{"POST", "/v0/move-in/backups", RoleAdmin, s.lookForBackups},
		{"POST", "/v0/move-in/invites", RoleAdmin, s.sendMoveInvites},
		{"GET", "/v0/company", RoleViewer, s.getCompany},
		{"PUT", "/v0/company", RoleAdmin, s.setCompany},
		{"GET", "/v0/setup", RoleAgent, s.getSetup},
		{"PATCH", "/v0/setup", RoleAdmin, s.updateSetup},
		{"POST", "/v0/setup/plan", RoleAdmin, s.planSetup},
		{"GET", "/v0/update-settings", RoleViewer, s.getUpdateSettings},
		{"PUT", "/v0/update-settings", RoleAdmin, s.setUpdateSettings},
		{"GET", "/v0/rounds", RoleAdmin, s.getRounds},
		{"PUT", "/v0/rounds", RoleAdmin, s.setRounds},
		{"GET", "/v0/rounds/noticed", RoleAdmin, s.listNoticed},
		// Which update waits and when it runs, what it brings, and moving it (E-562).
		{"GET", "/v0/updates", RoleViewer, s.listUpdates},
		{"GET", "/v0/platform-update", RoleViewer, s.getPlatformUpdate},
		{"PUT", "/v0/platform-update", RoleAdmin, s.setPlatformUpdate},
		{"GET", "/v0/platform-update/notes", RoleViewer, s.getPlatformUpdateNotes},
		{"GET", "/v0/updates/{name}/notes", RoleViewer, s.getUpdateNotes},
		{"PUT", "/v0/updates/{name}/postponement", RoleAdmin, s.postponeUpdate},
		{"DELETE", "/v0/updates/{name}/postponement", RoleAdmin, s.resumeUpdate},
		{"GET", "/v0/apps/{name}/tools", RoleNone, s.listAppTools},
		{"POST", appToolPath, RoleNone, s.callAppTool},
		{"GET", "/v0/apps/{name}/api", RoleNone, s.findAppAPI},
		{"POST", "/v0/apps/{name}/api", RoleNone, s.callAppAPI},
		{"GET", "/v0/me/app-keys", RoleNone, s.listMyAppKeys},
		{"PUT", "/v0/me/app-keys/{name}", RoleNone, s.setMyAppKey},
		{"DELETE", "/v0/me/app-keys/{name}", RoleNone, s.removeMyAppKey},
		{"GET", "/v0/me/apps", RoleNone, s.listMyApps},
		{"GET", "/v0/me/search", RoleNone, s.searchEverything},
		{"GET", "/v0/me/workplace", RoleNone, s.getMyWorkplace},
		{"GET", "/v0/me/own-apps", RoleNone, s.getMyOwnApps},
		// What staff ask for (E-494), and the admin's side of it (E-496).
		{"GET", "/v0/me/software", RoleNone, s.findSoftware},
		{"GET", "/v0/me/models", RoleNone, s.getMyModels},
		{"GET", "/v0/me/requests", RoleNone, s.listMyRequests},
		{"POST", "/v0/me/requests", RoleNone, s.createMyRequest},
		{"GET", "/v0/me/requests/{id}", RoleNone, s.getMyRequest},
		{"POST", "/v0/me/requests/{id}/messages", RoleNone, s.answerMyRequest},
		{"POST", "/v0/me/requests/{id}/withdraw", RoleNone, s.withdrawMyRequest},
		{"GET", "/v0/requests", RoleAdmin, s.listRequests},
		{"GET", "/v0/requests/{id}", RoleAdmin, s.getRequest},
		{"POST", "/v0/requests/{id}/decision", RoleAdmin, s.decideRequest},
		{"PUT", "/v0/requests/preparation", RoleAgent, s.prepareRequest},
		// A person's own assistant in the cell (E-502 to E-506).
		{"GET", "/v0/me/assistant", RoleNone, s.getMyAssistant},
		{"POST", "/v0/me/assistant", RoleNone, s.switchOnAssistant},
		{"POST", "/v0/me/assistant/signin", RoleNone, s.finishAssistantSignin},
		{"PATCH", "/v0/me/assistant", RoleNone, s.updateMyAssistant},
		{"DELETE", "/v0/me/assistant", RoleNone, s.removeMyAssistant},
		{"GET", "/v0/assistants", RoleAdmin, s.listAssistants},
		{"PUT", "/v0/assistants/settings", RoleAdmin, s.setAssistantSettings},
		{"GET", "/v0/me/assistants", RoleNone, s.getAssistants},
		{"DELETE", "/v0/me/assistants", RoleNone, s.signOutAssistants},
		{"DELETE", "/v0/me/assistants/{id}", RoleNone, s.signOutAssistant},
		{"POST", RegistrationPath, "", s.registerAssistant},
		{"GET", MetadataPath, "", s.getMetadata},
		{"GET", AuthorizePath, "", s.authorizeAssistant},
		{"GET", "/v0/agents", RoleAdmin, s.listAgents},
		{"PATCH", "/v0/agents/{name}", RoleAdmin, s.updateAgent},
		{"GET", "/v0/agents/{name}/a2a/.well-known/agent-card.json", "", s.agentCard},
		{"POST", "/v0/agents/{name}/a2a", RoleAdmin, s.callAgent},
		{"GET", "/v0/remote-agents", RoleAgent, s.listRemoteAgents},
		{"PUT", "/v0/remote-agents/{name}", RoleAdmin, s.setRemoteAgent},
		{"DELETE", "/v0/remote-agents/{name}", RoleAdmin, s.removeRemoteAgent},
		{"POST", "/v0/agents/{name}/messages", RoleAgent, s.askAgent},
		{"GET", "/v0/agents/{name}/tasks/{id}", RoleAgent, s.getAgentTask},
		{"POST", "/v0/remote-agents/{name}/messages", RoleAgent, s.sendRemoteMessage},
		{"GET", "/v0/remote-agents/{name}/tasks/{id}", RoleAgent, s.getRemoteTask},
		{"GET", "/v0/mcp-servers", RoleAgent, s.listMCPServers},
		{"PUT", "/v0/mcp-servers/{name}", RoleAdmin, s.setMCPServer},
		{"DELETE", "/v0/mcp-servers/{name}", RoleAdmin, s.removeMCPServer},
		{"GET", "/v0/mcp-servers/{name}/tools", RoleAgent, s.listMCPTools},
		{"POST", "/v0/mcp-servers/{name}/tools/{tool}", RoleAgent, s.callMCPTool},
		{"GET", "/v0/context", RoleNone, s.searchContext},
		{"GET", "/v0/context/graph", RoleNone, s.getContextGraph},
		{"GET", "/v0/context/{id}/similar", RoleNone, s.getSimilarContext},
		// What makes the search understand meaning (E-483).
		{"GET", "/v0/knowledge-search", RoleAdmin, s.getKnowledgeSearch},
		{"PUT", "/v0/knowledge-search", RoleAdmin, s.setKnowledgeSearch},
		{"PUT", "/v0/context/{id}/links/{to}", RoleNone, s.connectContextEntries},
		{"DELETE", "/v0/context/{id}/links/{to}", RoleNone, s.disconnectContextEntries},
		{"GET", "/v0/guide", RoleNone, s.getGuide},
		// An own app writes with its key, not as a caller (E-239).
		{"POST", "/v0/apps/{name}/documents", "", s.putAppDocuments},
		{"GET", "/v0/apps/{name}/documents", "", s.listAppDocuments},
		// What an app the platform reads holds right now (E-920).
		{"GET", "/v0/apps/{name}/data", RoleNone, s.describeAppData},
		{"POST", "/v0/apps/{name}/data", RoleNone, s.queryAppData},
		// Anything the API does, for whoever works through words (E-710).
		{"GET", "/v0/operations", RoleNone, s.findOperation},
		{"POST", callPath, RoleNone, s.callOperation},
		{"GET", "/v0/me/handoffs/{id}", RoleNone, s.getMyHandoff},
		{"POST", "/v0/me/handoffs/{id}", RoleNone, s.finishMyHandoff},
		{"POST", "/v0/context", RoleNone, s.createContextEntry},
		{"GET", "/v0/context/{id}", RoleNone, s.getContextEntry},
		{"PUT", "/v0/context/{id}", RoleNone, s.updateContextEntry},
		{"DELETE", "/v0/context/{id}", RoleNone, s.deleteContextEntry},
	}
}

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
		writeError(speaking(w, r), errorf(http.StatusNotFound, "There is nothing at this address | It may be old or mistyped. | Go back and start from the overview. | raw: %s %s", r.Method, r.URL.Path))
	})
	return compress(mux)
}

func (s *Server) wrap(rt route) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w = speaking(w, r)
		// A GET has no body. Go would wait for an announced one before any
		// answer, so it is refused at once: the read ends now, and the
		// connection closes after the answer.
		if (r.Method == http.MethodGet || r.Method == http.MethodHead) && r.ContentLength != 0 {
			if err := http.NewResponseController(w).SetReadDeadline(time.Now()); err != nil {
				writeError(w, unexpected(err))
				return
			}
			_ = r.Body.Close() // fails at once on a body not yet sent; the answer is the same
			writeError(w, errorf(http.StatusBadRequest, "a %s request has no body", r.Method))
			return
		}
		var c *Caller
		if rt.role != "" {
			var err error
			if c = insider(r.Context()); c == nil {
				c, err = s.byPass(w, r, rt)
			}
			if err != nil {
				s.fail(w, r, err)
				return
			}
			if c == nil {
				token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
				if !ok || token == "" {
					writeError(w, errorf(http.StatusUnauthorized, "You are not signed in | The cell does not know who asks. | Sign in."))
					return
				}
				if c, err = s.caller(r.Context(), token); errors.Is(err, keycloak.ErrAway) {
					writeError(w, signInAway(err))
					return
				} else if err != nil {
					writeError(w, s.signedOut(r.Context(), err))
					return
				}
				c.Token = token
				// A support account's role comes from its grant, call by call.
				if c, err = s.asSupport(r.Context(), c); err != nil {
					s.fail(w, r, err)
					return
				}
				if err := s.tooLong(r.Context(), c); err != nil {
					s.fail(w, r, err)
					return
				}
			}
			forWhom(w, c)
			if err := s.callerMay(r, c, rt); err != nil {
				s.refuse(rt, w, r, c, err)
				return
			}
			if err := s.recentForRoute(r.Context(), c, rt); err != nil {
				s.fail(w, r, err)
				return
			}
			if c.Role == RoleAgent {
				ctx, err := s.withAgent(r.Context(), c)
				if err != nil {
					s.refuse(rt, w, r, c, err)
					return
				}
				r = r.WithContext(ctx)
			}
			if c.Role == RoleAgent && !freeOfTask(r, rt.method+" "+rt.path) {
				ctx, err := s.inTask(r, c)
				if err != nil {
					s.refuse(rt, w, r, c, err)
					return
				}
				r = r.WithContext(ctx)
				s.headTask(ctx, w)
				sw := &statusWriter{ResponseWriter: w, step: true}
				defer func() {
					// A call its handler aborted, such as a log stream that
					// broke, has no answer: its step shows nothing.
					if p := recover(); p != nil {
						panic(p)
					}
					s.answered(context.WithoutCancel(ctx), sw)
				}()
				w = sw
				// Checked on every call, after it is recorded: an agent whose
				// spec an admin narrows stops at its next call.
				if r, c, err = s.agentCall(r, c, rt); err != nil {
					s.refuse(rt, w, r, c, err)
					return
				}
			}
		}
		if err := s.limited(rt, r, c); err != nil {
			s.fail(w, r, err)
			return
		}
		r = r.WithContext(readIn(r, c))
		if rt.method == http.MethodGet {
			// From here on lists come from memory (kept); who may read was
			// decided on the cluster itself.
			r = r.WithContext(context.WithValue(r.Context(), answersGet{}, true))
		}
		run := rt
		if c != nil && c.Role == RoleAgent {
			run.handle = s.agentRun(rt)
		}
		// Support's reads are recorded too (E-392).
		if (rt.method != http.MethodGet || c != nil && c.Support != "") && s.Actions != nil && (!unrecorded[rt.method+" "+rt.path] || c != nil && c.Role == RoleAgent && (rt.path == callPath || rt.path == appToolPath)) {
			s.act(run, w, r, c)
			return
		}
		if err := run.handle(w, r, c); err != nil {
			s.fail(w, r, err)
		}
	}
}

// callerMay refuses c a call of rt that their role does not reach, or that
// they make through an assistant or an app that may not make it for them.
func (s *Server) callerMay(r *http.Request, c *Caller, rt route) error {
	if err := s.roleMay(r, c, rt); err != nil {
		return err
	}
	switch c.Via {
	case ViaAssistant:
		return directly(r.Context(), rt)
	case ViaApp:
		return s.appMay(r.Context(), c.App, rt)
	}
	return nil
}

// agentCall checks a call of rt an agent makes in its task, recorded
// already, and answers the request and the caller it goes on as. What one
// app's logs say must not end up in another's, so a task the platform opened
// about an app reads and changes that app only. A person's conversation
// reaches what they reach (E-880).
func (s *Server) agentCall(r *http.Request, c *Caller, rt route) (*http.Request, *Caller, error) {
	r, err := s.callAsSaid(r, c, rt)
	if err != nil {
		return r, c, err
	}
	a, task := agentOf(r.Context()), taskOf(r.Context())
	op, err := operationOf(rt)
	if err != nil {
		return r, c, err
	}
	call, get := rt.method+" "+rt.path, rt.method == http.MethodGet
	task.Op, task.Reads = op.ID, get
	ctx := context.WithValue(r.Context(), taskKey{}, task)
	r = r.WithContext(ctx)
	app := task.App
	if pathApp(call) {
		app = task.aboutApp(r.PathValue("name"))
	}
	if err := mayTake(a, task.Kind, task.App); err != nil {
		return r, c, err
	}
	if err := mayCall(a, rt.method, rt.path, task.holds(app)); err != nil {
		return r, c, askable(a, task, err)
	}
	if task.Kind == cellv1.TaskRequest && !slices.Contains(cellv1.RequestCalls, op.ID) {
		// What staff write steers this task, so no tool or right of the
		// agent's counts beyond these (E-496).
		return r, c, errorf(http.StatusForbidden, "a request's task only looks for what the request would be: %s", opList(cellv1.RequestCalls))
	}
	if task.Kind == cellv1.TaskAlert && !slices.Contains(cellv1.AlertCalls, op.ID) {
		// What the app called its programs steers this task, so it reads the
		// app and gives its verdict, nothing more (E-517).
		return r, c, errorf(http.StatusForbidden, "an alert's task only reads the app and sorts the alert: %s", opList(cellv1.AlertCalls))
	}
	if err := s.ancestorsMay(ctx, task, rt.method, rt.path); err != nil {
		return r, c, err
	}
	person, err := s.requesterOf(ctx, task.Requester)
	if err != nil {
		return r, c, err
	}
	if task.Asked, err = s.askedFor(ctx, task, person, r.Header.Get(AskedForHeader)); err != nil {
		return r, c, err
	}
	if task.theirHands() {
		if err := stillActive(person, task.Name, task.Requester, task.For); err != nil {
			return r, c, err
		}
		task.Person = person.Username
	}
	if name := r.PathValue("name"); pathApp(call) && !task.cellWide(call) && name != task.App && (!task.theirHands() || !get) {
		// Or its copy (E-319), which it reads and changes too, one an admin
		// gave it (E-462), one they named (E-690), or how a company app runs,
		// for a task about the whole cell (E-780).
		inside, err := s.readsInside(ctx, task, call, name)
		if err != nil {
			return r, c, err
		}
		if !inside {
			if _, err := s.changeTarget(ctx, cellv1.ChangeRequestSpec{App: name}, task); err != nil {
				return r, c, askable(a, task, err)
			}
		}
	}
	if strings.HasPrefix(rt.path, "/v0/deploys/{name}") {
		if err := s.deployOfTask(ctx, r.PathValue("name")); err != nil {
			return r, c, err
		}
	}
	narrow, err := forRequester(c, rt, task, person)
	if err != nil {
		return r, c, err
	}
	task.Out = carriesOut[call] && task.Asked.letsOut(op.ID, r)
	if task.Private && carriesOut[call] && !task.Out && !outWithYes[op.ID] {
		return r, c, staysHere(task.Requester.Name)
	}
	return r.WithContext(context.WithValue(ctx, taskKey{}, task)), narrow, nil
}

// agentRun is rt's handler as an agent's call reaches it: a setting waits
// for the person, or is made as they asked.
func (s *Server) agentRun(rt route) func(http.ResponseWriter, *http.Request, *Caller) error {
	call, handle := rt.method+" "+rt.path, rt.handle
	if sp, ok := proposable[call]; ok && sp.check != nil {
		handle = s.propose(sp)
	}
	handle = s.orAsked(rt, handle)
	if !carriesOut[call] || call == "POST /v0/mcp-servers/{name}/tools/{tool}" { // checks itself what goes without a yes
		return handle
	}
	// A call it made in parallel may have marked the task since (E-236):
	// checked again right before this one runs.
	return func(w http.ResponseWriter, r *http.Request, c *Caller) error {
		if err := s.stillOpen(r.Context()); err != nil {
			return err
		}
		return handle(w, r, c)
	}
}

// agentTool tells whether the contract gives agents call as a tool of their
// own (x-agent). That is all that opens it to them (E-960): a setting they
// only propose (E-202), a plan too (E-531), and forRequester keeps what the
// role of the task's person does not reach.
func agentTool(call string) bool {
	ops, err := operations()
	return err == nil && ops[call].Agent
}

// roleMay refuses a call c's role does not reach.
func (s *Server) roleMay(r *http.Request, c *Caller, rt route) error {
	call := rt.method + " " + rt.path
	if err := guestMay(c, call); err != nil {
		return err
	}
	// A support account without a running grant calls nothing but whoami
	// (E-405), not even what is open to everyone signed in; its assistant
	// finds that one tool.
	noGrant := c.Support != "" && c.Role == RoleNone && call != "GET /v0/whoami" && call != "POST "+toolsPath
	got, ok := rank[c.Role]
	if !noGrant && (ok && got >= rank[rt.role] || granted[c.Role][call] || c.Role == RoleAgent && agentTool(call) || supportMay(c.Role, rt) || s.memberMay(r, c, rt) || s.ownerMay(r, c, rt) || s.ownTaskMay(r, c, rt)) {
		return nil
	}
	if c.Support != "" {
		return errorf(http.StatusForbidden, "%s may not do this as support | The access an admin gave does not cover it. | Ask an admin for more, or ask them to do it. | raw: %s (%s)", c.Username, call, c.Support)
	}
	if why := s.memberWhy(r, c, rt); why != "" {
		return errorf(http.StatusForbidden, "%s", why)
	}
	if name := r.PathValue("name"); ownTaskCalls[call] && name != "" && strings.HasPrefix(rt.path, "/v0/tasks/") && onlyTheirs(c) {
		if _, _, err := s.taskToRead(r.Context(), name); err != nil {
			return err
		}
		return notYours(name)
	}
	// Whoever reads this, a person or their AI, gets it done all the same:
	// those who can hear of it.
	need, yours := rt.role, "yours is "+string(c.Role)
	if need == RoleAgent {
		need = RoleAdmin // the next one a person can have
	}
	if c.Role == RoleNone {
		yours = "you have none"
	}
	admin, admins := s.team(r.Context()).anAdmin(c.Username)
	return &Error{Status: http.StatusForbidden, Code: "forbidden", Msg: "This is for those who run the IT here",
		Detail: fmt.Sprintf("It takes the role %s, and %s. Nothing was done.", need, yours),
		Next: []Step{{Text: "Hand it to them: say what you want to reach.", Operation: "createTask"},
			{Text: "Should you be able to do it yourself? Ask " + admin + " for the role.", People: admins}}}
}

func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var apiErr *Error
	if !errors.As(err, &apiErr) {
		// Whoever asked may have gone meanwhile, by closing the page: no error.
		if gone := r.Context().Err(); gone == nil || !errors.Is(err, gone) {
			s.log().Error("request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		}
		if apiErr = unexpected(err); errors.Is(err, keycloak.ErrAway) {
			if apiErr = signInAway(err); r.Method != http.MethodGet {
				apiErr.Code = "" // it had begun, so it is not repeated blindly
			}
		}
	}
	writeError(w, apiErr)
}

// unexpected is an error the API did not expect, as people read it
// (E-519): a fixed headline, what to do, and the Go error as the evidence.
func unexpected(err error) *Error {
	return &Error{
		Status: http.StatusInternalServerError,
		Msg:    "That did not work",
		Detail: "A part of the platform failed, not you. What was there before is still there.",
		Next:   []Step{{Text: "Try again in a minute."}, {Text: "If it stays like this, let the Ops agent look into it."}},
		Raw:    err.Error(),
	}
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

// Error is an API error with its HTTP status, in the shape every failure
// takes (E-519).
type Error struct {
	Status int
	// Code is stable and kebab-case; empty takes the status's (codeOf).
	Code string
	// Msg is the headline: what failed, with its subject, in one sentence.
	Msg string
	// Detail is the cause in plain words.
	Detail string
	// Next are the steps to take, the most likely first.
	Next []Step
	// Evidence is the API path of the record that holds the proof.
	Evidence string
	// Raw is the technical text: an upstream's answer, a Go error.
	Raw string
	// Retry is how long a refused caller waits (Retry-After); 0 for none.
	Retry time.Duration
	// SignedInFor is how long ago the person may have signed in for this, on
	// sign-in-again (max_age of RFC 9470).
	SignedInFor time.Duration
	// Ways are what makes room, on no-room (E-791).
	Ways []roomWay
}

// Step is a next step: text, and the operation that does it if one does.
type Step struct {
	Text string `json:"text" said:"platform"`
	// Operation is the OpenAPI operationId that does the step.
	Operation string `json:"operation,omitempty"`
	// Link is the page outside the cell where the person does the step, such
	// as their account at a provider (E-1138).
	Link string `json:"link,omitempty"`
	// People are who else can do it, by the names people have.
	People []string `json:"people,omitempty"`
}

// Error is all of it but the technical text, for whoever passes it on as
// one text.
func (e *Error) Error() string {
	if e.Detail == "" && len(e.Next) == 0 {
		return e.Msg
	}
	return failureText(e)
}

// errorf is a failure in one line, its parts in the order a person asks
// (E-730): "What happened | Why | What to do (operationId) | raw: technical
// text"; a step done outside the cell ends in its page instead,
// "(https://…)". Ids of tasks, deploys and the like, status codes and an upstream's
// words belong into raw. What only a program can cause may stay one sentence
// that names the field.
func errorf(status int, format string, args ...any) *Error {
	asked := strings.Split(format, " | ")
	return inParts(status, asked, strings.SplitN(fmt.Sprintf(format, args...), " | ", len(asked)))
}

// unfit is a value a person entered that does not fit. The check that
// refused it (such as cell.TargetRequest.Check) writes the parts itself, in
// the form errorf reads.
func unfit(err error) *Error {
	parts := strings.Split(err.Error(), " | ")
	return inParts(http.StatusBadRequest, parts, parts)
}

// unfitAs is unfit with a code of its own.
func unfitAs(code string, err error) *Error {
	e := unfit(err)
	e.Code = code
	return e
}

// notTaken is what the cluster refused to store, as its rules for the
// object say: they are written for whoever writes one, so they are the
// evidence.
func notTaken(err error) *Error {
	return errorf(http.StatusBadRequest, "This cannot be saved as it is | One of the entries does not fit. Nothing was changed. | Check what you entered and try again. | raw: %v", err)
}

// inParts reads the parts of a text; asked is each before its arguments
// went in.
func inParts(status int, asked, parts []string) *Error {
	e := &Error{Status: status, Msg: parts[0]}
	for i, p := range parts[1:] {
		if raw, ok := strings.CutPrefix(p, "raw: "); ok {
			e.Raw = raw
		} else if e.Detail == "" {
			if causeGiven.MatchString(asked[i+1]) {
				p = strings.ToUpper(p[:1]) + strings.ReplaceAll(p[1:], "..", ".")
			}
			e.Detail = p
		} else {
			e.Next = append(e.Next, stepOf(p))
		}
	}
	return e
}

// causeGiven is a cause whose first sentence is an argument: it may start
// small and bring its own full stop.
var causeGiven = regexp.MustCompile(`^%(\[\d\])?[sv]\.( |$)`)

var (
	stepOperation = regexp.MustCompile(` \(([a-z][A-Za-z]+)\)$`)
	stepLink      = regexp.MustCompile(` \((https://[^ ()]+)\)$`)
)

// stepOf reads a step that may end in the operation that does it, or in the
// page outside the cell where the person does.
func stepOf(text string) Step {
	if m := stepOperation.FindStringSubmatchIndex(text); m != nil {
		return Step{Text: strings.TrimSuffix(text[:m[0]], ".") + ".", Operation: text[m[2]:m[3]]}
	}
	if m := stepLink.FindStringSubmatchIndex(text); m != nil {
		return Step{Text: strings.TrimSuffix(text[:m[0]], ".") + ".", Link: text[m[2]:m[3]]}
	}
	return Step{Text: text}
}

// upstream is a request that a part of the cell or an outside service
// failed (E-519): the headline says which, the next step is to try again,
// and the part's own error is the evidence.
func upstream(status int, err error, format string, args ...any) *Error {
	return &Error{Status: status, Msg: fmt.Sprintf(format, args...), Raw: err.Error(),
		Next: []Step{{Text: "Try again in a minute."}, {Text: "If it stays like this, let the Ops agent look into it."}}}
}

// codeOf is the code of an error without one of its own: its status's.
func codeOf(e *Error) string {
	if e.Code != "" {
		return e.Code
	}
	switch e.Status {
	case http.StatusBadRequest:
		return "invalid"
	case http.StatusUnauthorized:
		return "signed-out"
	case http.StatusForbidden:
		return "forbidden"
	case http.StatusNotFound:
		return "not-found"
	case http.StatusConflict:
		return "conflict"
	case http.StatusRequestEntityTooLarge:
		return "too-large"
	case http.StatusTooManyRequests:
		return "rate-limited"
	case http.StatusBadGateway:
		return "upstream"
	case http.StatusServiceUnavailable:
		return "unavailable"
	case http.StatusGatewayTimeout:
		return "timeout"
	case http.StatusInternalServerError:
		return "internal"
	}
	return strings.ToLower(strings.ReplaceAll(http.StatusText(e.Status), " ", "-"))
}

// errorBody is an error as the API answers it (Error in openapi.yaml).
type errorBody struct {
	Error    string    `json:"error" said:"platform"`
	Code     string    `json:"code"`
	Detail   string    `json:"detail,omitempty" said:"platform"`
	Next     []Step    `json:"next,omitempty"`
	Evidence string    `json:"evidence,omitempty"`
	Raw      string    `json:"raw,omitempty"`
	Ways     []roomWay `json:"ways,omitempty"`
}

func writeError(w http.ResponseWriter, e *Error) {
	if e.Retry > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(e.Retry.Seconds()))))
	}
	if e.SignedInFor > 0 {
		w.Header().Set("WWW-Authenticate", fmt.Sprintf(`Bearer error="insufficient_user_authentication", max_age="%.0f"`, e.SignedInFor.Seconds()))
	}
	b := errorBody{Error: e.Msg, Code: codeOf(e), Detail: e.Detail, Next: e.Next, Evidence: e.Evidence, Raw: e.Raw, Ways: e.Ways}
	lang := saysIn(w)
	in := saidIn(w, b.wholly(lang))
	if in == "" && !say.Knows(lang, b.Error) {
		lang = "" // as with a letter: what happened decides for all of it
	}
	encode(w, e.Status, say.Answer(lang, b))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	encode(w, status, say.Answer(saidIn(w, saysIn(w)), v))
}

func encode(w http.ResponseWriter, status int, v any) {
	var body bytes.Buffer
	_ = json.NewEncoder(&body).Encode(v)
	w.Header().Set("Content-Type", "application/json")
	// It tells compress that the first piece is all of it.
	w.Header().Set("Content-Length", strconv.Itoa(body.Len()))
	w.WriteHeader(status)
	_, _ = w.Write(body.Bytes())
}

// readJSON decodes a request body strictly: unknown fields are an error, so
// nobody can slip an approval into a request. An action called without a
// body reads it as {}, so its own checks say what is missing; a PUT or PATCH
// sets what its body says and needs one.
func readJSON(r *http.Request, v any) error { return readJSONUpTo(r, v, 1<<20) }

// readJSONUpTo is readJSON for a body of at most limit bytes.
func readJSONUpTo(r *http.Request, v any, limit int64) error {
	dec := json.NewDecoder(io.LimitReader(r.Body, limit))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if errors.Is(err, io.EOF) && r.Method != http.MethodPut && r.Method != http.MethodPatch {
		return nil
	}
	return bodyError(err, v)
}

// bodyError says in plain words why a request body does not decode into v;
// nil for no error.
func bodyError(err error, v any) error {
	if err == nil {
		return nil
	}
	e := &Error{Status: http.StatusBadRequest, Msg: "The request body does not fit this call", Raw: err.Error()}
	var typ *json.UnmarshalTypeError
	var syn *json.SyntaxError
	switch field, unknown := strings.CutPrefix(err.Error(), "json: unknown field "); {
	case errors.Is(err, io.EOF):
		e.Msg, e.Detail, e.Raw = "This call needs a JSON body", takes(v), ""
	case unknown:
		e.Detail = "It has the field " + field + ", which this call does not take."
	case errors.As(err, &typ):
		e.Detail = fmt.Sprintf("The field %q holds a %s, which does not fit it.", typ.Field, typ.Value)
	case errors.As(err, &syn):
		e.Detail = "It is not valid JSON."
	}
	return e
}

// takes names the fields a body of v's type has, as a sentence; "" for a
// body that is not a struct.
func takes(v any) string {
	t := reflect.TypeOf(v)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct {
		return ""
	}
	var names []string
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if !f.IsExported() || name == "-" {
			continue
		}
		if name == "" {
			name = f.Name
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return ""
	}
	return "It takes " + cell.AndList(names) + "."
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
