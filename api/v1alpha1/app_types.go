package v1alpha1

import (
	"cmp"
	"context"
	"fmt"
	"net/netip"
	"reflect"
	"regexp"
	"slices"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// App is an installed app. Its spec is the catalog manifest plus the
// customer's choices; see docs/app-manifest.md.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Version",type=string,JSONPath=`.status.version`
// +kubebuilder:printcolumn:name="URL",type=string,JSONPath=`.status.url`
// +kubebuilder:validation:XValidation:rule="self.metadata.name.matches('^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$')",message="name must be a DNS label of at most 40 characters"
// +kubebuilder:validation:XValidation:rule="!self.metadata.name.startsWith('cell-')",message="names starting with cell- belong to the platform (its own clients in the identity)"
// +kubebuilder:validation:XValidation:rule="!(self.metadata.name in ['account', 'account-console', 'admin-cli', 'broker', 'realm-management', 'security-admin-console'])",message="names of the identity's own clients belong to the platform"
// +kubebuilder:validation:XValidation:rule="!has(self.spec.access) || !has(self.spec.access.appTools) || self.spec.access.appTools.all(t, t.app != self.metadata.name)",message="access.appTools names other apps: an app calls its own tools directly"
type App struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AppSpec   `json:"spec"`
	Status AppStatus `json:"status,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="!has(self.source.image) || !has(self.source.image.containers) || self.source.image.containers.all(c, !has(c.mounts) || c.mounts.all(m, has(self.needs) && has(self.needs.volumes) && self.needs.volumes.exists(v, v.name == m.volume)))",message="a container mounts a volume that needs.volumes does not declare"
// +kubebuilder:validation:XValidation:rule="has(self.owner) == has(oldSelf.owner) && (!has(self.owner) || self.owner == oldSelf.owner)",message="owner is set once, at install, and never changes"
// +kubebuilder:validation:XValidation:rule="!has(self.assistant) || has(self.owner)",message="an assistant (assistant set) belongs to one person: owner is set"
// +kubebuilder:validation:XValidation:rule="has(self.assistant) == has(oldSelf.assistant)",message="assistant is set once, at install, and never removed"
// +kubebuilder:validation:XValidation:rule="has(self.copyOf) == has(oldSelf.copyOf) && (!has(self.copyOf) || self.copyOf == oldSelf.copyOf)",message="copyOf is set once, at install, and never changes"
// +kubebuilder:validation:XValidation:rule="!has(self.copyOf) || (!has(self.owner) && !has(self.mcp) && (!has(self.secondCopy) || !self.secondCopy) && (!has(self.access.ports) || size(self.access.ports) == 0) && (!has(self.access.hosts) || size(self.access.hosts) == 0) && (!has(self.needs) || !has(self.needs.bucketPublic) || !self.needs.bucketPublic))",message="a copy (copyOf set) is no personal app and has no MCP, second copy, ports, hosts of its own or public bucket"
// +kubebuilder:validation:XValidation:rule="!has(self.owner) || !has(self.placement) || !has(self.placement.sensitive) || !self.placement.sensitive",message="a personal app never runs on trusted machines, so it cannot be sensitive"
// +kubebuilder:validation:XValidation:rule="!has(self.owner) || (has(self.source.image) && !has(self.mcp) && (!has(self.access.groups) || size(self.access.groups) == 0) && self.access.auth.mode == 'proxy')",message="a personal app (owner set) runs an image behind the cell login (auth proxy), without MCP or access groups"
// +kubebuilder:validation:XValidation:rule="!has(self.needs) || !has(self.needs.database) || !has(self.needs.database.copyOf) || (has(self.owner) && self.needs.database.engine == 'postgres')",message="a copy of company data (needs.database.copyOf) is for a person's own app with PostgreSQL (E-493)"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.needs) || !has(oldSelf.needs.database) || !has(oldSelf.needs.database.copyOf) || (has(self.needs) && has(self.needs.database) && has(self.needs.database.copyOf))",message="an own app's database that holds a copy of company data stays one: remove the app to end the copy (E-493)"
// +kubebuilder:validation:XValidation:rule="!has(self.owner) || !has(self.needs) || (!has(self.needs.sharedDatabase) && !has(self.needs.speech) && !has(self.needs.context) && !has(self.needs.turn) && !has(self.needs.mailboxes) && !has(self.needs.sharedMailboxes))",message="a personal app has no shared database, speech, writing to the context index, TURN or people's mailboxes: these belong to others or reach them (E-492)"
// +kubebuilder:validation:XValidation:rule="!has(self.owner) || !has(self.needs) || !has(self.needs.bucketPublic) || !self.needs.bucketPublic",message="a personal app's bucket stays inside the cell: opening it to the internet needs an admin's approval"
// +kubebuilder:validation:XValidation:rule="!has(self.owner) || !has(self.access.ports) || size(self.access.ports) == 0",message="a personal app opens no ports: only its owner reaches it, through the cell login; start it for the company"
// +kubebuilder:validation:XValidation:rule="!(has(self.owner) || has(self.copyOf)) || !has(self.needs) || !has(self.needs.sfu)",message="a personal app or a copy has no call server: its media ports open to the internet; start it for the company"
// +kubebuilder:validation:XValidation:rule="!(has(self.owner) || has(self.copyOf)) || (!has(self.access.domain) && (!has(self.access.aliases) || size(self.access.aliases) == 0))",message="a personal app or a copy has no domain of its own: it stays on the cell's address"
// +kubebuilder:validation:XValidation:rule="has(self.source.helm) || has(self.source.image) || (has(self.needs) && has(self.needs.database))",message="an app without helm or image is a database of the cell on its own (E-372, E-418): it needs a database, PostgreSQL, MariaDB or MySQL"
// +kubebuilder:validation:XValidation:rule="!(has(self.owner) || has(self.copyOf)) || !has(self.needs) || !has(self.needs.sharedDatabase)",message="a personal app or a copy shares no database: it would change the live data (E-372)"
// +kubebuilder:validation:XValidation:rule="!has(self.contextCheck) || (has(self.needs) && has(self.needs.context) && self.needs.context && self.access.auth.mode != 'none')",message="contextCheck needs needs.context and a login with the cell's accounts (auth oidc or proxy)"
// +kubebuilder:validation:XValidation:rule="!has(self.connector) || (has(self.needs) && has(self.needs.context) && self.needs.context && has(self.needs.secrets) && self.connector.secret in self.needs.secrets && self.access.auth.mode == 'oidc' && !has(self.contextCheck))",message="connector needs needs.context, its secret in needs.secrets and access.auth.mode oidc, and answers the context check itself"
// +kubebuilder:validation:XValidation:rule="!has(self.firstSignIn) || !has(self.firstSignIn.secret) || (has(self.needs) && has(self.needs.secrets) && self.firstSignIn.secret in self.needs.secrets)",message="firstSignIn.secret names one of needs.secrets"
// +kubebuilder:validation:XValidation:rule="!has(self.needs) || !has(self.needs.mailboxes) || !self.needs.mailboxes || (self.access.auth.mode == 'oidc' && !has(self.copyOf))",message="needs.mailboxes needs the app's own login with the cell's accounts (auth oidc), and a copy reaches no one's mailbox"
// +kubebuilder:validation:XValidation:rule="!has(self.access.reach) || !has(self.owner)",message="a personal app keeps the cell login: only its owner reaches it (no access.reach)"
// +kubebuilder:validation:XValidation:rule="!has(self.access.reach) || self.access.reach != 'network' || ((!has(self.access.ports) || size(self.access.ports) == 0) && (!has(self.access.hosts) || self.access.hosts.all(h, !has(h.kind) || h.kind == 'http')) && (!has(self.needs) || !has(self.needs.sfu)))",message="reach network closes the app to the internet: it has no ports, tcp hosts or call server, which answer the internet past the web"
// +kubebuilder:validation:XValidation:rule="!has(self.access.reach) || self.access.reach != 'signedIn' || self.access.auth.mode == 'proxy' || ((!has(self.access.clients) || size(self.access.clients) == 0) && (!has(self.access.hosts) || size(self.access.hosts) == 0))",message="reach signedIn puts the cell login in front of the app: its clients on devices and extra hosts could not pass it"
// +kubebuilder:validation:XValidation:rule="!(has(self.owner) || has(self.copyOf)) || !has(self.needs) || !has(self.needs.traces)",message="only a company app gets the traces of the cell's agents (needs.traces): they hold what people ask them"
// +kubebuilder:validation:XValidation:rule="!has(self.traceModels) || !self.traceModels || (!has(self.owner) && !has(self.copyOf))",message="only a company app shows what it asks AI models (traceModels): a personal app's words are its owner's"
// +kubebuilder:validation:XValidation:rule="!has(self.knowledge) || !has(self.knowledge.read) || !self.knowledge.read || (!has(self.owner) && !has(self.copyOf) && (!has(self.needs) || !has(self.needs.context) || !self.needs.context))",message="the platform reads a company app into Knowledge (knowledge.read): not a personal app or a copy, and not one that brings its content itself (needs.context)"
// +kubebuilder:validation:XValidation:rule="!has(self.provisioning) || (self.access.auth.mode == 'oidc' && has(self.needs) && has(self.needs.secrets) && self.provisioning.scim.secret in self.needs.secrets)",message="provisioning needs the app's own login (auth oidc) and names its token in one of needs.secrets"
// +kubebuilder:validation:XValidation:rule="!has(self.paused) || !self.paused || (!has(self.owner) && !has(self.copyOf) && (has(self.source.helm) || has(self.source.image)))",message="only a company app that runs something pauses: a personal app, a copy or a database of the cell on its own does not (E-569)"
type AppSpec struct {
	// Owner makes the app personal (E-189): the identity username of the one
	// person who may reach it. Set at install, never changed.
	// +kubebuilder:validation:MaxLength=150
	Owner string `json:"owner,omitempty"`
	// CopyOf makes the app a copy of another app, restored from one of its
	// backups at an address of its own (E-318): the original's data and
	// generated secrets, read-only access to its backups, none of its own,
	// and no way out of its namespace. Set at install, never changed; only
	// the API's copy sets it.
	CopyOf *CopyOf `json:"copyOf,omitempty"`
	// Assistant makes a personal app its owner's own assistant (E-503): a
	// copy of the catalog's assistant, one per person. Unlike other
	// personal apps it is backed up, never expires, updates with the
	// catalog, gets a mailbox that talks to its owner alone and reaches the
	// cell's tools as its owner. Set at install, never removed; only the
	// API's switch sets it.
	Assistant *AssistantSettings `json:"assistant,omitempty"`
	Title     string             `json:"title,omitempty"`
	// UsedFor is the short word people use for what the app is for, such
	// as Passwords or Files (E-562): the console shows it beside the
	// product's name. The catalog's manifests set it; an admin names their
	// own app's.
	// +kubebuilder:validation:MaxLength=40
	UsedFor string `json:"usedFor,omitempty"`
	// Words are what the app is for in other languages, by language tag,
	// such as de (E-1135): whoever reads one of them gets these words, and
	// finds the app by them. A person who names what the app is for says it
	// for every language, so their word drops these.
	// +kubebuilder:validation:MaxProperties=16
	Words map[string]Words `json:"words,omitempty"`
	// Guests is what someone from outside sees in the app and may do there
	// once they were let in, in one sentence about them such as "Sees every
	// project and changes nothing." (E-1163). Whoever lets them in reads it
	// before they do.
	// +kubebuilder:validation:MaxLength=200
	Guests string `json:"guests,omitempty"`
	// Sealed says that what a person keeps only for themselves in the app is
	// locked with a key only they have, as in a password vault: once they
	// are gone nobody opens it, the app's admins and the platform included.
	// Whoever sees someone off reads it in time (E-627).
	Sealed bool `json:"sealed,omitempty"`
	// Version of the app; templates see it as {{ .app.version }}.
	// +kubebuilder:validation:MinLength=1
	Version string `json:"version"`
	// Digests maps a version to the sha256 digest of its multi-arch image
	// index. Only the entry of the current version is used: an image gets
	// "@<digest>" appended, templates see it as {{ .app.digest }} (empty
	// without an entry). A version change without a new entry runs by tag.
	// +kubebuilder:validation:MaxProperties=16
	Digests map[string]Digest `json:"digests,omitempty"`
	Source  Source            `json:"source"`
	Needs   Needs             `json:"needs,omitempty"`
	Access  Access            `json:"access"`
	Health  Health            `json:"health,omitempty"`
	Backup  BackupPolicy      `json:"backup,omitempty"`
	// MCP is the app's MCP endpoint, if it has one. The cell's gateway
	// offers its tools to the accounts that may use the app.
	MCP *MCP `json:"mcp,omitempty"`
	// ContextCheck is where the app answers which of its documents marked
	// check a person may read (E-241), for an app that cannot say who reads
	// them when it writes them to the context index.
	ContextCheck *ContextCheck `json:"contextCheck,omitempty"`
	// Connector brings the content of an app that knows nothing of the
	// cell's knowledge into it (E-479).
	Connector *Connector `json:"connector,omitempty"`
	// Architectures are the CPU architectures the app's images run on; its
	// pods run only on machines of one of them. Empty: every architecture.
	// +kubebuilder:validation:MaxItems=2
	// +listType=set
	Architectures []Architecture `json:"architectures,omitempty"`
	// SafeConfig names the settings an agent may change without a person
	// (E-237): ones that cannot open the app to more people, run code or
	// reach outside the cell. A change of the list itself waits for one.
	SafeConfig SafeConfig `json:"safeConfig,omitempty"`
	// SecondCopy keeps a second copy of each of the app's volumes, its
	// database's included, on another machine (E-244): it moves off a
	// machine that dies without data loss, for double the disk and writes.
	// Unset, the platform keeps one by itself where two machines may run the
	// app and a disk has room (E-1673); false keeps none.
	SecondCopy *bool `json:"secondCopy,omitempty"`
	// AutoUpdate lets the operator update the app to the catalog's version
	// of its image in the cell's update window (E-380). The catalog's
	// manifests set it; turning it off holds the app at its version.
	AutoUpdate bool `json:"autoUpdate,omitempty"`
	// TraceModels shows what the app asks its AI models and what they answer
	// in the apps that take traces (needs.traces, E-777): whoever opens those
	// reads it. Only its calls through the cell's model gateway; off until an
	// admin wants it.
	TraceModels bool `json:"traceModels,omitempty"`
	// Knowledge has the platform read what the app holds into the cell's
	// knowledge, whatever app it is (E-920). Whoever may open the app then
	// finds everything in it, so the catalog turns it on only where shared
	// says what is private (E-1672); of the others a person says so.
	Knowledge *Knowledge `json:"knowledge,omitempty"`
	// Paused stops the app on purpose until an admin starts it again
	// (E-569): nothing of it runs, its data and settings stay. A pause is
	// a change, backed up first; nothing is backed up while it lasts.
	Paused bool `json:"paused,omitempty"`
	// Placement says where the app may run, in the admin's words (E-350).
	Placement Placement `json:"placement,omitempty"`
	// Downloads are the vendor's apps people install on their computer or
	// phone to use this app, each with where to get it (E-358). The app's
	// page shows them with the address to type in; the server stays here.
	// +kubebuilder:validation:MaxItems=8
	Downloads []Download `json:"downloads,omitempty"`
	// FirstSignIn is how the app's first admin gets in (E-420), as the
	// app's docs say: the platform takes it over and shows it to admins.
	FirstSignIn *FirstSignIn `json:"firstSignIn,omitempty"`
	// CommandRules let commands an agent found out run by themselves in the
	// app (E-531): an admin adds one when approving such a command, never
	// a manifest.
	// +kubebuilder:validation:MaxItems=32
	CommandRules []CommandRule `json:"commandRules,omitempty"`
	// Rules say who reaches the app and where it connects, beyond its reach
	// and what it needs (E-545): a deny wins, the allow rules of the most
	// specific target are its whole list, the rest is as before. Set with
	// setReachRules, which checks them before anything is recorded.
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=32
	Rules []Rule `json:"rules,omitempty"`
	// Provisioning makes the app know the cell's people before they first
	// sign in (E-428): the platform creates, changes, locks and deletes
	// them in the app. Needs auth oidc.
	Provisioning *Provisioning `json:"provisioning,omitempty"`
}

// Provisioning is how the platform keeps the app's people (E-428).
type Provisioning struct {
	// SCIM pushes the people who may use the app to its SCIM 2.0 Users
	// endpoint (RFC 7644): externalId is the identity's subject (the sub
	// of their tokens), userName and emails their address, name and
	// displayName their name, active false while they are locked or may
	// not use the app; a person removed from the identity is deleted.
	SCIM SCIMProvisioning `json:"scim"`
}

type SCIMProvisioning struct {
	// Path of the SCIM base on access.port, without /Users.
	// +kubebuilder:validation:MaxLength=200
	// +kubebuilder:validation:Pattern=`^/[^\s#@?*]*$`
	Path string `json:"path"`
	// Secret names the generated secret of needs.secrets (key password)
	// the platform sends as Authorization: Bearer; the manifest gives it
	// to the app through env or values.
	// +kubebuilder:validation:Pattern=`^[a-z][a-z0-9]{0,39}$`
	Secret string `json:"secret"`
}

// FirstSignIn is how an app hands over its first admin login (E-420). The
// packer or the catalog writes it from the app's docs: the platform adapts
// to the app, the app never changes for it.
// +kubebuilder:validation:XValidation:rule="!(has(self.way) && self.way in ['password', 'command']) || has(self.secret)",message="ways password and command name the generated secret (needs.secrets) that holds the password"
// +kubebuilder:validation:XValidation:rule="(has(self.way) && self.way == 'file') == has(self.path)",message="way file, and only it, names the path of the file"
// +kubebuilder:validation:XValidation:rule="(has(self.way) && self.way == 'command') == has(self.command)",message="way command, and only it, names the command"
// +kubebuilder:validation:XValidation:rule="(has(self.way) && self.way == 'default') == has(self.password)",message="way default, and only it, names the app's default password; a generated one comes from secret"
// +kubebuilder:validation:XValidation:rule="!has(self.reset) || has(self.login)",message="reset sets the password of login: name it"
type FirstSignIn struct {
	// Way the app hands over its first admin login. cell: people sign in
	// with their cell account and its admins come from the cell (cell-admins
	// get its admin role), or it has none. password: the platform's
	// generated password (secret) with login, given to the app through env
	// or values. log: it prints a token or password when it starts. file:
	// it writes one to a file in its container (path). secret: its chart
	// writes one into a Kubernetes Secret. command: a command makes the
	// admin once the app first runs (command, with the password of secret
	// wired in by the manifest). wizard: the first person who opens it
	// becomes its admin. default: it comes with a well-known login and
	// password. Empty: not known, taken as wizard.
	// +kubebuilder:validation:Enum=cell;password;log;file;secret;command;wizard;default
	Way string `json:"way,omitempty"`
	// Login is the first admin's login as the app knows it, shown with the
	// password. May use {{ .firstSignIn.login }} and {{ .firstSignIn.email }}.
	// +kubebuilder:validation:MaxLength=200
	Login string `json:"login,omitempty"`
	// Secret names the generated secret of needs.secrets that holds the
	// password (ways password and command).
	// +kubebuilder:validation:Pattern=`^[a-z][a-z0-9]{0,39}$`
	Secret string `json:"secret,omitempty"`
	// Password is the app's well-known default password (way default).
	// +kubebuilder:validation:MaxLength=200
	Password string `json:"password,omitempty"`
	// Container holds the file or runs the command; default: the app's
	// own container (app).
	// +kubebuilder:validation:MaxLength=63
	Container string `json:"container,omitempty"`
	// Path of the file the app writes its first password to (way file).
	// +kubebuilder:validation:MaxLength=1024
	// +kubebuilder:validation:Pattern=`^/`
	Path string `json:"path,omitempty"`
	// Command makes the first admin (way command): run once, without a
	// shell unless it starts one, after the app first passed its health
	// check. It finds the password where the manifest's env put it.
	// +kubebuilder:validation:MaxItems=32
	Command []string `json:"command,omitempty"`
	// Reset gives login a new password, for any way (E-635): the platform
	// makes the password and hands it to the command as one line on its
	// standard input, never as an argument, which logs keep. Run each time an
	// admin asks for one, in container, without a shell unless it starts
	// one; a program that runs as another user starts through runuser or su.
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=32
	Reset []string `json:"reset,omitempty"`
	// Pending keeps the app to the cell's admins until an admin marks its
	// setup done, which takes it away. The platform sets it when it
	// installs a company app whose first admin a visitor could claim
	// (ways wizard and default, or none given).
	Pending bool `json:"pending,omitempty"`
}

// Download is one app of the vendor's for people's devices.
type Download struct {
	// Name as the store shows it.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=60
	Name string `json:"name"`
	// Platform it runs on: desktop (Windows, macOS, Linux), ios (iPhone and
	// iPad) or android.
	// +kubebuilder:validation:Enum=desktop;ios;android
	Platform string `json:"platform"`
	// URL of the vendor's download page or store entry; https only.
	// +kubebuilder:validation:MaxLength=300
	// +kubebuilder:validation:Pattern=`^https://[^\s/]+(/\S*)?$`
	URL string `json:"url"`
}

// Placement is where an app may run: in one site, and for sensitive data
// only on trusted machines (E-350). Empty: on any machine.
type Placement struct {
	// Site the app and its data stay in; a machine's site is set by an
	// admin. Empty: any site.
	// +kubebuilder:validation:MaxLength=63
	// +kubebuilder:validation:Pattern=`^([A-Za-z0-9][-A-Za-z0-9_.]*)?[A-Za-z0-9]$`
	Site string `json:"site,omitempty"`
	// Sensitive keeps the app on trusted machines, where personal apps
	// (E-189), the apps people try out, never run.
	Sensitive bool `json:"sensitive,omitempty"`
}

// AssistantSettings are what a person set for their assistant (E-506).
type AssistantSettings struct {
	// Paused stops it: no copy runs, its memory stays.
	Paused bool `json:"paused,omitempty"`
	// Limit is what it may spend on the AI models a month, in the budget's
	// currency, at most what an admin allows; empty is the admin's.
	// +kubebuilder:validation:Pattern=`^[0-9]{1,6}(\.[0-9]{1,2})?$`
	Limit string `json:"limit,omitempty"`
	// QuietFrom and QuietTo are the hours it starts nothing on its own, in
	// the cell's time zone, such as 20:00 and 07:00; its morning brief
	// comes at QuietTo. Empty is the admin's.
	// +kubebuilder:validation:Pattern=`^([01][0-9]|2[0-3]):[0-5][0-9]$`
	QuietFrom string `json:"quietFrom,omitempty"`
	// +kubebuilder:validation:Pattern=`^([01][0-9]|2[0-3]):[0-5][0-9]$`
	QuietTo string `json:"quietTo,omitempty"`
}

// UsesMail tells whether the app needs the cell's own mail server: to send,
// to reach people's mailboxes, or as an assistant with an address (E-797).
// One that also runs without people's mailboxes needs none for them: the
// server runs once somebody has a mailbox (E-987).
func (s *AppSpec) UsesMail() bool { return s.Needs.Mail || s.mustReachMailboxes() || s.IsAssistant() }

func (s *AppSpec) mustReachMailboxes() bool {
	return s.Needs.Mailboxes && !s.Needs.IsOptional("mailboxes")
}

// MustHaveMail tells whether the app cannot do without the cell's own mail
// server: one whose mail is optional runs without it, and sends once there
// is one (E-444).
func (s *AppSpec) MustHaveMail() bool {
	return s.UsesMail() && (s.mustReachMailboxes() || s.IsAssistant() || !s.Needs.IsOptional("mail"))
}

// IsAssistant tells whether the app is a person's own assistant (E-503).
func (s *AppSpec) IsAssistant() bool { return s.Owner != "" && s.Assistant != nil }

// Called is what an admin knows the app by: its title, and beside the name of
// a person's assistant whose it is. Each of them may be called the same, and an
// alert about "Mika" was read as one about the reader's own (E-1668).
func (a *App) Called() string {
	title := cmp.Or(a.Spec.Title, a.Name)
	if a.Spec.IsAssistant() {
		title += " (" + a.Spec.Owner + ")"
	}
	return title
}

// OwnTrial tells whether the app is a person's own app other than their
// assistant: its data is a trial's, with no backups, and it expires
// (E-189, E-192).
func (s *AppSpec) OwnTrial() bool { return s.Owner != "" && s.Assistant == nil }

// AssistantPaused tells whether the app is an assistant its owner
// stopped (E-506).
func (s *AppSpec) AssistantPaused() bool { return s.IsAssistant() && s.Assistant.Paused }

// Words are what an app is for, in one language.
type Words struct {
	// UsedFor is AppSpec.UsedFor in it.
	// +kubebuilder:validation:MaxLength=40
	UsedFor string `json:"usedFor,omitempty"`
	// Description is the catalog's sentence on what the app does
	// (AnnotationDescription) in it.
	// +kubebuilder:validation:MaxLength=300
	Description string `json:"description,omitempty"`
	// Guests is AppSpec.Guests in it.
	// +kubebuilder:validation:MaxLength=200
	Guests string `json:"guests,omitempty"`
	// Credentials are the words of needs.credentials in it, by their name.
	// +kubebuilder:validation:MaxProperties=20
	Credentials map[string]CredentialWords `json:"credentials,omitempty"`
}

// CredentialWords are what a credential says in one language.
type CredentialWords struct {
	// Description is Credential.Description in it.
	// +kubebuilder:validation:MaxLength=200
	Description string `json:"description,omitempty"`
	// Without is Credential.Without in it.
	// +kubebuilder:validation:MaxLength=100
	Without string `json:"without,omitempty"`
}

// CopyOf names the original of a copy and the backup it came from.
type CopyOf struct {
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`
	App string `json:"app"`
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	Backup string `json:"backup"`
	// Trial says an agent made the copy to try a change on (E-460): it
	// removes it by itself. One a person made is theirs to remove.
	Trial bool `json:"trial,omitempty"`
}

// SafeConfig names settings of an image app (source.image).
type SafeConfig struct {
	// Env names variables of the app's container.
	// +kubebuilder:validation:MaxItems=64
	// +listType=set
	Env []string `json:"env,omitempty"`
	// Files names paths of its files.
	// +kubebuilder:validation:MaxItems=32
	// +listType=set
	Files []string `json:"files,omitempty"`
}

// Architecture is a CPU architecture as Kubernetes names it.
// +kubebuilder:validation:Enum=amd64;arm64
type Architecture string

// MCP names an endpoint on the app's port that speaks the Model Context
// Protocol over streamable HTTP.
type MCP struct {
	// Path of the endpoint, e.g. /mcp.
	// +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._~/-]*$`
	Path string `json:"path"`
	// Waiting names the tool that lists what waits for the person who asks,
	// as JSCalendar tasks (RFC 8984, E-1131). It takes no arguments and only
	// reads: the platform calls it as each of the app's people and shows
	// them in one place what waits in all their apps.
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9_.-]{1,128}$`
	Waiting string `json:"waiting,omitempty"`
	// Search names the tools that find things in the app by words, such as
	// its customers and its invoices (E-1215). Each takes the words as its
	// only required argument (query, q, text, words or search) and only
	// reads: the platform asks them as the person who searches, all apps at
	// once. Without any, a tool called search is one.
	// +kubebuilder:validation:MaxItems=4
	// +kubebuilder:validation:items:Pattern=`^[A-Za-z0-9_.-]{1,128}$`
	// +listType=set
	Search []string `json:"search,omitempty"`
}

// Traces is where an app takes OpenTelemetry traces: OTLP over HTTP with
// binary Protobuf, as every receiver of the standard does.
type Traces struct {
	// Path on access.port that takes the traces by POST, such as
	// /v1/traces.
	// +kubebuilder:validation:MaxLength=200
	// +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._~/-]*$`
	Path string `json:"path"`
	// User makes the key come as Authorization: Basic with this name;
	// without it, it comes as Bearer.
	// +kubebuilder:validation:MaxLength=60
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9_.-]*$`
	User string `json:"user,omitempty"`
	// Prefix the app's keys start with: the key is the prefix and 48
	// random hex digits.
	// +kubebuilder:validation:MaxLength=20
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9_.-]*$`
	Prefix string `json:"prefix,omitempty"`
}

// ContextCheck names an endpoint of the app's service. The API posts
// {"user": "<username>", "id": "<sub of their tokens>", "groups": [...],
// "ids": [...]} with the app's context key as
// Authorization: Bearer and reads {"ids": [...]}, those the person may
// read. A connector container next to the app can answer on a port of its
// own.
type ContextCheck struct {
	// +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._~/-]*$`
	Path string `json:"path"`
	// Port of the service; default: access.port. An image app's service
	// gets it.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	Port int32 `json:"port,omitempty"`
}

// Connector reads the app with its own API and writes what it finds to the
// context index with the app's key (E-479). The platform runs it beside the
// app, in a pod of its own, and asks it what a person may read.
type Connector struct {
	// Name is the reading part, one of the platform's (internal/connector).
	// +kubebuilder:validation:Enum=bookstack
	Name string `json:"name"`
	// Secret names the generated secret of needs.secrets (key password)
	// the connector signs in to the app with; the manifest gives it to the
	// app through env or values.
	// +kubebuilder:validation:Pattern=`^[a-z][a-z0-9]{0,39}$`
	Secret string `json:"secret"`
	// Off keeps the app's content out of Knowledge: the connector stops and
	// what it wrote goes.
	Off bool `json:"off,omitempty"`
}

// Knowledge is how the platform reads the app's data for the cell's
// knowledge (E-920): its own database, the SQLite files and documents on its
// volumes and its bucket, read only.
type Knowledge struct {
	// Read turns it on; off, what was read goes.
	Read bool `json:"read,omitempty"`
	// LeaveOut are places of the app's data that stay out, as the platform
	// names them: a table (salaries), the files of a volume (files:data) or
	// a folder of them (files:data/hr).
	// +kubebuilder:validation:MaxItems=200
	// +kubebuilder:validation:items:MinLength=1
	// +kubebuilder:validation:items:MaxLength=300
	// +listType=set
	LeaveOut []string `json:"leaveOut,omitempty"`
	// Shared says what everyone who opens the app sees in it (E-1194), for
	// an app in which people also keep things to themselves: with it nothing
	// else is read. Of a table not named here only the rows that belong to
	// shared ones are, as a comment belongs to its document.
	// +kubebuilder:validation:MaxItems=50
	// +listType=map
	// +listMapKey=table
	Shared []SharedData `json:"shared,omitempty"`
}

// SharedData are the rows of one table that everyone in the app sees.
type SharedData struct {
	// Table is the table, as the platform names it: documents, or
	// data/app.db|documents in an SQLite file on the volume data.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=300
	Table string `json:"table"`
	// Where is the condition they meet, in the SQL of the app's database. A
	// row it says nothing of (null) is not shared.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=2000
	Where string `json:"where"`
	// Alone is for a table of labels: a shared row with a label that is not
	// shared stays readable, only without that label.
	Alone bool `json:"alone,omitempty"`
	// Files are the files the rows name: of all the app's files only those
	// are read.
	// +kubebuilder:validation:MaxItems=10
	Files []SharedFiles `json:"files,omitempty"`
}

// SharedFiles are files that rows of a table name.
type SharedFiles struct {
	// In is where the names start: a volume (files:media), a folder of one
	// (files:media/originals), the bucket (bucket) or a folder of it.
	// +kubebuilder:validation:Pattern=`^(files:|bucket)[^\x00]*$`
	// +kubebuilder:validation:MaxLength=300
	In string `json:"in"`
	// Column holds the name.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=200
	Column string `json:"column"`
}

// Reads tells whether the platform reads the app's data for the cell's
// knowledge now: a person turned it on, and the app is a company app that
// neither brings its content itself nor is cut off, paused or on its way out.
func (a *App) Reads() bool {
	k := a.Spec.Knowledge
	return k != nil && k.Read && a.Readable() && !a.CutOff() && !a.Spec.Paused && a.DeletionTimestamp == nil
}

// Readable tells whether the platform could read the app's data for the
// cell's knowledge (E-920): a company app that keeps some in the cell and
// does not bring it by itself. A database on its own (E-372) is not: who
// may open an app finds what is in it, and nobody opens a database.
func (a *App) Readable() bool {
	n := a.Spec.Needs
	return a.Spec.Owner == "" && a.Spec.CopyOf == nil && !a.Block() && !n.Context &&
		(n.Database != nil || len(n.Volumes) > 0 || n.Bucket || a.Spec.Source.Helm != nil)
}

// KeepsCopy tells whether the app's data has a second copy on another
// machine (E-244), and whether that is the platform's own doing, which
// starts only where there is room (E-1673). A person's own app and a copy keep
// one. A person who dropped it before the platform did it by itself has
// nothing in the spec, only among what they chose.
func (a *App) KeepsCopy() (on, byItself bool) {
	switch {
	case a.Spec.Owner != "" || a.Spec.CopyOf != nil:
		return false, false
	case a.Spec.SecondCopy != nil:
		return *a.Spec.SecondCopy, false
	case slices.Contains(a.Chosen(), "secondCopy"):
		return false, false
	}
	return true, true
}

// Connected tells whether a connector brings the app's content into the
// context index: a copy's and a cut off app's stays out.
func (a *App) Connected() bool {
	if a.Reads() {
		return true
	}
	c := a.Spec.Connector
	return c != nil && !c.Off && a.Spec.CopyOf == nil && !a.CutOff()
}

// WritesContext tells whether the app, or its connector, may write to the
// context index.
func (a *App) WritesContext() bool {
	if k := a.Spec.Knowledge; k != nil && k.Read && a.Readable() {
		// A pause or a cut keeps what was read, as it does for any app.
		return a.DeletionTimestamp == nil
	}
	return a.Spec.Needs.Context && a.DeletionTimestamp == nil && (a.Spec.Connector == nil || !a.Spec.Connector.Off)
}

// RestoreTest is a restore of the app's newest backup as a copy that the
// operator checked and removed again (E-275).
type RestoreTest struct {
	At     metav1.Time `json:"at"`
	Backup string      `json:"backup"`
	// Passed: the copy came up healthy.
	Passed  bool   `json:"passed"`
	Message string `json:"message,omitempty" said:"platform"`
}

// RestoreTestHeld is a restore test that could not run: what stood in its
// way says nothing about the backup (E-476).
type RestoreTestHeld struct {
	At      metav1.Time `json:"at"`
	Message string      `json:"message" said:"platform"`
}

// Archive is a WAL archive of an app's database in the backup target.
type Archive struct {
	Name  string      `json:"name"`
	Since metav1.Time `json:"since"`
	// Paused is when the database stopped writing to it to keep running: the
	// changes the backup target did not take filled its volume (E-1050). It
	// goes on in a new archive.
	Paused *metav1.Time `json:"paused,omitempty"`
}

// BackupPolicy says how often the platform backs the app up outside the
// cell. Apps without database and volumes are skipped. Backups are kept
// as long as the cell's retention says (30 days and the 3 newest unless
// set, E-174, E-268), or longer if the app says so.
type BackupPolicy struct {
	// +kubebuilder:validation:Enum=none;hourly;daily;weekly
	// +kubebuilder:default=daily
	Schedule string `json:"schedule,omitempty"`
	// KeepDays keeps the app's backups this many days where that is longer
	// than the cell's retention.
	// +kubebuilder:validation:Minimum=7
	// +kubebuilder:validation:Maximum=365
	KeepDays int32 `json:"keepDays,omitempty"`
	// KeepCopies keeps this many of the app's newest completed backups
	// however old, where that is more than the cell's number.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=100
	KeepCopies int32 `json:"keepCopies,omitempty"`
	// Hooks run commands in the app's own containers before and after
	// each backup (E-402): the app's export, its maintenance mode. A
	// restore that starts the app runs the after hooks again, as the data
	// comes back as the before hooks left it. A hook may run twice.
	// +kubebuilder:validation:MaxItems=8
	// +listType=map
	// +listMapKey=name
	Hooks []BackupHook `json:"hooks,omitempty"`
}

// BackupHook is a command the platform runs in a running pod of the app
// around a backup (E-402), without a shell unless the command starts one.
type BackupHook struct {
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]*[a-z0-9])?$`
	// +kubebuilder:validation:MaxLength=40
	Name string `json:"name"`
	// When: before the backup, or after it, also after one that failed
	// and after a restore.
	// +kubebuilder:validation:Enum=before;after
	When string `json:"when"`
	// Container is the name of the app's container to run in.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=63
	Container string `json:"container"`
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=32
	Command []string `json:"command"`
	// OnError: fail the backup (default), or continue and keep the error
	// on it.
	// +kubebuilder:validation:Enum=fail;continue
	// +kubebuilder:default=fail
	OnError string `json:"onError,omitempty"`
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=300
	// +kubebuilder:default=60
	TimeoutSeconds int32 `json:"timeoutSeconds,omitempty"`
}

// Effects of a command in an app (E-531, E-95).
const (
	EffectRead   = "read"
	EffectAdd    = "add"
	EffectChange = "change"
	EffectDelete = "delete"
)

// CommandRule lets commands like one an admin approved run by themselves
// in the app (E-531): word for word the command the admin approved, but
// for the words the admin opened, in the same container as the same user.
// Effect is what the admin approved it as: one that reads or adds makes no
// backup. A rule for a call inside the app (E-608) holds the call instead
// of a command, with the places the admin opened.
// +kubebuilder:validation:XValidation:rule="has(self.call) != (has(self.argv) && size(self.argv) > 0)",message="a rule is for a command (argv) or a call, one of them"
// +kubebuilder:validation:XValidation:rule="has(self.call) || !has(self.places)",message="places are a call's"
// +kubebuilder:validation:XValidation:rule="!has(self.call) || self.effect == 'change' && !has(self.open) && !has(self.container) && !has(self.user)",message="a call's rule changes, at the places it opens"
type CommandRule struct {
	// Argv is the command the admin approved.
	// +kubebuilder:validation:MaxItems=32
	// +kubebuilder:validation:items:MaxLength=1000
	// +optional
	Argv []string `json:"argv,omitempty"`
	// Open are the positions in argv, from 1 (never the program), that may
	// take any plain value; every other word stays as approved.
	// +kubebuilder:validation:MaxItems=31
	// +kubebuilder:validation:items:Minimum=1
	// +kubebuilder:validation:items:Maximum=31
	// +optional
	Open []int32 `json:"open,omitempty"`
	// +kubebuilder:validation:MaxLength=63
	Container string `json:"container,omitempty"`
	// +kubebuilder:validation:MaxLength=32
	User string `json:"user,omitempty"`
	// Call is a call inside the app, of its own API or one of its MCP
	// tools, that an admin approved (E-608), in place of a command.
	// +optional
	Call *AppCall `json:"call,omitempty"`
	// Places are the places of Call that may take any plain value: a
	// segment of its path (path/4), a value of its query (query/page), a
	// field of its body or of a tool's arguments (body/title,
	// arguments/id); every other part stays as approved.
	// +kubebuilder:validation:MaxItems=32
	// +kubebuilder:validation:items:MaxLength=300
	// +optional
	Places []string `json:"places,omitempty"`
	// +kubebuilder:validation:Enum=read;add;change;delete
	Effect string `json:"effect"`
}

// plainValue is a value an open word of a rule may take: no option, no
// path.
var plainValue = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._@:+=,-]{0,199}$`)

// Matches tells whether argv run in container as user is a command like
// the rule's: each word as approved, an open one any plain value.
func (r CommandRule) Matches(argv []string, container, user string) bool {
	if r.Call != nil || len(argv) != len(r.Argv) || cmp.Or(container, "app") != cmp.Or(r.Container, "app") || user != r.User {
		return false
	}
	for i, w := range argv {
		if slices.Contains(r.Open, int32(i)) && !plainValue.MatchString(w) || !slices.Contains(r.Open, int32(i)) && w != r.Argv[i] {
			return false
		}
	}
	return true
}

// Like is the rule as a person reads it: the approved command with <any>
// for each open word.
func (r CommandRule) Like() string {
	if r.Call != nil {
		return r.Call.like(r.Places)
	}
	words := make([]string, len(r.Argv))
	for i, w := range r.Argv {
		words[i] = ArgvText([]string{w})
		if slices.Contains(r.Open, int32(i)) {
			words[i] = "<any>"
		}
	}
	return strings.Join(words, " ")
}

// CommandRule is the app's rule a command found out runs by, if any.
func (s *AppSpec) CommandRule(c *ChangeCommand) (CommandRule, bool) {
	if c == nil || len(c.Argv) == 0 {
		return CommandRule{}, false
	}
	i := slices.IndexFunc(s.CommandRules, func(r CommandRule) bool { return r.Matches(c.Argv, c.Container, c.User) })
	if i < 0 {
		return CommandRule{}, false
	}
	return s.CommandRules[i], true
}

// AddsCommandRules tells whether after lets commands run by themselves that
// before does not: only an admin gives that (E-531).
func AddsCommandRules(before, after *AppSpec) bool {
	return slices.ContainsFunc(after.CommandRules, func(r CommandRule) bool {
		return !slices.ContainsFunc(before.CommandRules, func(b CommandRule) bool { return reflect.DeepEqual(b, r) })
	})
}

// SetsReset tells whether after gives an admin's new password to another
// command than before (E-635): only an admin gives that.
func SetsReset(before, after *AppSpec) bool {
	var b FirstSignIn
	if before.FirstSignIn != nil {
		b = *before.FirstSignIn
	}
	a := after.FirstSignIn
	return a != nil && len(a.Reset) > 0 && (!slices.Equal(a.Reset, b.Reset) || a.Container != b.Container)
}

// Source says where the app comes from. Strings in it may contain
// placeholders such as {{ .database.host }} (Go templates, see docs).
// +kubebuilder:validation:XValidation:rule="!(has(self.helm) && has(self.image))",message="set one of helm or image, or neither for a database of the cell on its own"
// +kubebuilder:validation:XValidation:rule="has(self.image) == has(oldSelf.image)",message="an app and a database of the cell on its own do not turn into each other; remove and reinstall"
// +kubebuilder:validation:XValidation:rule="has(self.helm) == has(oldSelf.helm)",message="switching between helm and image is not supported; remove and reinstall the app"
type Source struct {
	Helm  *HelmSource  `json:"helm,omitempty"`
	Image *ImageSource `json:"image,omitempty"`
}

// Digest is a sha256 digest of an image index.
// +kubebuilder:validation:Pattern=`^sha256:[0-9a-f]{64}$`
type Digest string

type HelmSource struct {
	// Repo is an HTTP chart repository or an OCI registry path (oci://...).
	// +kubebuilder:validation:Pattern=`^(https://|oci://)`
	Repo  string `json:"repo"`
	Chart string `json:"chart"`
	// +kubebuilder:validation:MinLength=1
	Version string `json:"version"`
	// +kubebuilder:pruning:PreserveUnknownFields
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:Type=object
	Values *apiextensionsv1.JSON `json:"values,omitempty"`
}

type ImageSource struct {
	Repository string `json:"repository"`
	// Tag defaults to the app version.
	Tag     string          `json:"tag,omitempty"`
	Command []string        `json:"command,omitempty"`
	Args    []string        `json:"args,omitempty"`
	Env     []corev1.EnvVar `json:"env,omitempty"`
	// Files are mounted read-only into every container.
	Files []File `json:"files,omitempty"`
	// Resources of the app's container: requests the scheduler reserves,
	// limits the machine enforces.
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`
	// Probes of the app's container (E-382).
	Probes *Probes `json:"probes,omitempty"`
	// Containers run next to the app's container in its pod (workers,
	// sidecars): they start, stop, restart and restore with it, and reach
	// each other and the app at localhost, also under their names.
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=8
	Containers []Container `json:"containers,omitempty"`
}

// Container is a further container of an image app.
// +kubebuilder:validation:XValidation:rule="!(self.name in ['app', 'localhost-bridge'])",message="containers app and localhost-bridge belong to the platform"
// +kubebuilder:validation:XValidation:rule="!has(self.repository) || has(self.tag)",message="a container with its own repository needs a tag"
type Container struct {
	// Name, also a host name that resolves to the pod.
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]*[a-z0-9])?$`
	// +kubebuilder:validation:MaxLength=40
	Name string `json:"name"`
	// Repository of the image; default: the app's, with its tag and digest.
	Repository string `json:"repository,omitempty"`
	// Tag of the image, may end in @sha256:<digest>; default: the app's.
	Tag     string   `json:"tag,omitempty"`
	Command []string `json:"command,omitempty"`
	Args    []string `json:"args,omitempty"`
	// Env of the container. A container of the app's image (no repository)
	// gets the app's env first, so a worker shares the app's settings.
	Env []corev1.EnvVar `json:"env,omitempty"`
	// Mounts of the app's volumes (needs.volumes).
	// +kubebuilder:validation:MaxItems=16
	Mounts    []Mount                     `json:"mounts,omitempty"`
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`
	// Probes tell Kubernetes when the container has started, takes
	// requests and still works (E-382).
	Probes *Probes `json:"probes,omitempty"`
}

// Probes of a container (E-382): start holds the others back while a slow
// app starts, ready keeps requests away while it does not answer, live
// restarts it when it hangs. Without them Kubernetes takes a running
// container as all three.
type Probes struct {
	Start *Probe `json:"start,omitempty"`
	Ready *Probe `json:"ready,omitempty"`
	Live  *Probe `json:"live,omitempty"`
}

// Probe asks the container one way: an HTTP path, a TCP port, or a
// command run in it.
// +kubebuilder:validation:XValidation:rule="(has(self.path) ? 1 : 0) + (has(self.tcp) && self.tcp ? 1 : 0) + (has(self.command) && size(self.command) > 0 ? 1 : 0) == 1",message="a probe asks one way: path (HTTP), tcp or command"
type Probe struct {
	// Path the container answers below 400 over HTTP.
	// +kubebuilder:validation:Pattern=`^/`
	// +kubebuilder:validation:MaxLength=200
	Path string `json:"path,omitempty"`
	// TCP: the port accepts connections.
	TCP bool `json:"tcp,omitempty"`
	// Port the path or tcp asks; default: the app's port (access.port).
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	Port int32 `json:"port,omitempty"`
	// Command runs in the container; exit 0 passes.
	// +kubebuilder:validation:MaxItems=16
	Command []string `json:"command,omitempty"`
	// PeriodSeconds between two asks; default 10.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=300
	PeriodSeconds int32 `json:"periodSeconds,omitempty"`
	// TimeoutSeconds one ask may take; default 5.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=60
	TimeoutSeconds int32 `json:"timeoutSeconds,omitempty"`
	// FailureThreshold is how many failed asks in a row count; default 3.
	// A start probe gives the app FailureThreshold times PeriodSeconds.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=360
	FailureThreshold int32 `json:"failureThreshold,omitempty"`
}

type Mount struct {
	// Volume is the name of an entry of needs.volumes.
	// +kubebuilder:validation:MaxLength=63
	Volume string `json:"volume"`
	// +kubebuilder:validation:Pattern=`^/`
	Path string `json:"path"`
}

type File struct {
	// +kubebuilder:validation:Pattern=`^/`
	Path       string `json:"path"`
	Content    string `json:"content"`
	Executable bool   `json:"executable,omitempty"`
}

// Needs are shared services the platform provides.
// +kubebuilder:validation:XValidation:rule="!has(self.sharedDatabase) || !has(self.database)",message="an app has a database of its own or shares one, not both"
// +kubebuilder:validation:XValidation:rule="!(has(oldSelf.database) && has(self.sharedDatabase)) && !(has(oldSelf.sharedDatabase) && has(self.database))",message="an app does not switch between a database of its own and a shared one; remove and reinstall"
// +kubebuilder:validation:XValidation:rule="!has(self.bucketPublic) || !self.bucketPublic || (has(self.bucket) && self.bucket)",message="bucketPublic needs bucket"
// +kubebuilder:validation:XValidation:rule="!has(self.sharedMailboxes) || !self.sharedMailboxes || (has(self.mail) && self.mail)",message="sharedMailboxes needs mail: true, the login the app reads and answers them with"
// +kubebuilder:validation:XValidation:rule="!has(self.optional) || self.optional.all(o, o == 'mail' ? has(self.mail) && self.mail : o == 'mailboxes' ? has(self.mailboxes) && self.mailboxes : has(self.turn) && self.turn)",message="optional names a need the app declares: mail: true, mailboxes: true or turn: true"
type Needs struct {
	Database *Database `json:"database,omitempty"`
	// SharedDatabase names a database of the cell on its own (E-372), an
	// app without a workload, that this app uses with others: templates
	// see it as {{ .database.* }} like a database of the app's own. Its
	// data is backed up, restored and rolled back with that database, not
	// with this app.
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`
	SharedDatabase string `json:"sharedDatabase,omitempty"`
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=16
	Volumes []Volume `json:"volumes,omitempty"`
	// Secrets are generated once (key "password") and kept across reinstalls;
	// templates see their names as {{ .secrets.<name> }}. A name is
	// lowercase letters and digits: it names a Secret and a template key.
	// +kubebuilder:validation:MaxItems=16
	// +kubebuilder:validation:items:Pattern=`^[a-z][a-z0-9]{0,39}$`
	Secrets []string `json:"secrets,omitempty"`
	// Credentials are values only a person knows, such as another service's
	// key: entered write-only at the deploy that installs the app (E-199),
	// never generated and never shown to a model. An image app gets each as
	// an env variable of its name; templates see the Secret that holds them
	// as {{ .credentials.secretName }}, one key per name.
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=16
	Credentials []Credential `json:"credentials,omitempty"`
	// Models are the models the app asks the cell's model gateway for, with
	// one key of its own (E-81, E-230, E-447): each by a name of the app's,
	// which an admin points at another model without touching the app.
	// Templates see {{ .models.url }}, {{ .models.openaiUrl }},
	// {{ .models.secretName }} and {{ .models.names.<name> }}, the name to
	// send; any other name gets the first model.
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=8
	Models []AppModel `json:"models,omitempty"`
	// Speech gives the app the cell's speech model and voice through the
	// model gateway with its models key (E-447), OpenAI-compatible:
	// POST /v1/audio/transcriptions and POST /v1/audio/speech. Templates see
	// {{ .speech.url }}, {{ .speech.secretName }},
	// {{ .speech.transcriptionModel }} and {{ .speech.speechModel }}.
	Speech bool `json:"speech,omitempty"`
	// Cache gives the app a Valkey (Redis protocol) of its own; templates
	// see {{ .cache.host }}, {{ .cache.port }} and {{ .cache.secretName }}.
	Cache *Cache `json:"cache,omitempty"`
	// Computer gives the app a computer of its own beside it (E-1616), for
	// programs it runs for people and for an agent's browser and shell: the
	// app's image in a sandbox of its own, with a disk, the internet as far
	// as the app has it, and no way to anything in the cell. The app works
	// on it over SSH; templates see {{ .computer.host }}, {{ .computer.port }},
	// {{ .computer.user }}, {{ .computer.home }} and {{ .computer.secretName }}
	// (key "key", the private key that lets it in).
	Computer *Computer `json:"computer,omitempty"`
	// Context gives the app a key to write what it holds (documents,
	// tickets, people) to the cell's context index (E-239), where people
	// and agents find it; templates see {{ .context.url }} and
	// {{ .context.secretName }} (key "key"). The app's entries go when
	// this is unset or the app is removed.
	Context bool `json:"context,omitempty"`
	// Turn gives the app the cell's shared TURN server for calls (E-252),
	// instead of one of its own on UDP 3478; templates see {{ .turn.host }}
	// and {{ .turn.port }} (UDP and TCP), {{ .turn.tlsHost }} (TURN over
	// TLS on 443), {{ .turn.iceServers }} (a JSON list of RTCIceServer
	// without credentials) and {{ .turn.secretName }} (key "secret", the
	// server's shared secret for time-limited credentials, coturn's
	// use-auth-secret).
	Turn bool `json:"turn,omitempty"`
	// SFU gives the app a call server of its own (LiveKit, E-448) for calls
	// beyond what browsers carry among themselves: its signaling at
	// wss://sfu-<app>.<cell domain>, a TCP and a UDP media port on the
	// cell's address, the cell's TURN server for callers behind strict
	// networks, and room and participant events posted to the app.
	// Templates see {{ .sfu.url }} (the wss address browsers connect to),
	// {{ .sfu.apiUrl }} (the server API inside the cell),
	// {{ .sfu.secretName }} (keys "apiKey" and "apiSecret", which sign the
	// app's access tokens and reach only its own server), {{ .sfu.tcpPort }}
	// and {{ .sfu.udpPort }}. Company apps only: its ports open to the
	// internet.
	SFU *SFU `json:"sfu,omitempty"`
	// Certificate gives the app a certificate for its names, for TLS it
	// ends itself on its ports (E-442): its cell name and its live own
	// names. Templates read {{ .certificate.secretName }} (tls.crt and
	// tls.key) and {{ .certificate.version }}; an image app finds the files
	// at {{ .certificate.certFile }} and {{ .certificate.keyFile }}. Its pods
	// restart when the certificate is renewed or its names change.
	Certificate bool `json:"certificate,omitempty"`
	// Bucket gives the app an S3 bucket of its own in the cell's object
	// storage (E-300), with a key that reaches only that bucket; templates
	// see {{ .bucket.url }} (the S3 endpoint, path-style), {{ .bucket.host }},
	// {{ .bucket.port }}, {{ .bucket.name }}, {{ .bucket.region }} and
	// {{ .bucket.secretName }} (keys "accessKeyId" and "secretAccessKey").
	// Its objects are part of the app's backups and go with its data
	// (E-303).
	Bucket bool `json:"bucket,omitempty"`
	// BucketPublic also opens the bucket to browsers at
	// https://s3.<cell domain> (E-305): signed links only, for presigned
	// downloads and direct uploads from the app's own pages (CORS allows
	// its hosts). Templates see {{ .bucket.publicUrl }}. Company apps only:
	// an admin approves what opens to the internet.
	BucketPublic bool `json:"bucketPublic,omitempty"`
	// MalwareScan has the files people upload to the app checked for
	// malware by the cell's scanner (E-470): the app sends it each file and
	// refuses the ones it finds something in, which wait in the cell's
	// quarantine. Templates see {{ .malwareScan.host }}, {{ .malwareScan.icapPort }}
	// and {{ .malwareScan.icapUrl }} (ICAP, RFC 3507, any service name) and
	// {{ .malwareScan.clamdPort }} (clamd's protocol: PING, VERSION and
	// INSTREAM). The address answers at any time: while the cell does not
	// run the scanner, every file passes.
	MalwareScan bool `json:"malwareScan,omitempty"`
	// Mail gives the app a login of its own on the cell's mail server
	// (E-341), which sends only as <app>@<mail domain>, From: header
	// included: templates see {{ .mail.host }} and {{ .mail.port }} (plain
	// SMTP inside the cell, AUTH LOGIN), {{ .mail.from }} and
	// {{ .mail.username }} (the address) and {{ .mail.secretName }} (keys
	// "username" and "password"). The login goes with the app or when this
	// is unset. A personal app or a copy gets a login that sends nothing.
	Mail bool `json:"mail,omitempty"`
	// SharedMailboxes says that the app reads and answers mail by itself, at
	// night too, in the shared mailboxes an admin gives it (E-985), such as
	// contact@ for a help desk or invoices@ for the books. It signs in with
	// the login of Mail, which it needs: templates see {{ .mail.imapHost }}
	// and {{ .mail.imapPort }} (993, implicit TLS); each mailbox given to it
	// is at "Shared Folders/<address>/INBOX" (RFC 2342), and one it may
	// answer from is a sender it uses at {{ .mail.host }}. It is given none
	// by this alone. Company apps only.
	SharedMailboxes bool `json:"sharedMailboxes,omitempty"`
	// Optional names needs among mail, mailboxes and turn the app runs
	// without (E-444, E-987): while the cell cannot give one (no mail server of its own,
	// no address of its own for TURN) the app installs and runs anyway,
	// its templates see empty strings (secretName still names a Secret,
	// with empty keys) and status.without says what it goes without. Once
	// the cell gives it, the app gets it and restarts.
	// +kubebuilder:validation:MaxItems=3
	// +listType=set
	// +kubebuilder:validation:items:Enum=mail;turn;mailboxes
	Optional []string `json:"optional,omitempty"`
	// Mailboxes lets the app read and send mail in the mailboxes of the
	// people who sign in to it (E-446): it logs in to the cell's mail
	// server as the person, by SASL OAUTHBEARER (RFC 7628) or XOAUTH2 with
	// the person's access token from the app's own login client. Templates
	// see {{ .mailboxes.imapHost }} and {{ .mailboxes.imapPort }} (993),
	// {{ .mailboxes.smtpHost }} and {{ .mailboxes.smtpPort }} (465), both
	// implicit TLS, {{ .mailboxes.domain }} (the mail domain: a person's
	// address is <username>@<domain>) and {{ .mailboxes.scope }}, the
	// token's scope. Company apps that sign in by OIDC only; an admin
	// approves it.
	Mailboxes bool `json:"mailboxes,omitempty"`
	// Traces sends the app what the cell's agents did, as OpenTelemetry
	// traces (E-774): each finished answer with its model calls and tool
	// calls, for an app that shows and rates them. The operator makes the
	// key they come with and keeps it in the Secret {{ .traces.secretName }}
	// (key "key"); the manifest hands it to the app. Company apps only.
	Traces *Traces `json:"traces,omitempty"`
	// Outbound are the ports an app reaches on the internet besides 80
	// and 443 (E-381, E-386), such as an outside mail server's IMAP 993:
	// public addresses only. Port 0 is every port and protocol, ping
	// included, for a monitor that checks what people add. An entry with
	// an address reaches a device in the company's own network instead
	// (E-419). An admin approves them for a company app; a personal app's
	// owner decides, but port 25, port 0 and an address wait for an admin
	// (E-384).
	// +kubebuilder:validation:MaxItems=16
	// +listType=atomic
	Outbound []Outbound `json:"outbound,omitempty"`
	// Internet opens the internet to the app on ports 80 and 443 (E-491).
	// Unset: a company app reaches it, a person's own app does not; the
	// deploy of a new own app sets it (E-1670). One switch, as the network holds back addresses, not names. An own app
	// without it, and without outbound, finds no name outside the cell
	// either.
	// +optional
	Internet *bool `json:"internet,omitempty"`
	// Bandwidth is what the app sends out at most, in Mbit/s (E-541);
	// unset: the cell's default, 50. A compromised app that floods others
	// stays a small one.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10000
	// +optional
	Bandwidth int32 `json:"bandwidth,omitempty"`
}

// Outbound is a port the app reaches on the internet (E-381), or with an
// address on a device in the company's own network (E-419); port 0 is
// every port and protocol (E-386).
//
// +kubebuilder:validation:XValidation:rule="!has(self.address) || has(self.purpose)",message="purpose: name what the app reaches at the address, such as Office file server"
type Outbound struct {
	// +kubebuilder:validation:Minimum=0
	// +kubebuilder:validation:Maximum=65535
	Port int32 `json:"port"`
	// +kubebuilder:validation:Enum=TCP;UDP
	// +kubebuilder:default=TCP
	Protocol corev1.Protocol `json:"protocol,omitempty"`
	// Address is a device in the company's own network, such as a NAS at
	// 192.168.1.20, a range of them from its first address, such as
	// 192.168.1.0/24, the same in IPv6 on a cell that runs it (E-432), or
	// the device's full name in the network's DNS, such as nas.office.lan
	// (E-424). Office says what stays closed.
	// +kubebuilder:validation:MaxLength=253
	// +kubebuilder:validation:Pattern=`^[0-9a-f:.]+(/[0-9]{1,3})?$|^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`
	Address string `json:"address,omitempty"`
	// Purpose tells the person who approves what the app reaches there,
	// such as "IMAP of the company's mail provider"; with an address, the
	// device's name, such as "Office file server".
	// +kubebuilder:validation:MaxLength=200
	Purpose string `json:"purpose,omitempty"`
}

var (
	// The company's own networks: RFC 1918, and for IPv6 unique local and
	// global addresses, since IPv6 gives an office's devices addresses
	// from the internet's space (E-432).
	officeRanges = []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16"),
		netip.MustParsePrefix("fc00::/7"), netip.MustParsePrefix("2000::/3")}
	// CellRanges are the cell's own pod and service networks: k3s's
	// defaults, which the installer keeps, and their IPv6 twins, and the
	// machines' fixed IPv6 node addresses (deploy/node.sh, E-432, E-435).
	CellRanges = []netip.Prefix{netip.MustParsePrefix("10.42.0.0/16"), netip.MustParsePrefix("10.43.0.0/16"), netip.MustParsePrefix("fd42::/56"), netip.MustParsePrefix("fd43::/112"), NodeRange6}
	// NodeRange6 holds each machine's IPv6 node address, fd44:: and its
	// IPv4 node address, on its loopback: k3s needs one of each family,
	// and this one never changes when the machine's own IPv6 address
	// comes, goes or moves (E-435).
	NodeRange6 = netip.MustParsePrefix("fd44::/96")
	// GlobalRange6 is the internet's IPv6 space (2000::/3).
	GlobalRange6 = netip.MustParsePrefix("2000::/3")
)

// Addresses6Annotation on a Node lists the machine's own IPv6 addresses,
// space-separated, as its watchdog reads them every minute (E-435): the
// Node shows only its fixed node address.
const Addresses6Annotation = "cell.internal/addresses6"

// metadata6 hold the clouds' IPv6 addresses for a machine's keys: AWS's
// fd00:ec2::254, Google's fd20:ce::254.
var metadata6 = []netip.Prefix{netip.MustParsePrefix("fd00:ec2::/32"), netip.MustParsePrefix("fd20:ce::/32")}

// tunnels6 carry IPv4 inside IPv6 (Teredo, 6to4): no device's own address.
var tunnels6 = []netip.Prefix{netip.MustParsePrefix("2001::/32"), netip.MustParsePrefix("2002::/16")}

// MachineNet is the IPv6 network around a machine's address: a machine
// takes more addresses in it than the node shows (temporary ones), so no
// range opens it (E-432).
func MachineNet(m netip.Addr) netip.Prefix { return netip.PrefixFrom(m, 64).Masked() }

// SiteBits is the widest IPv6 range an app reaches as a company's devices:
// one site (E-432).
const SiteBits = 48

// Closed6 is what an app's rules to the internet leave out of its IPv6
// space (E-435): the tunnels, and the site around each machine, where the
// company's own devices have addresses from the internet's space too. A
// server there is reached over IPv4: the cell refuses the IPv6 attempt at
// once.
func (n Network) Closed6() []string {
	var out []string
	for _, p := range tunnels6 {
		out = append(out, p.String())
	}
	for _, m := range n.Machines {
		if GlobalRange6.Contains(m) && !slices.ContainsFunc(tunnels6, func(t netip.Prefix) bool { return t.Contains(m) }) {
			out = append(out, netip.PrefixFrom(m, SiteBits).Masked().String())
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// Inside is where an app open only in the company's network takes people
// from (E-528): always the cell's own networks, where its pods and the
// mesh's router are, through which every device in the mesh arrives. A
// cell in the company's own network (lan: its address is private) adds
// the private ranges, which hold the office's devices, and the IPv6
// network around each machine, where an office's devices with IPv6 sit
// beside it. A cell on a public address adds neither: a provider's private
// network and a rented server's IPv6 network may hold others' machines.
func (n Network) Inside(lan bool) []string {
	if !lan {
		var out []string
		for _, p := range CellRanges {
			out = append(out, p.String())
		}
		return out
	}
	out := []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"}
	for _, m := range n.Machines {
		if GlobalRange6.Contains(m) && !slices.ContainsFunc(tunnels6, func(t netip.Prefix) bool { return t.Contains(m) }) {
			out = append(out, MachineNet(m).String())
		}
	}
	return slices.Compact(out)
}

// Network is the cell's own: its machines' addresses, which no app reaches
// (E-419), and whether it runs IPv6 (E-432, E-435). No resource holds it.
// +kubebuilder:object:generate=false
type Network struct {
	Machines []netip.Addr
	// Dual: the cell's pods have IPv6 addresses, as every cell installed
	// without CELL_IPV6=0 (E-435).
	Dual bool
	// IPv6: Dual, every machine reported its own IPv6 addresses, and one
	// has one, so apps reach IPv6 devices and the internet over IPv6.
	// Until all reported, IPv6 stays closed: an unknown machine's site
	// would be open.
	IPv6 bool
}

// NetworkOf reads the cell's network from its nodes: Dual when a node has
// an IPv6 pod range, the machines' IPv6 addresses from what their
// watchdogs report.
func NetworkOf(nodes []corev1.Node) Network {
	var n Network
	reported := true
	for _, node := range nodes {
		for _, a := range node.Status.Addresses {
			if ip, err := netip.ParseAddr(a.Address); err == nil && (a.Type == corev1.NodeInternalIP || a.Type == corev1.NodeExternalIP) &&
				!slices.ContainsFunc(CellRanges, func(r netip.Prefix) bool { return r.Contains(ip.Unmap()) }) {
				n.Machines = append(n.Machines, ip.Unmap())
			}
		}
		_, ok := node.Annotations[Addresses6Annotation]
		reported = reported && ok
		n.Machines = append(n.Machines, MachineAddresses6(node)...)
		n.Dual = n.Dual || slices.ContainsFunc(node.Spec.PodCIDRs, func(c string) bool { return strings.Contains(c, ":") })
	}
	slices.SortFunc(n.Machines, func(a, b netip.Addr) int { return a.Compare(b) })
	n.Machines = slices.Compact(n.Machines)
	n.IPv6 = n.Dual && reported && slices.ContainsFunc(n.Machines, netip.Addr.Is6)
	return n
}

// MachineAddresses6 is a node's own IPv6 addresses (Addresses6Annotation,
// empty once it reported none), the internet's first: only addresses a
// device has, never the cell's.
func MachineAddresses6(node corev1.Node) []netip.Addr {
	var out []netip.Addr
	for _, f := range strings.Fields(node.Annotations[Addresses6Annotation]) {
		a, err := netip.ParseAddr(f)
		if err != nil || !a.Is6() || a.Is4In6() || a.Zone() != "" || !a.IsGlobalUnicast() ||
			slices.ContainsFunc(CellRanges, func(r netip.Prefix) bool { return r.Contains(a) }) || slices.Contains(out, a) {
			continue
		}
		out = append(out, a)
	}
	slices.SortStableFunc(out, func(a, b netip.Addr) int {
		switch ga, gb := GlobalRange6.Contains(a), GlobalRange6.Contains(b); {
		case ga && !gb:
			return -1
		case gb && !ga:
			return 1
		}
		return 0
	})
	return out
}

// Equal says whether n and m open and close the same addresses.
func (n Network) Equal(m Network) bool {
	return n.Dual == m.Dual && n.IPv6 == m.IPv6 && slices.Equal(n.Machines, m.Machines)
}

// deviceName is a device's full name, such as nas.office.lan: two labels
// or more, the last starting with a letter, so no address is one. A name
// without a dot would go through the cell's own search domains first.
var deviceName = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)

// IsName says whether o's address is a device's name, which the cell looks
// up in the network's DNS (E-424).
func (o Outbound) IsName() bool { return len(o.Address) <= 253 && deviceName.MatchString(o.Address) }

// Office reads o's address (E-419): the range it opens, and why it stays
// closed whatever a manifest says, "" when it may open. A range that holds
// the cell's machines or its network opens without them. A name opens what
// it resolves to, which Checked says (E-424). IPv6 opens once a machine
// of the cell has it (E-432, E-435).
func (o Outbound) Office(n Network) (netip.Prefix, string) {
	if o.IsName() {
		// The cell's own names are refused before any lookup: no app
		// reaches the cell's services as a device.
		if strings.HasSuffix(o.Address, ".cluster.local") || strings.HasSuffix(o.Address, ".svc") {
			return netip.Prefix{}, o.Address + " is a name inside the cell: an app reaches the cell's own services only through what it was set up to use, never as a device"
		}
		return netip.Prefix{}, ""
	}
	p, err := netip.ParsePrefix(o.Address)
	if a, aerr := netip.ParseAddr(o.Address); aerr == nil {
		p, err = a.Prefix(a.BitLen())
	}
	switch {
	case err != nil:
		return p, o.Address + " is no address: write one such as 192.168.1.20, a range such as 192.168.1.0/24, or the device's full name such as nas.office.lan"
	case p.Addr().Is4In6():
		return p, o.Address + " is an IPv4 address written as IPv6: write it as " + p.Addr().Unmap().String()
	case p.Addr().Is6() && !n.Dual:
		return p, o.Address + " is an IPv6 address, and this cell runs IPv4 only: it was installed with CELL_IPV6=0; give the device's IPv4 address or its name"
	case p.Addr().Is6() && !n.IPv6:
		return p, o.Address + " is an IPv6 address, and the cell's machines have none yet (or not all of them reported theirs): give the device's IPv4 address or its name. Once a machine gets IPv6 from its network, the cell takes it within minutes"
	case p != p.Masked():
		return p, o.Address + ": a range starts at its first address, " + p.Masked().String()
	case p.Addr().IsLoopback():
		return p, o.Address + " is the app's own container (loopback), never another device"
	case p.Addr().IsLinkLocalUnicast() || slices.ContainsFunc(metadata6, p.Overlaps):
		return p, o.Address + " is link-local, or where a cloud machine hands out its keys (169.254.169.254, fd00:ec2::254, fd20:ce::254): it stays closed"
	case p.Addr().Is6() && (!slices.ContainsFunc(officeRanges, func(r netip.Prefix) bool { return r.Bits() <= p.Bits() && r.Contains(p.Addr()) }) || slices.ContainsFunc(tunnels6, p.Overlaps)):
		return p, o.Address + " is no device's address (multicast, a tunnel or a reserved range): give the address the device has in your network"
	case !slices.ContainsFunc(officeRanges, func(r netip.Prefix) bool { return r.Bits() <= p.Bits() && r.Contains(p.Addr()) }):
		return p, o.Address + " is not in a company's own network (10.x, 172.16 to 172.31, 192.168.x): for a server on the internet, leave the address out and name only the port"
	case p.Addr().Is6() && p.Bits() < SiteBits:
		return p, o.Address + fmt.Sprintf(" is more than one company's site: name a range of /%d or narrower, such as the office network's /64", SiteBits)
	case slices.ContainsFunc(CellRanges, func(r netip.Prefix) bool { return r.Bits() <= p.Bits() && r.Contains(p.Addr()) }):
		return p, o.Address + " is the cell's own network, where its apps and services run: an app reaches them only through what it was set up to use"
	case p.Addr().Is6() && !p.IsSingleIP() && p.Bits() >= 64 && slices.ContainsFunc(n.Machines, func(m netip.Addr) bool { return m.Is6() && MachineNet(m).Overlaps(p) }):
		return p, o.Address + " is the network of the cell's own machines: name its devices one by one instead"
	case p.IsSingleIP() && slices.Contains(n.Machines, p.Addr()):
		return p, o.Address + " is one of the cell's own machines: an app never reaches them"
	}
	return p, ""
}

// Lookup looks a name up, as net.DefaultResolver.LookupNetIP does.
type Lookup = func(ctx context.Context, network, host string) ([]netip.Addr, error)

// LookupAddrs is the addresses of a device's full name the cell reaches,
// sorted, never through a search domain (E-424): IPv4, and IPv6 too on a
// cell that runs it (E-432).
func LookupAddrs(ctx context.Context, lookup Lookup, name string, ipv6 bool) ([]netip.Addr, error) {
	network, family := "ip4", "IPv4 address"
	if ipv6 {
		network, family = "ip", "address"
	}
	addrs, err := lookup(ctx, network, name+".")
	if err != nil {
		return nil, err
	}
	for i, a := range addrs {
		addrs[i] = a.Unmap()
	}
	slices.SortFunc(addrs, func(a, b netip.Addr) int { return a.Compare(b) })
	if addrs = slices.Compact(addrs); len(addrs) == 0 {
		return nil, fmt.Errorf("%s has no %s", name, family)
	}
	return addrs, nil
}

// NotFound says that o's name does not resolve, and what to do.
func (o Outbound) NotFound() string {
	if strings.HasSuffix(o.Address, ".local") {
		return o.Address + " does not resolve in the cell: names ending in .local come from the devices themselves, and the cell does not hear them; give the device's address, or the name your router gives it"
	}
	return o.Address + " does not resolve in the cell's DNS: give the device's address, or check its name with whoever runs your network"
}

// PublicName says why o's name is not followed although it resolves: public
// DNS leads it to one of the office addresses too, so whoever runs its zone
// decides where it points and could later point it at another device of the
// office (E-538). "" when public DNS does not give those addresses: then
// the office's own DNS answers the name, and the office decides.
func (o Outbound) PublicName(addrs, public []netip.Addr) string {
	for _, a := range addrs {
		if slices.Contains(public, a) {
			return o.Address + " is a public name: public DNS leads it to " + a.String() + " too, so whoever runs its DNS could later point it at another device in your office. " +
				"Give the name your office's router or DNS server gives the device (such as nas.fritz.box or nas.lan), or its address, and reserve that address for it in the router"
		}
	}
	return ""
}

// Checked says why the addresses o's name resolved to stay closed, "" when
// each is one an address of its own may open (E-424): a name never reaches
// more than its addresses would.
func (o Outbound) Checked(addrs []netip.Addr, n Network) string {
	for _, a := range addrs {
		if _, why := (Outbound{Address: a.String()}).Office(n); why != "" {
			return fmt.Sprintf("%s resolves to %s, and %s", o.Address, a, why)
		}
	}
	return ""
}

// OfficeName is what a device's name in needs.outbound resolved to
// (E-424): the addresses the app reaches it at, or why none.
type OfficeName struct {
	Name string `json:"name"`
	// Addresses the app reaches it at: the last lookup's, or the ones
	// before it when the lookup failed.
	Addresses []string `json:"addresses,omitempty"`
	// Message says why it reaches none, or old ones.
	Message string `json:"message,omitempty" said:"platform"`
}

// AppModel is one model an app calls (E-447): the app sends its gateway
// name, {{ .models.names.<name> }}; Model says which model answers.
type AppModel struct {
	// Name is the app's own name for it, such as default or fast.
	// +kubebuilder:validation:Pattern=`^[a-z][a-z0-9]{0,39}$`
	Name string `json:"name"`
	// Model answers it: default for the cell's usual model (the default),
	// fast for its model for short, simple work (E-485), cell-<name> for a
	// model the cell runs, <provider>/<model> or a model of the cell's first
	// hosted provider by its name.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=128
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9._:/@-]+$`
	// +optional
	Model string `json:"model,omitempty"`
}

// ModelKey tells whether the app gets a key to the model gateway: for
// its models or its speech.
func (n Needs) ModelKey() bool { return len(n.Models) > 0 || n.Speech }

// TracesModels tells whether the app's model calls are shown in the apps
// that take traces (E-777): never a person's own app or a copy.
func (s *AppSpec) TracesModels() bool {
	return s.TraceModels && s.Owner == "" && s.CopyOf == nil && s.Needs.ModelKey()
}

// Target is the model that answers m.
func (m AppModel) Target() string {
	if m.Model == "" {
		return "default"
	}
	return m.Model
}

type Credential struct {
	// +kubebuilder:validation:Pattern=`^[A-Za-z_][A-Za-z0-9_]*$`
	// +kubebuilder:validation:MaxLength=63
	Name string `json:"name"`
	// Description tells the person what to enter.
	// +kubebuilder:validation:MaxLength=200
	Description string `json:"description,omitempty"`
	// Optional: the app runs without it (E-444). It waits for nobody; the
	// app starts with an empty value and restarts once an admin enters one.
	Optional bool `json:"optional,omitempty"`
	// Without says what people go without while it is not set, such as
	// "No stock photos"; status.without shows it.
	// +kubebuilder:validation:MaxLength=100
	Without string `json:"without,omitempty"`
}

// Cache holds its data in memory only: it starts empty after every restart
// and is never backed up, fit for a cache or a job queue the app refills.
// SFU is the app's call server (E-448).
type SFU struct {
	// WebhookPath is where on the app's web service the call server posts
	// its room and participant events (LiveKit's webhook, signed with the
	// app's API key); none without it.
	// +kubebuilder:validation:MaxLength=200
	// +kubebuilder:validation:Pattern=`^/[^\s#?]*$`
	WebhookPath string `json:"webhookPath,omitempty"`
}

type Cache struct {
	// Memory the cache holds at most; beyond it writes fail (nothing is
	// evicted, so a job queue loses nothing silently).
	// +kubebuilder:default="256Mi"
	Memory resource.Quantity `json:"memory,omitempty"`
}

// Computer is one an app works on. Its image needs bash and nothing else: the
// platform brings the way in.
type Computer struct {
	// User is the number of the user everything on it runs as, never root.
	// +kubebuilder:default=1000
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	User int64 `json:"user,omitempty"`
	// Home is that user's folder: the disk, which stays when the computer
	// starts again. The rest of the image is as new then.
	// +kubebuilder:default="/home/user"
	// +kubebuilder:validation:Pattern=`^/[^/]`
	// +kubebuilder:validation:MaxLength=200
	Home string `json:"home,omitempty"`
	// Size of the disk. It is not backed up: a computer is for work under
	// way, what the app keeps goes on its own volumes.
	// +kubebuilder:default="5Gi"
	// +kubebuilder:validation:XValidation:rule="quantity(string(self)).compareTo(quantity(string(oldSelf))) >= 0",message="the computer's disk grows only"
	Size resource.Quantity `json:"size,omitempty"`
	// Env of everything that runs there. No secrets: whoever makes the
	// app's agent run a program reads them.
	// +kubebuilder:validation:MaxItems=32
	Env []ComputerEnv `json:"env,omitempty"`
	// Resources of the computer; default: at most 2Gi of memory.
	Resources corev1.ResourceRequirements `json:"resources,omitempty"`
}

type ComputerEnv struct {
	// +kubebuilder:validation:Pattern=`^[A-Za-z_][A-Za-z0-9_]*$`
	// +kubebuilder:validation:MaxLength=100
	Name string `json:"name"`
	// +kubebuilder:validation:MaxLength=2000
	Value string `json:"value"`
}

// +kubebuilder:validation:XValidation:rule="quantity(string(self.size)).compareTo(quantity(string(oldSelf.size))) >= 0",message="a database grows only (E-383)"
// +kubebuilder:validation:XValidation:rule="self.engine == oldSelf.engine",message="the engine of a database cannot change"
type Database struct {
	// Engine: postgres (CloudNativePG), mariadb or mysql (E-301).
	// +kubebuilder:validation:Enum=postgres;mariadb;mysql
	Engine string `json:"engine"`
	// +kubebuilder:default="1Gi"
	Size resource.Quantity `json:"size,omitempty"`
	// Memory the database server gets, requested and its limit. Empty:
	// Postgres gets 128Mi, MariaDB and MySQL 256Mi, and each may grow to
	// 1Gi.
	Memory *resource.Quantity `json:"memory,omitempty"`
	// CopyOf fills a person's own app's database with a copy of a company
	// app's PostgreSQL database from one of its backups (E-493), never the
	// live one and never a login to it. An admin approves it; the copy goes
	// with the app.
	// +optional
	CopyOf *DataCopy `json:"copyOf,omitempty"`
}

// DataCopy names the backup an own app's database is a copy of (E-493).
type DataCopy struct {
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`
	App string `json:"app"`
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=253
	Backup string `json:"backup"`
}

// A volume grows, never shrinks (E-383): a person approves the change, and
// its rollback keeps the size. Kubernetes refuses a smaller claim, and the
// API a smaller size (a rule here costs more than CEL allows in a list).
type Volume struct {
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]*[a-z0-9])?$`
	// +kubebuilder:validation:MaxLength=63
	Name string            `json:"name"`
	Size resource.Quantity `json:"size"`
	// MountPath in the container (image apps).
	// +kubebuilder:validation:Pattern=`^/`
	MountPath string `json:"mountPath,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="!has(self.groups) || size(self.groups) == 0 || self.auth.mode != 'none'",message="groups need a login (auth mode oidc or proxy)"
// +kubebuilder:validation:XValidation:rule="!(self.subdomain in ['auth', 'api', 'mcp', 'models', 'console', 'start', 'assistant', 'turn', 's3'])",message="subdomains auth, api, mcp, models, console, start, assistant, turn and s3 belong to the cell (identity, platform API, MCP gateway, model gateway, console, start page, the own assistant's page, TURN server and object storage)"
// +kubebuilder:validation:XValidation:rule="!has(self.platformEvents) || (has(self.platformApi) && size(self.platformApi) > 0)",message="platformEvents needs platformApi: an event only says that something changed, the app reads it with the person's rights"
// +kubebuilder:validation:XValidation:rule="!has(self.hosts) || self.hosts.all(h, h.subdomain != self.subdomain && self.hosts.exists_one(g, g.subdomain == h.subdomain))",message="each host has a subdomain of its own, not the app's"
// +kubebuilder:validation:XValidation:rule="!has(self.hosts) || size(self.hosts) == 0 || self.auth.mode != 'proxy'",message="an app behind the cell login (auth proxy) serves only its subdomain: another host would skip the login"
// +kubebuilder:validation:XValidation:rule="!has(self.clients) || size(self.clients) == 0 || self.auth.mode == 'oidc'",message="own clients need the app's own login (auth oidc): the app checks their tokens, the cell login takes none"
// +kubebuilder:validation:XValidation:rule="!has(self.domain) || !has(self.aliases) || !(self.domain in self.aliases)",message="the domain is the app's address, not one of its aliases"
// +kubebuilder:validation:XValidation:rule="!has(self.platformApi) || size(self.platformApi) == 0 || self.auth.mode == 'oidc'",message="platformApi needs the app's own login (auth oidc): the app exchanges its person's token for one of the platform"
// +kubebuilder:validation:XValidation:rule="!has(self.appTools) || size(self.appTools) == 0 || self.auth.mode == 'oidc'",message="appTools needs the app's own login (auth oidc): the app exchanges its person's token for one of the MCP gateway"
// +kubebuilder:validation:XValidation:rule="!has(self.hosts) || self.hosts.all(h, !has(h.domain) || ((!has(self.domain) || h.domain != self.domain) && (!has(self.aliases) || !(h.domain in self.aliases)) && self.hosts.exists_one(g, has(g.domain) && g.domain == h.domain)))",message="a host's own name is none of the app's other own names"
type Access struct {
	// Subdomain of the cell domain the app is reachable at.
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]*[a-z0-9])?$`
	Subdomain string `json:"subdomain"`
	Port      int32  `json:"port"`
	// Service to route to; default: the app name. May use placeholders.
	Service string `json:"service,omitempty"`
	Auth    Auth   `json:"auth"`
	// APIDocs is the app's own path of the description of its API (OpenAPI
	// or Swagger), when it is at none of the usual places: agents and
	// assistants find there what they can do in the app.
	// +kubebuilder:validation:MaxLength=200
	// +kubebuilder:validation:Pattern=`^/[^\s#@]*$`
	APIDocs string `json:"apiDocs,omitempty"`
	// Reach is from where people open the app (E-528): anyone (whoever
	// reaches the cell's address, on a public cell the internet), signedIn
	// (only people signed in to the cell: its login stands in front) or
	// network (only devices in the company's network or the mesh, with the
	// app's own way in). Empty: signedIn for auth proxy, anyone else.
	// +kubebuilder:validation:Enum=anyone;signedIn;network
	// +optional
	Reach string `json:"reach,omitempty"`
	// Groups of the identity whose members may use the app; empty means
	// everyone who works here. Someone from outside opens it only once let in
	// (E-939).
	// +kubebuilder:validation:MaxItems=32
	Groups []string `json:"groups,omitempty"`
	// Ports the app takes on the cell's address besides its web port
	// (E-214): a call's media, a game server, a mail or chat protocol. They
	// are open to everyone who reaches the address, the mesh's devices
	// included; the app checks who talks to it. Templates see the address
	// as {{ .cell.address }}.
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=16
	// +kubebuilder:validation:XValidation:rule="self.all(p, self.exists_one(q, q.port == p.port && q.protocol == p.protocol))",message="each port is opened once per protocol"
	Ports []Port `json:"ports,omitempty"`
	// Hosts are names of the cell's domain the app serves besides its
	// subdomain (E-228): a call's signalling, TURN over TLS. Like ports they
	// skip the cell login; the app checks who talks to it. Templates see
	// each as {{ .access.hosts.<name> }}.
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=4
	Hosts []Host `json:"hosts,omitempty"`
	// Domain is the name of the company's own, outside the cell's domain,
	// that is the app's address (E-330, E-441): wiki.example.com. Once DNS
	// points it at the cell and its certificate is issued, templates read
	// it as {{ .access.host }}, and sign-ins return to it; the cell
	// address stays.
	// +kubebuilder:validation:MaxLength=240
	// +kubebuilder:validation:Pattern=`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`
	Domain string `json:"domain,omitempty"`
	// Aliases are the app's other names of the company's own (E-441):
	// each forwards people to the app's address, path and query kept (a
	// temporary redirect, as any of them may become the address), once
	// DNS points it at the cell. No sign-in returns to them. At most 100:
	// Let's Encrypt issues each its own certificate.
	// +listType=set
	// +kubebuilder:validation:MaxItems=100
	// +kubebuilder:validation:items:MaxLength=240
	// +kubebuilder:validation:items:Pattern=`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`
	Aliases []string `json:"aliases,omitempty"`
	// Clients are the app's own clients on people's devices (E-331): a
	// phone or desktop app, a CLI. Each signs people in with their cell
	// account through a login client of its own, public (code with PKCE,
	// no secret), whose tokens are meant for the app; who may sign in
	// follows access.groups. Templates read each one's client ID as
	// {{ .clients.<name>.clientId }}.
	// +listType=map
	// +listMapKey=name
	// +kubebuilder:validation:MaxItems=4
	Clients []Client `json:"clients,omitempty"`
	// PlatformAPI are the platform API's operations (their operationId,
	// such as listMyApps) the app calls for the person signed in to it
	// (E-445): its own client exchanges the person's token for one of the
	// platform (OAuth 2.0 token exchange) and calls the API with only that
	// person's rights. The API refuses every operation not named here.
	// Only operations open to a person's own assistant (x-assistant).
	// +listType=set
	// +kubebuilder:validation:MaxItems=32
	// +kubebuilder:validation:items:Pattern=`^[a-zA-Z][a-zA-Z0-9]{0,63}$`
	PlatformAPI []string `json:"platformApi,omitempty"`
	// PlatformEvents is where the app hears that something of a person who
	// may open it changed on the platform (E-495): CloudEvents signed as
	// Standard Webhooks with the key "secret" of the Secret
	// {{ .auth.platformEvents.secretName }}. What changed it reads with
	// PlatformAPI, with that person's rights.
	PlatformEvents *PlatformEvents `json:"platformEvents,omitempty"`
	// AppTools are the other apps of the cell whose tools the app uses for
	// the person signed in to it (E-529): its own client exchanges the
	// person's token for one of the MCP gateway, which passes it on to
	// those apps only, for people in the groups named, with that person's
	// rights in the app it calls.
	// +listType=map
	// +listMapKey=app
	// +kubebuilder:validation:MaxItems=16
	AppTools []AppTools `json:"appTools,omitempty"`
	// Limits hold for visitors of a path of the app's address and
	// everything below it (E-541), so its code stays simple: "transcription:
	// at most 10 a minute and 100 a day per visitor, recordings up to 60 s"
	// is /api/transcribe with perMinute 10, perDay 100 and maxBody 2Mi. A
	// visitor is an address, an IPv6 address by its /64. The ingress refuses
	// what goes past with 429 or 413 and a page that says why.
	// +listType=map
	// +listMapKey=path
	// +kubebuilder:validation:MaxItems=16
	Limits []RouteLimit `json:"limits,omitempty"`
}

// RouteLimit is what one visitor may ask of a path (E-541). A field left
// out holds nothing.
// +kubebuilder:validation:XValidation:rule="has(self.perMinute) || has(self.perDay) || has(self.maxBody)",message="a limit names perMinute, perDay or maxBody"
type RouteLimit struct {
	// Path starts at /: the limit holds for it and every path below.
	// +kubebuilder:validation:MaxLength=200
	// +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._~%/-]*$`
	Path string `json:"path"`
	// PerMinute is the most requests a visitor makes in a minute.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=100000
	// +optional
	PerMinute int32 `json:"perMinute,omitempty"`
	// PerDay is the most requests a visitor makes in a day: used up, one
	// comes back every 1/perDay of a day.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=10000000
	// +optional
	PerDay int32 `json:"perDay,omitempty"`
	// MaxBody is the largest request a visitor sends, such as 2Mi. A length
	// of speech becomes a size: a minute is about 0.5 MiB compressed (Opus,
	// WebM) and 2 MiB as 16 kHz WAV.
	// +optional
	MaxBody *resource.Quantity `json:"maxBody,omitempty"`
	// Why is what the limit is for, in the words of whoever set it.
	// +kubebuilder:validation:MaxLength=200
	// +optional
	Why string `json:"why,omitempty"`
}

// Tighter says whether l lets a visitor do less than m or the same, so
// an agent's change to it applies itself (E-95): no field is lifted or
// raised.
func (l RouteLimit) Tighter(m RouteLimit) bool {
	tighter := func(a, b int32) bool { return a != 0 && (b == 0 || a <= b) || a == 0 && b == 0 }
	// A size of 0 or less is no limit at the ingress, so never tighter.
	body := l.MaxBody != nil && l.MaxBody.Sign() > 0 && (m.MaxBody == nil || l.MaxBody.Cmp(*m.MaxBody) <= 0) || l.MaxBody == nil && m.MaxBody == nil
	return tighter(l.PerMinute, m.PerMinute) && tighter(l.PerDay, m.PerDay) && body
}

// AppTools lets an app use another app's tools for people.
type AppTools struct {
	// App whose tools it uses.
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]*[a-z0-9])?$`
	// +kubebuilder:validation:MaxLength=63
	App string `json:"app"`
	// Groups whose members it uses them for, the teams of a department
	// included; empty: everyone who may open both apps.
	// +listType=set
	// +kubebuilder:validation:MaxItems=32
	Groups []string `json:"groups,omitempty"`
}

type PlatformEvents struct {
	// Path of the app's service that takes the events by POST.
	// +kubebuilder:validation:MaxLength=200
	// +kubebuilder:validation:Pattern=`^/[A-Za-z0-9._~/-]*$`
	Path string `json:"path"`
}

// Client is one of an app's own clients on people's devices.
type Client struct {
	// Name of the client in templates: letters and digits only.
	// +kubebuilder:validation:Pattern=`^[a-z][a-z0-9]{0,14}$`
	Name string `json:"name"`
	// RedirectURIs are where the client receives the sign-in: a path on
	// the app's addresses (/app/callback: its cell address and its own
	// domain, for links that open the phone app), a loopback address with
	// any port (http://127.0.0.1/callback, for a desktop app or a CLI), or
	// a scheme of the client's own (com.example.office:/callback). No
	// other site: a sign-in sent there would hand it the person's tokens.
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=8
	// +kubebuilder:validation:items:MaxLength=200
	// +kubebuilder:validation:items:Pattern=`^(/[^\s*#]*|http://(127\.0\.0\.1|localhost|\[::1\])(/[^\s*#]*)?|[a-z][a-z0-9+-]*(\.[a-z0-9+-]+)+:/[^\s*#]*)$`
	RedirectURIs []string `json:"redirectUris"`
}

// Host is one more name of the cell's domain that leads to the app, with
// the app's certificate. An http host is a web address like the app's
// subdomain; on a tcp host the TLS ends at the cell's ingress (port 443)
// and the app gets the plain TCP stream, for any protocol over TLS.
// +kubebuilder:validation:XValidation:rule="!(self.subdomain in ['auth', 'api', 'mcp', 'models', 'console', 'start', 'assistant', 'turn', 's3'])",message="subdomains auth, api, mcp, models, console, start, assistant, turn and s3 belong to the cell (identity, platform API, MCP gateway, model gateway, console, start page, the own assistant's page, TURN server and object storage)"
type Host struct {
	// Name of the host in templates: letters and digits only.
	// +kubebuilder:validation:Pattern=`^[a-z][a-z0-9]{0,14}$`
	Name string `json:"name"`
	// Subdomain of the cell domain.
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]*[a-z0-9])?$`
	// +kubebuilder:validation:MaxLength=63
	Subdomain string `json:"subdomain"`
	// +kubebuilder:validation:Enum=http;tcp
	// +kubebuilder:default=http
	Kind string `json:"kind,omitempty"`
	// Port of the service; default: access.port.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	Port int32 `json:"port,omitempty"`
	// Service to route to; default: access.service. May use
	// {{ .app.name }} and {{ .app.namespace }}, no other placeholder.
	// +kubebuilder:validation:MaxLength=253
	Service string `json:"service,omitempty"`
	// Domain is a name of the company's own for this host (E-442): once
	// DNS points it at the cell and its certificate is issued, it leads to
	// the host as its subdomain does, and templates read it as
	// {{ .access.hosts.<name> }}. Not the app's domain or an alias: those
	// take 443 for the web.
	// +kubebuilder:validation:MaxLength=240
	// +kubebuilder:validation:Pattern=`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`
	Domain string `json:"domain,omitempty"`
}

// Port is one port of the cell's address that leads to the app. The rules
// refuse the ports the cell's own services take on the address (the web,
// mail, the TURN server and its relay ports, the mesh relay, node ports,
// E-252); a port the machine itself listens on (SSH, the cluster, its
// network) stays closed by the live report of internal/program/hostports (E-214).
// +kubebuilder:validation:XValidation:rule="self.protocol != 'TCP' || !(self.port in [25, 80, 443, 465, 993, 3478])",message="TCP ports 25, 80, 443, 465, 993 and 3478 belong to the cell (mail, web, TURN server; an app that needs TURN declares needs.turn)"
// +kubebuilder:validation:XValidation:rule="self.protocol != 'UDP' || !(self.port == 3478 || self.port == 41478 || (self.port >= 49152 && self.port <= 49407))",message="UDP ports 3478, 41478 and 49152 to 49407 belong to the cell (TURN server and its relay, mesh relay; an app that needs TURN declares needs.turn)"
// +kubebuilder:validation:XValidation:rule="self.port < 30000 || self.port > 32767",message="ports 30000 to 32767 belong to the cluster's node ports"
type Port struct {
	// Name of the port, short: also the name of its Service (port-<name>).
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]{0,13}[a-z0-9])?$`
	Name string `json:"name"`
	// Description tells people what the port is for.
	// +kubebuilder:validation:MaxLength=200
	Description string `json:"description,omitempty" said:"mixed"`
	// Port on the cell's address.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	Port int32 `json:"port"`
	// +kubebuilder:validation:Enum=TCP;UDP
	// +kubebuilder:default=TCP
	Protocol corev1.Protocol `json:"protocol,omitempty"`
	// TargetPort the app listens on; default: Port.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	TargetPort int32 `json:"targetPort,omitempty"`
	// Service whose pods take the port; default: access.service. May use
	// {{ .app.name }} and {{ .app.namespace }}, no other placeholder.
	// +kubebuilder:validation:MaxLength=253
	Service string `json:"service,omitempty"`
}

// CellPort tells whether the cell keeps port n of proto for itself: the
// rules on Port refuse it. Keep both in step.
func CellPort(proto string, n int32) bool {
	if n >= 30000 && n <= 32767 {
		return true
	}
	if proto == "UDP" {
		return n == 3478 || n == 41478 || n >= 49152 && n <= 49407
	}
	return slices.Contains([]int32{25, 80, 443, 465, 993, 3478}, n)
}

// Ports are all ports of the app on the cell's address: those it declares and,
// once it has one, its call server's, which lead to service sfu.
func (a *App) Ports(sfu string) []Port {
	out := append([]Port{}, a.Spec.Access.Ports...)
	st := a.Status.SFU
	if a.Spec.Needs.SFU == nil || st == nil || st.TCPPort == 0 {
		return out
	}
	return append(out,
		Port{Name: "sfu-tcp", Description: "Call server media over TCP", Port: st.TCPPort, Protocol: corev1.ProtocolTCP, Service: sfu},
		Port{Name: "sfu-udp", Description: "Call server media over UDP", Port: st.UDPPort, Protocol: corev1.ProtocolUDP, Service: sfu})
}

// Target is the port the app listens on.
func (p Port) Target() int32 {
	if p.TargetPort != 0 {
		return p.TargetPort
	}
	return p.Port
}

// +kubebuilder:validation:XValidation:rule="self.mode == oldSelf.mode",message="changing the login mode is not supported; remove and reinstall the app"
// +kubebuilder:validation:XValidation:rule="!has(self.backchannelLogout) || self.mode == 'oidc'",message="backchannelLogout needs the app's own login (auth oidc)"
// +kubebuilder:validation:XValidation:rule="!has(self.personKey) || self.mode == 'oidc'",message="personKey needs the app's own login (auth oidc): the app must know the person"
type Auth struct {
	// +kubebuilder:validation:Enum=oidc;proxy;none
	Mode string `json:"mode"`
	// RedirectPaths are the OIDC callback paths of the app (mode oidc),
	// each a path on the app's addresses: no host part (@), fragment or
	// wildcard, which would send sign-in codes to another site.
	// +kubebuilder:validation:MaxItems=8
	// +kubebuilder:validation:items:MaxLength=200
	// +kubebuilder:validation:items:Pattern=`^/[^\s#@*]*$`
	RedirectPaths []string `json:"redirectPaths,omitempty"`
	// SecretKeys names the keys of the client secret ({{ .auth.secretName }})
	// the way the app or chart expects them.
	SecretKeys SecretKeys `json:"secretKeys,omitempty"`
	// BackchannelLogout is where the identity tells the app that a
	// person's session ended (OpenID Connect Back-Channel Logout 1.0):
	// signed out elsewhere, locked or signed out by an admin (E-428).
	BackchannelLogout *BackchannelLogout `json:"backchannelLogout,omitempty"`
	// AdminKey: the app's API takes keys, and the platform makes one for
	// the app's own admin account (E-596). The operator keeps it in the
	// Secret {{ .adminKey.secretName }} (key "key"), and the manifest hands
	// it to the app, which takes it as its admin's key. The API calls the
	// app with it for the cell's admins (a person's own app: its owner) who
	// gave no key of their own.
	AdminKey *AdminKey `json:"adminKey,omitempty"`
	// PersonKey: the app's API takes only keys it makes itself, and this is
	// how one is made for a person (E-1196). The platform has it made the
	// first time an agent or an assistant works in the app for them, and
	// calls the app's API with it, so nobody makes a key by hand.
	PersonKey *PersonKey `json:"personKey,omitempty"`
}

// PersonKey is how the app makes a person a key for its API.
type PersonKey struct {
	// Scheme of the Authorization header the app reads the key from; Basic
	// takes a name and a password with a colon between.
	// +kubebuilder:default=Bearer
	// +kubebuilder:validation:Enum=Bearer;Token;token;Basic
	Scheme string `json:"scheme,omitempty"`
	// Container the command runs in; default: the app's own (app).
	// +kubebuilder:validation:MaxLength=63
	Container string `json:"container,omitempty"`
	// Command makes the key, without a shell. It reads three lines from its
	// input: the person's username, address and name at the cell. The last
	// line it prints is the key; one that prints nothing does not know the
	// person yet, who opens the app once first.
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=20
	// +kubebuilder:validation:items:MaxLength=8000
	Command []string `json:"command"`
}

// AdminKey is how the app takes the key the platform makes for its admin.
type AdminKey struct {
	// Scheme of the Authorization header the app reads it from.
	// +kubebuilder:default=Bearer
	// +kubebuilder:validation:Enum=Bearer;Token;token
	Scheme string `json:"scheme,omitempty"`
	// Prefix the app's keys start with, such as umami_: the key is the
	// prefix and 48 random hex digits.
	// +kubebuilder:validation:MaxLength=20
	// +kubebuilder:validation:Pattern=`^[A-Za-z0-9_.-]*$`
	Prefix string `json:"prefix,omitempty"`
}

// BackchannelLogout is the app's back-channel logout endpoint (mode oidc).
type BackchannelLogout struct {
	// Path on access.port; the identity posts the logout token to the
	// app's service inside the cell.
	// +kubebuilder:validation:MaxLength=200
	// +kubebuilder:validation:Pattern=`^/[^\s#@*]*$`
	Path string `json:"path"`
	// SessionRequired: the logout token carries the session's sid besides
	// the person's sub.
	SessionRequired bool `json:"sessionRequired,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="(has(self.clientId) ? self.clientId : 'clientId') != (has(self.clientSecret) ? self.clientSecret : 'clientSecret')",message="clientId and clientSecret must be different keys"
type SecretKeys struct {
	// +kubebuilder:default=clientId
	ClientID string `json:"clientId,omitempty"`
	// +kubebuilder:default=clientSecret
	ClientSecret string `json:"clientSecret,omitempty"`
}

type Health struct {
	// Path the operator asks on the app's service: a path only, no host
	// part (@) that would point it at another host of the cell.
	// +kubebuilder:default="/"
	// +kubebuilder:validation:Pattern=`^/[^\s#@]*$`
	// +kubebuilder:validation:MaxLength=512
	Path string `json:"path,omitempty"`
	// TimeoutSeconds after which an unhealthy app needs attention.
	// +kubebuilder:default=300
	TimeoutSeconds int32 `json:"timeoutSeconds,omitempty"`
}

// +kubebuilder:validation:Enum=Installing;Ready;Updating;RollingBack;Restoring;NeedsAttention;Removing;Paused
type Phase string

const (
	PhaseInstalling     Phase = "Installing"
	PhaseReady          Phase = "Ready"
	PhaseUpdating       Phase = "Updating"
	PhaseRollingBack    Phase = "RollingBack"
	PhaseRestoring      Phase = "Restoring"
	PhaseNeedsAttention Phase = "NeedsAttention"
	PhaseRemoving       Phase = "Removing"
	// PhasePaused: an admin paused the app (E-569); nothing of it runs.
	PhasePaused Phase = "Paused"
)

// FromCell are the settings for the whole cell that an app's pods carry, so a
// new one restarts them.
type FromCell struct {
	Company  string `json:"company,omitempty"`
	Language string `json:"language,omitempty"`
	TimeZone string `json:"timeZone,omitempty"`
	// Bandwidth is what it sends out at most, in Mbit/s, 0 for no cap.
	Bandwidth int32 `json:"bandwidth,omitempty"`
}

type AppStatus struct {
	Phase              Phase  `json:"phase,omitempty"`
	Version            string `json:"version,omitempty"`
	URL                string `json:"url,omitempty"`
	ObservedGeneration int64  `json:"observedGeneration,omitempty"`
	// LastBackup is the newest completed backup.
	LastBackup *LastBackup `json:"lastBackup,omitempty"`
	// RestoreTest is how the app's last restore test went (E-275).
	RestoreTest *RestoreTest `json:"restoreTest,omitempty"`
	// RestoreTestHeld is why the last try since could not run, nil once a
	// test ran: the cell tries again within a day (E-476).
	RestoreTestHeld *RestoreTestHeld `json:"restoreTestHeld,omitempty"`
	// Archives are the WAL archives the app's database wrote to, oldest
	// first, each with when it became the one written to; the last is in
	// use. An earlier one goes once no backup needs it (E-269).
	Archives []Archive `json:"archives,omitempty"`
	// PausedBy names the Restore the operator stopped managing the app for.
	PausedBy string `json:"pausedBy,omitempty"`
	// Stopped is what ran of a paused app (E-569): each workload's
	// replicas ("Deployment/web": 1), set back when it starts; nil while
	// it runs.
	Stopped map[string]int32 `json:"stopped,omitempty"`
	// Away is since when nothing of the app answers at its address: who
	// opens it reads why, and is let in once it is back (E-1061).
	Away *metav1.Time `json:"away,omitempty"`
	// WorkloadGeneration is the spec generation the operator configured the
	// workloads for (for Helm apps: and Flux applied) since the app was last
	// paused; 0 while paused.
	WorkloadGeneration int64 `json:"workloadGeneration,omitempty"`
	// WellGeneration is the spec generation the app last ran in full with, all
	// of its parts and its health check, since it was last paused: from then on
	// it runs for as long as it answers (E-1258).
	WellGeneration int64 `json:"wellGeneration,omitempty"`
	// FromCell is what of the settings for the whole cell its pods run with:
	// what people set since then waits for the night (E-1247).
	FromCell *FromCell `json:"fromCell,omitempty"`
	// MCPEndpoint is where the cell's gateway reaches the app's MCP
	// endpoint; set once the app's service is up.
	MCPEndpoint string `json:"mcpEndpoint,omitempty"`
	// RestartChecked is the UID of the running restart change whose new
	// pods passed a health check after they rolled out.
	RestartChecked string `json:"restartChecked,omitempty"`
	// ExpiresAt is when the operator removes a personal app unless its
	// owner opens it before (E-192); unset for a company app.
	ExpiresAt *metav1.Time `json:"expiresAt,omitempty"`
	// ExpiryWarned is the expiresAt the owner was warned of.
	ExpiryWarned *metav1.Time `json:"expiryWarned,omitempty"`
	// SignedOutTold is when the person of an assistant was told that it is
	// signed out of their account; unset while it is signed in.
	SignedOutTold *metav1.Time `json:"signedOutTold,omitempty"`
	// Ports says for each port of access.ports whether it is open.
	// +listType=map
	// +listMapKey=name
	Ports []PortStatus `json:"ports,omitempty"`
	// Outside is where clients outside the cell reach the app's database
	// (E-370); empty while it has none.
	Outside *OutsideStatus `json:"outside,omitempty"`
	// Hosts says where each host of access.hosts is served, once it is.
	// +listType=map
	// +listMapKey=name
	Hosts []HostStatus `json:"hosts,omitempty"`
	// Domain says how far the app's own domain is (E-330).
	Domain *DomainStatus `json:"domain,omitempty"`
	// Aliases say how far each alias is (E-441): Live once it forwards
	// people.
	Aliases []DomainStatus `json:"aliases,omitempty"`
	// Certificate is the app's certificate for its own TLS
	// (needs.certificate, E-442).
	Certificate *CertificateStatus `json:"certificate,omitempty"`
	// Clients are the login clients of the app's own clients (E-331), as
	// the identity has them.
	// +listType=map
	// +listMapKey=name
	Clients []ClientStatus `json:"clients,omitempty"`
	// Data is what the app keeps on its volumes; set on cells with
	// Longhorn storage.
	Data *DataStatus `json:"data,omitempty"`
	// DatabaseOn is the machine the app's own database runs on, which may
	// be another than the app's (E-1825).
	DatabaseOn string `json:"databaseOn,omitempty"`
	// Mail is how the app sends mail (E-341); set once its login is there.
	Mail *MailStatus `json:"mail,omitempty"`
	// Without are the optional needs the app runs without now (E-444).
	// +listType=atomic
	Without []Without `json:"without,omitempty"`
	// Mailboxes is where the app reaches people's mailboxes (E-446); set
	// once the cell's mail server takes the app's tokens.
	Mailboxes *MailboxesStatus `json:"mailboxes,omitempty"`
	// SFU is where callers reach the app's call server (E-448); set
	// while it declares needs.sfu.
	SFU *SFUStatus `json:"sfu,omitempty"`
	// OfficeNames are what the device names of needs.outbound resolved to
	// (E-424).
	// +listType=atomic
	OfficeNames []OfficeName `json:"officeNames,omitempty"`
	// Malware is what the nightly check of the app's packages found (E-463).
	// +optional
	Malware *MalwareCheck `json:"malware,omitempty"`
	// Vulnerabilities is what the daily scan of the app's images for known
	// vulnerabilities found (E-606).
	// +optional
	Vulnerabilities *VulnCheck `json:"vulnerabilities,omitempty"`
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// Where the second copy of an app's data stands (E-244).
const (
	CopyOff     = "Off"     // one copy of each volume
	CopyCopying = "Copying" // a second copy is being made
	CopyOn      = "On"      // each volume has a copy on two machines
	CopyWaiting = "Waiting" // for a second machine the app can run on, with room for the copy
)

// Without is an optional need the app runs without (E-444): mail, turn,
// mailboxes, or a credential by its name.
type Without struct {
	// +kubebuilder:validation:Enum=mail;turn;mailboxes;credential
	Need string `json:"need"`
	// Name is the credential's.
	Name string `json:"name,omitempty"`
	// Message says it in plain words: what people go without, and why.
	Message string `json:"message" said:"platform"`
}

// IsOptional says whether the app runs without need (mail, mailboxes or
// turn) (E-444).
func (n *Needs) IsOptional(need string) bool { return slices.Contains(n.Optional, need) }

// MailStatus is how an app that declares mail sends it (E-341).
type MailStatus struct {
	// Address is the app's sender address and the login's name.
	Address string `json:"address"`
	// Sends is false for a personal app or a copy: their login does not
	// work, so they send nothing as the company.
	Sends bool `json:"sends"`
	// Relay is the admin's mail server the app's mail goes out through;
	// empty while the cell's own server delivers it.
	Relay string `json:"relay,omitempty"`
}

// MailboxesStatus is the server an app reaches people's mailboxes on
// (E-446): IMAP on 993 and SMTP submission on 465, implicit TLS.
type MailboxesStatus struct {
	// Host is the server's name, mail.<cell domain>, which the cell's DNS
	// answers inside the cell with the server itself.
	Host string `json:"host"`
}

// How far callers reach an app's call server (E-448): Reach.
const (
	// ReachInternet: the media ports are on an address of the internet.
	ReachInternet = "Internet"
	// ReachRouter: a router in front forwards the cell's public address;
	// it must forward the media ports too.
	ReachRouter = "Router"
	// ReachNetwork: the cell's address is inside a private network:
	// callers there and in the mesh get through, nobody on the internet.
	ReachNetwork = "Network"
	// ReachCell: the cell has no outside address: no caller gets through.
	ReachCell = "Cell"
)

// SFUStatus is the app's call server (E-448).
type SFUStatus struct {
	// URL is the wss address browsers connect to.
	URL string `json:"url"`
	// Ready once the server answers its health check.
	Ready bool `json:"ready"`
	// Image is the server's image that runs.
	Image string `json:"image,omitempty"`
	// TCPPort and UDPPort are its media ports on Address.
	TCPPort int32  `json:"tcpPort,omitempty"`
	UDPPort int32  `json:"udpPort,omitempty"`
	Address string `json:"address,omitempty"`
	// Reach: Internet, Router, Network or Cell; Message says it for people.
	Reach   string `json:"reach,omitempty"`
	Message string `json:"message,omitempty" said:"platform"`
	// Webhook is where its events go; empty without needs.sfu.webhookPath.
	Webhook string `json:"webhook,omitempty"`
}

// DataStatus is the size of an app's volumes and their copies.
type DataStatus struct {
	// Size is what the app's volume claims ask for together.
	Size resource.Quantity `json:"size"`
	// Volumes counts the app's volumes, Copied those with a healthy copy
	// on two machines.
	Volumes int32 `json:"volumes"`
	Copied  int32 `json:"copied"`
	// SecondCopy is Off, Copying, On or Waiting.
	SecondCopy string `json:"secondCopy"`
	// Machines hold a healthy copy of the app's volumes, sorted (E-350).
	Machines []string `json:"machines,omitempty"`
}

// States of an app's port.
const (
	PortOpen     = "Open"     // on Address
	PortInternal = "Internal" // the cell has no outside address: reached inside it only
	PortWaiting  = "Waiting"  // for its service
	PortBlocked  = "Blocked"  // another app holds it, or its service cannot take it
)

// PortStatus is where a port of the app is reached, or why it is not.
type PortStatus struct {
	Name string `json:"name"`
	// State: Open, Internal, Waiting or Blocked; Message says why.
	State string `json:"state"`
	// Address the port is open on; empty unless Open.
	Address string `json:"address,omitempty"`
	Message string `json:"message,omitempty" said:"platform"`
}

// OutsideStatus is where clients outside the cell reach the app's
// database (E-370).
type OutsideStatus struct {
	// State: Open, Internal (a cell without an address: reached inside it
	// only), Waiting or Blocked; Message says why.
	State   string `json:"state"`
	Message string `json:"message,omitempty" said:"platform"`
	// Port of the database on the mesh's router and the cell's address.
	Port int32 `json:"port,omitempty"`
	// Mesh is the host the mesh's devices connect to.
	Mesh string `json:"mesh,omitempty"`
	// Public is the cell's address, while a client connects from the
	// internet.
	Public string `json:"public,omitempty"`
}

// HostStatus is where a host of the app is reached: https://<host> for an
// http host, <host>:443 for a tcp host.
type HostStatus struct {
	Name    string `json:"name"`
	Address string `json:"address"`
	// Domain says how far the host's own name is (E-442).
	Domain *DomainStatus `json:"domain,omitempty"`
}

// CertificateStatus is the app's certificate for its own TLS (E-442).
type CertificateStatus struct {
	SecretName string `json:"secretName"`
	// Names are the names it is for: the cell name, then the live own
	// names.
	// +listType=atomic
	Names []string `json:"names"`
	// Ready once its Secret holds a certificate for these names.
	Ready   bool   `json:"ready"`
	Message string `json:"message,omitempty" said:"platform"`
}

// How far an app's own domain is (E-330).
const (
	DomainWaiting = "Waiting" // for DNS to point the name at the cell
	DomainIssuing = "Issuing" // its certificate
	DomainLive    = "Live"    // the app's address
)

// DomainStatus is one of the app's own names: the DNS record that points
// it at the cell, and how far it is.
type DomainStatus struct {
	Name string `json:"name"`
	// +kubebuilder:validation:Enum=Waiting;Issuing;Live
	State string `json:"state"`
	// Message says in plain words what holds the name up and what to do.
	Message string `json:"message,omitempty" said:"platform"`
	// Detail is the certificate authority's own words, while it fails.
	Detail string `json:"detail,omitempty"`
	// Answers are the addresses DNS answers for the name now, while it
	// waits for DNS; none while it has no record.
	// +listType=atomic
	Answers []string `json:"answers,omitempty"`
	// Record is the DNS record to set at the domain's provider; empty on a
	// cell that cannot serve the domain.
	Record *DNSRecord `json:"record,omitempty"`
	// Record6 is the AAAA record for the cell's IPv6 address, to set
	// beside Record; empty while the cell has none (E-435).
	Record6 *DNSRecord `json:"record6,omitempty"`
}

// ClientStatus is the login client of one of the app's own clients.
type ClientStatus struct {
	Name     string `json:"name"`
	ClientID string `json:"clientId"`
	// Issuer is where the client signs people in (OpenID Connect).
	Issuer string `json:"issuer"`
}

// DNSRecord is one record to set in DNS.
type DNSRecord struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
}

type LastBackup struct {
	Name string      `json:"name"`
	At   metav1.Time `json:"at"`
}

// +kubebuilder:object:root=true
type AppList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []App `json:"items"`
}

func init() {
	register(&App{}, &AppList{})
}
