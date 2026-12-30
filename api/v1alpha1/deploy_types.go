package v1alpha1

import (
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Deploy is one way an app arrives, from what a person dropped in the box to
// a running app (E-186): the API writes its spec, the operator its status.
// It never writes an App: every install and update is a ChangeRequest.
// Its singular is appdeploy: as deploy, kubectl would read deploy/<name>
// as this resource, not as a Deployment.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,singular=appdeploy
// +kubebuilder:printcolumn:name="Input",type=string,JSONPath=`.spec.input.kind`
// +kubebuilder:printcolumn:name="Stage",type=string,JSONPath=`.status.stage`
// +kubebuilder:printcolumn:name="App",type=string,JSONPath=`.status.app`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type Deploy struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   DeploySpec   `json:"spec"`
	Status DeployStatus `json:"status,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="self.input == oldSelf.input && self.requester == oldSelf.requester",message="input and requester are immutable; start a new deploy"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.start) || (has(self.start) && self.start == oldSelf.start)",message="a deploy starts once"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.cancelled) || !oldSelf.cancelled || (has(self.cancelled) && self.cancelled)",message="a cancelled deploy stays cancelled"
// +kubebuilder:validation:XValidation:rule="!has(self.start) || self.start.mode != 'personal' || self.start.owner == self.start.by",message="a personal deploy belongs to the person who starts it"
type DeploySpec struct {
	Input DeployInput `json:"input"`
	// +optional
	Answers Answers `json:"answers,omitzero"`
	// Requester is the person who dropped it in the box.
	Requester Requester `json:"requester"`
	// Start is set once, by the API, when a person with the right starts
	// it; for a personal deploy it is the decision (E-190).
	Start *DeployStart `json:"start,omitempty"`
	// Manifest is the App spec the packer (or a person) wrote for it,
	// checked by the API; it replaces what the rules found. Each new one
	// raises Revision.
	Manifest *apiextensionsv1.JSON `json:"manifest,omitempty"`
	// ManifestBy wrote Manifest: the packer's agent or a person.
	ManifestBy *Requester `json:"manifestBy,omitempty"`
	// +kubebuilder:validation:Maximum=5
	Revision  int32 `json:"revision,omitempty"`
	Cancelled bool  `json:"cancelled,omitempty"`
	// CancelledBy is the person who cancelled it; the operator stops the
	// packer's task in their name.
	CancelledBy string `json:"cancelledBy,omitempty"`
	// Updates says when the cell runs a Git deploy again by itself
	// (E-363); none: the app holds its version until a person runs it
	// again. A person changes it on the deploy its chain ends with.
	// +optional
	Updates *DeployUpdates `json:"updates,omitempty"`
	// Malware is an admin's decision to go on although its check found known
	// malicious packages (E-463).
	// +optional
	Malware *MalwareDecision `json:"malware,omitempty"`
	// Replace has the agent replace them in the source.
	// +optional
	Replace *SourceReplace `json:"replace,omitempty"`
	// Capabilities is what the packer read the app is for (E-464).
	// +optional
	Capabilities *AppCapabilities `json:"capabilities,omitempty"`
	// Adapts says its Git source is a changed copy of a project (E-497).
	// +optional
	Adapts *DeployAdapts `json:"adapts,omitempty"`
}

// DeployAdapts names the project a changed copy of its source comes from,
// and the version of it this run puts the changes on (E-497). The copy is
// the deploy's input; the platform only reads both repositories.
type DeployAdapts struct {
	// Project is the repository the copy comes from.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=500
	Project string `json:"project"`
	// Take is the project's version this run puts the changes on: a release
	// tag, or a commit when it follows a branch. Empty: the copy as it is.
	// +kubebuilder:validation:MaxLength=200
	// +optional
	Take string `json:"take,omitempty"`
	// Branch of the project to follow instead of its releases, for a
	// project that tags none.
	// +kubebuilder:validation:MaxLength=200
	// +optional
	Branch string `json:"branch,omitempty"`
	// Base is the project's version the copy started from, named by a
	// person when the two share no history, as after a download.
	// +kubebuilder:validation:MaxLength=200
	// +optional
	Base string `json:"base,omitempty"`
	// Through are the versions earlier runs put the changes on, oldest
	// first: a merge that collides with Take goes through them.
	// +kubebuilder:validation:MaxItems=20
	// +optional
	Through []string `json:"through,omitempty"`
	// Keeper looks after the changes; KeeperID is their account.
	// +kubebuilder:validation:MaxLength=200
	// +optional
	Keeper string `json:"keeper,omitempty"`
	// +kubebuilder:validation:MaxLength=100
	// +optional
	KeeperID string `json:"keeperID,omitempty"`
	// Newest is the project's newest version and Behind how many are newer
	// than the one that runs, as the API last saw them.
	// +kubebuilder:validation:MaxLength=200
	// +optional
	Newest string `json:"newest,omitempty"`
	// +optional
	Behind int32 `json:"behind,omitempty"`
	// Head is the copy's newest commit when it is newer than the one this
	// run read.
	// +kubebuilder:validation:MaxLength=64
	// +optional
	Head string `json:"head,omitempty"`
	// Off says a person went back to the original: once the app runs that
	// again, its source is no changed copy any more.
	// +optional
	Off bool `json:"off,omitempty"`
	// Original is the published image the app ran before it was pointed at
	// the copy; none: it was built from the project's source.
	// +optional
	Original *OriginalImage `json:"original,omitempty"`
}

// OriginalImage is how an app ran its project's published image.
type OriginalImage struct {
	// +kubebuilder:validation:MaxLength=300
	Repository string `json:"repository"`
	// +kubebuilder:validation:MaxLength=200
	// +optional
	Tag string `json:"tag,omitempty"`
	// +kubebuilder:validation:MaxLength=200
	Version string `json:"version"`
	// +optional
	Digest string `json:"digest,omitempty"`
}

// Whether a copy's changes fit the project's version (E-497): decided by
// Git, the build and a copy of the app, never by a model.
const (
	FitFits      = "Fits"
	FitCollides  = "Collides"
	FitUnrelated = "Unrelated" // the two share no history, and no Base is named
	FitBuild     = "BuildFails"
	FitCopy      = "CopyFails"
)

// DeployFit is how a copy's changes went onto the project's version. Made
// again from Copy, Project and Base it gives the same Tree.
type DeployFit struct {
	// +kubebuilder:validation:Enum=Fits;Collides;Unrelated;BuildFails;CopyFails
	Result string `json:"result"`
	// Version is the project's version the source is on: the one taken, or
	// the newest release the copy holds itself.
	Version string `json:"version,omitempty"`
	// Copy, Project and Base are the commits it was made of: the copy's, the
	// project's version, and what both started from.
	Copy    string `json:"copy"`
	Project string `json:"project,omitempty"`
	Base    string `json:"base,omitempty"`
	// BaseVersion names Base when it is a release.
	BaseVersion string `json:"baseVersion,omitempty"`
	Tree        string `json:"tree,omitempty"`
	// Steps is how many earlier versions the merge went through.
	Steps int32 `json:"steps,omitempty"`
	// Commits are the copy's own, newest first, at most 20 of CommitCount.
	Commits     []FitCommit `json:"commits,omitempty"`
	CommitCount int32       `json:"commitCount,omitempty"`
	// Files the copy changed, at most 50 of FileCount.
	Files     []string `json:"files,omitempty"`
	FileCount int32    `json:"fileCount,omitempty"`
	// Collisions are the files both changed in one place, at most 20 of
	// CollisionCount.
	Collisions     []FitCollision `json:"collisions,omitempty"`
	CollisionCount int32          `json:"collisionCount,omitempty"`
	// Security are the security holes (CVE, GHSA) the project's own commits
	// and change log name between the version that runs and this one.
	Security []string `json:"security,omitempty"`
	// Evidence is the end of the build's or the copy's log.
	Evidence string `json:"evidence,omitempty"`
	// Trial is the try on a copy of the app with its data.
	Trial *FitTrial `json:"trial,omitempty"`
}

type FitCommit struct {
	ID      string `json:"id"`
	Subject string `json:"subject"`
}

// FitCollision is a file Git cannot merge by itself.
type FitCollision struct {
	Path string `json:"path"`
	// Kind is Git's word for it: contents, modify/delete, rename/delete.
	Kind string `json:"kind,omitempty"`
	// Lines are the places in the copy's file, such as 120-134.
	Lines []string `json:"lines,omitempty"`
	// Ours and Theirs are the commits that changed it, newest first.
	Ours   []FitCommit `json:"ours,omitempty"`
	Theirs []FitCommit `json:"theirs,omitempty"`
}

// FitTrial is the try of an update on a copy of its app (E-318).
type FitTrial struct {
	// +kubebuilder:validation:Enum=Running;Passed;Failed;Skipped
	State   string      `json:"state"`
	Backup  string      `json:"backup,omitempty"`
	Message string      `json:"message,omitempty" said:"platform"`
	At      metav1.Time `json:"at"`
}

const (
	TrialRunning = "Running"
	TrialPassed  = "Passed"
	TrialFailed  = "Failed"
	TrialSkipped = "Skipped"
)

// AppCapabilities are the jobs an app does for the company (E-464), by the
// fixed list of internal/capability, which the API checks them against.
type AppCapabilities struct {
	// +kubebuilder:validation:MaxItems=8
	Picks []CapabilityPick `json:"picks"`
	// Gaps are jobs the list does not name.
	// +kubebuilder:validation:MaxItems=5
	// +optional
	Gaps []CapabilityGap `json:"gaps,omitempty"`
	// By is the agent that read it.
	By string      `json:"by"`
	At metav1.Time `json:"at"`
}

// CapabilityPick is a job of the list and the file of the source it rests
// on; none for an app known only by its image.
type CapabilityPick struct {
	// +kubebuilder:validation:MaxLength=40
	Capability string `json:"capability"`
	// +kubebuilder:validation:MaxLength=300
	// +optional
	File string `json:"file,omitempty"`
}

type CapabilityGap struct {
	// +kubebuilder:validation:MaxLength=160
	What string `json:"what"`
	// +kubebuilder:validation:MaxLength=300
	// +optional
	File string `json:"file,omitempty"`
}

// DeployUpdates is what a Git deploy follows in its repository (E-363).
type DeployUpdates struct {
	// Follow: commits runs it again on each new commit of its branch,
	// releases on each new release: a version tag above Since.
	// +kubebuilder:validation:Enum=commits;releases
	Follow string `json:"follow"`
	// Apply says whether an update of a company app from what it follows
	// applies itself (apply) or waits for an admin (wait); empty: as the
	// cell's update settings say (E-385). A personal app's always applies.
	// +kubebuilder:validation:Enum=apply;wait
	// +optional
	Apply string `json:"apply,omitempty"`
	// Since is the newest release when releases were switched on or last
	// taken; empty: the repository had none.
	// +kubebuilder:validation:MaxLength=200
	// +optional
	Since string `json:"since,omitempty"`
}

// What a Git deploy follows (E-363).
const (
	FollowCommits  = "commits"
	FollowReleases = "releases"
)

// MaxDeployRevisions is how many manifests a deploy takes (E-187). The
// spec.revision Maximum marker must match it: markers cannot name a
// constant.
const MaxDeployRevisions = 5

// DeployInput is what the person gave: a link, a file or a name.
// +kubebuilder:validation:XValidation:rule="self.kind in ['git', 'image'] ? has(self.url) : true",message="git and image need a url"
// +kubebuilder:validation:XValidation:rule="self.kind in ['compose', 'manifest'] ? has(self.text) : true",message="compose and manifest need the text"
// +kubebuilder:validation:XValidation:rule="self.kind != 'catalog' || has(self.catalog)",message="catalog needs the entry"
// +kubebuilder:validation:XValidation:rule="self.kind != 'app' || has(self.app)",message="app needs the personal app to share"
// +kubebuilder:validation:XValidation:rule="self.kind != 'upload' || has(self.source)",message="upload needs the uploaded source"
type DeployInput struct {
	// +kubebuilder:validation:Enum=git;image;compose;manifest;catalog;upload;app
	Kind string `json:"kind"`
	// URL is a Git repository (https or ssh) or an image reference.
	// +kubebuilder:validation:MaxLength=500
	URL string `json:"url,omitempty"`
	// Ref is a Git branch, tag or commit; empty: the default branch.
	// +kubebuilder:validation:MaxLength=200
	Ref string `json:"ref,omitempty"`
	// Path is the folder of the app inside the repository.
	// +kubebuilder:validation:MaxLength=200
	Path string `json:"path,omitempty"`
	// SignIn lets the fetch sign in with the cell's access to the
	// repository (E-499): a deploy an admin made or ran again, and the
	// cell's runs that follow it; nobody else's.
	SignIn bool `json:"signIn,omitempty"`
	// Text is a Compose file or a manifest.
	// +kubebuilder:validation:MaxLength=65536
	Text string `json:"text,omitempty"`
	// +kubebuilder:validation:MaxLength=63
	Catalog string `json:"catalog,omitempty"`
	// App is the personal app to share with the company (E-193).
	// +kubebuilder:validation:MaxLength=40
	App string `json:"app,omitempty"`
	// AppUID is App's uid when it was shared: an app that took its name
	// since is not shared by a run again.
	// +kubebuilder:validation:MaxLength=36
	AppUID string `json:"appUID,omitempty"`
	// Source is the uploaded source artifact (sources/<deploy>@digest).
	// +kubebuilder:validation:MaxLength=100
	Source string `json:"source,omitempty"`
	// From is the deploy whose upload this one reads again: a start
	// adjusted after the person looked at what it prepared (E-355).
	// +kubebuilder:validation:MaxLength=63
	// +optional
	From string `json:"from,omitempty"`
	// File is the name of the uploaded archive.
	// +kubebuilder:validation:MaxLength=200
	File string `json:"file,omitempty"`
}

// DeployStart is what the person decided when starting it.
type DeployStart struct {
	By string `json:"by"`
	// ByID is the account id of the person who started it: the task it
	// opens works for that account (E-234).
	// +optional
	ByID string      `json:"byID,omitempty"`
	At   metav1.Time `json:"at"`
	// Name is the app's name, which is also its subdomain.
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`
	Name string `json:"name"`
	// +kubebuilder:validation:Enum=personal;company
	Mode string `json:"mode"`
	// Owner of a personal app; the person who started it.
	Owner string `json:"owner,omitempty"`
	// Groups are who opens a company app: those an admin chose when they said
	// yes to a request (E-496); none leaves what the manifest says.
	// +kubebuilder:validation:MaxItems=32
	// +optional
	Groups []string `json:"groups,omitempty"`
	// Port overrides the port the rules found.
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=65535
	Port int32 `json:"port,omitempty"`
	// Follows is the deploy this one runs again (E-195): it updates the
	// app that deploy made, or installs it again when it is gone.
	// +kubebuilder:validation:MaxLength=63
	Follows string `json:"follows,omitempty"`
	// AppUID is the app a deploy run again updates, as the API found it at
	// the start; empty: the app was gone, and the deploy installs it.
	// +kubebuilder:validation:MaxLength=36
	AppUID string `json:"appUID,omitempty"`
	// Setup is what the person chose for the app (E-255).
	// +optional
	Setup *DeploySetup `json:"setup,omitempty"`
	// Assistant is true when an app started it for the person, not they
	// or their assistant: what its setup switched on is asked again (E-491).
	// +optional
	Assistant bool `json:"assistant,omitempty"`
	// ImageOnly updates the app's image and nothing else of it: an app
	// pointed at a changed copy of its source (E-498) keeps all it has.
	// +optional
	ImageOnly bool `json:"imageOnly,omitempty"`
	// Switch says the app came from elsewhere before (E-641). Now: this run
	// changes its source, and the app keeps its data, settings, addresses
	// and rights. Done: an earlier run did; later ones still keep the data
	// where the app has it.
	// +kubebuilder:validation:Enum=Now;Done
	// +optional
	Switch string `json:"switch,omitempty"`
	// Note is what the person who ran it again tells the packer: what to
	// do differently this time.
	// +kubebuilder:validation:MaxLength=2000
	// +optional
	Note string `json:"note,omitempty"`
}

// Where an app stands with a switch of its source (E-641).
const (
	SwitchNow  = "Now"
	SwitchDone = "Done"
)

// Answers are the keys of the wishes the owner of an own app decided
// (Wish, E-491). They come after the start, which itself never changes.
type Answers struct {
	// +kubebuilder:validation:MaxItems=64
	// +kubebuilder:validation:items:MaxLength=300
	// +optional
	Allowed []string `json:"allowed,omitempty"`
	// +kubebuilder:validation:MaxItems=64
	// +kubebuilder:validation:items:MaxLength=300
	// +optional
	Refused []string `json:"refused,omitempty"`
}

// Deciders by rule (E-190, E-192, E-205): a change recorded already
// decided by one of them names it as Approval.By. Only the API and the
// operator may record one (policy cell-change-approval), and the operator
// checks the change again before it runs.
const (
	// PolicyPersonal decides a person's own change to their personal app.
	PolicyPersonal = "policy:personal"
	// PolicyExpiry removes a personal app nobody used for 14 days.
	PolicyExpiry = "policy:expiry"
	// PolicyAutonomy decides an agent's change the operator can undo
	// (ChangeRequestSpec.AppliesItself).
	PolicyAutonomy = "policy:autonomy"
	// PolicyUpdates decides the operator's update of an app to the
	// catalog's version in the cell's update window (E-380).
	PolicyUpdates = "policy:updates"
	// PolicyRoom gives an app more room before a volume or its database runs
	// full (E-942).
	PolicyRoom = "policy:room"
	// PolicyReturn brings the mailboxes of a lost cell back into a new one
	// that has none yet (E-1861).
	PolicyReturn = "policy:return"
	// PolicySource decides a company app's update from the commits or
	// releases it follows when it takes only a new build and the app or the
	// cell lets those apply themselves (E-385).
	PolicySource = "policy:source"
	// PolicyMalware cuts an app that runs a known malicious package off from
	// the network, and puts it back after a false alarm (E-463).
	PolicyMalware = "policy:malware"
	// PolicySensor cuts an app off from the network that the sensor saw do
	// what no app does for its work, or that the agent judged malicious
	// (E-516). Only an admin puts it back.
	PolicySensor = "policy:sensor"
	// PolicyExclusive rejects the other options of an answer when a person
	// approves one (E-247): the task hears of the approved one alone.
	PolicyExclusive = "policy:exclusive"
	// PolicyRevised sets aside a change of a task that still waits for a
	// person when the task's agent proposes another for the same app in a
	// later run (E-527): the revision replaces it, and its reason names the
	// new change.
	PolicyRevised = "policy:revised"
	// PolicySettled takes back a change that still waits for a person when
	// the platform sees that the problem it was for is gone (E-841); its
	// reason says how it knows.
	PolicySettled = "policy:settled"
)

// SetAside tells whether a policy set the change aside for another, which
// is no verdict on it: its task hears nothing of it and its next change
// need not wait (E-247, E-527).
func (a Approval) SetAside() bool {
	return a.Decision == "Rejected" && (a.By == PolicyExclusive || a.By == PolicyRevised || a.By == PolicySettled)
}

// Stages of a deploy.
const (
	DeployQueued             = "Queued"
	DeployReading            = "Reading"
	DeployUnderstood         = "Understood"
	DeployWaitingForYou      = "WaitingForYou"
	DeployBuild              = "Build"
	DeployStartStage         = "Start"
	DeployTry                = "Try" // an update on a copy of its app (E-497)
	DeployCheck              = "Check"
	DeployReady              = "Ready"
	DeployWaitingForApproval = "WaitingForApproval"
	DeployFailed             = "Failed"
	DeployCancelled          = "Cancelled"
)

type DeployStatus struct {
	// +kubebuilder:validation:Enum=Queued;Reading;Understood;WaitingForYou;Build;Try;Start;Check;Ready;WaitingForApproval;Failed;Cancelled
	Stage string `json:"stage,omitempty"`
	// Summary says in one sentence what was found or what happens.
	Summary string `json:"summary,omitempty"`
	// Question is what only the person can answer.
	Question string `json:"question,omitempty"`
	// Asks are what an own app wants to reach that its owner has not
	// decided yet (E-491): the deploy waits for their yes or no.
	// +optional
	Asks []Wish `json:"asks,omitempty"`
	// Credentials are what the manifest asks the person to enter (E-199),
	// each with whether it is set; never a value.
	Credentials []DeployCredential `json:"credentials,omitempty"`
	// Name is the app name the platform proposes.
	Name     string          `json:"name,omitempty"`
	Source   *DeploySource   `json:"source,omitempty"`
	Detected *DeployDetected `json:"detected,omitempty"`
	// Manifest is the App spec that will be installed, image pinned.
	Manifest *apiextensionsv1.JSON `json:"manifest,omitempty"`
	// Image is the built or resolved image, repository:tag@digest.
	Image string `json:"image,omitempty"`
	// AwaitsImage is the image, repository:tag, that a run of what the app
	// follows (E-363) needs and its registry does not have yet, as while a
	// new release is still being built (E-637). It stays on a run that
	// failed for it: the commit watch takes the version again.
	// +optional
	AwaitsImage string `json:"awaitsImage,omitempty"`
	// AwaitsAI says that its next step is an agent's and the cell has no AI
	// yet (E-1870): it goes on by itself once there is one.
	// +optional
	AwaitsAI bool `json:"awaitsAI,omitempty"`
	// Task is the packer's task, when the rules could not finish it.
	Task string `json:"task,omitempty"`
	// Change is the latest change the deploy recorded.
	Change string `json:"change,omitempty"`
	// Revision is the manifest revision Change installs.
	Revision int32 `json:"revision,omitempty"`
	// From names what holds the manifest a deploy run again compares with
	// while no change of its own is in place, taken once from the deploy it
	// follows; one that ends with nothing to change names itself (E-195).
	From *DeployBase `json:"from,omitempty"`
	App  string      `json:"app,omitempty"`
	// AppUID is the app the deploy put in place, so a later app of the
	// name does not take it as its source.
	AppUID string `json:"appUID,omitempty"`
	URL    string `json:"url,omitempty"`
	// Job is the fetch or build Job that runs now.
	Job string `json:"job,omitempty"`
	// NeedsMemory is how much memory, in bytes, the step at work waits for
	// on the first machine; 0 while it waits for none (E-912).
	// +optional
	NeedsMemory int64 `json:"needsMemory,omitempty"`
	// BuildMemory is how much memory, in bytes, its build has to find before
	// it begins again, since it ran out of half as much (E-1259).
	// +optional
	BuildMemory int64 `json:"buildMemory,omitempty"`
	// BuildWaits is since when its build waits for memory or a backup.
	// +optional
	BuildWaits *metav1.Time `json:"buildWaits,omitempty"`
	// CutOff is how often a step of it was stopped from outside, for room or
	// by a power cut (E-1245), or got no answer from the part that builds
	// (E-1450), and began anew.
	// +optional
	CutOff int32 `json:"cutOff,omitempty"`
	// Malware is what the check of its packages found (E-463).
	// +optional
	Malware *MalwareCheck `json:"malware,omitempty"`
	// Fit is how the changes of a copied source went onto the project's
	// version (E-497).
	// +optional
	Fit *DeployFit `json:"fit,omitempty"`
	// HeldAt is the stage a find stopped it in; it goes on from there once
	// an admin decided, or the find is gone.
	// +optional
	HeldAt  string        `json:"heldAt,omitempty"`
	History []DeployEvent `json:"history,omitempty"`
}

type DeployCredential struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Set         bool   `json:"set,omitempty"`
	// Optional: the app installs without it (E-444).
	Optional bool `json:"optional,omitempty"`
}

// DeployBase names what holds the manifest a deploy run again compares
// with, so a deploy holds no copy of it (E-195).
type DeployBase struct {
	// Change is a change, its manifest the one it put in place.
	Change string `json:"change,omitempty"`
	// Deploy is a deploy run again that changed nothing, its status.manifest
	// what its app has.
	Deploy string `json:"deploy,omitempty"`
}

type DeploySource struct {
	Commit string `json:"commit,omitempty"`
	// Artifact is the source in the cell's registry, by digest.
	Artifact string `json:"artifact,omitempty"`
	// Edited: the agent's edits (spec.replace) are in it.
	// +optional
	Edited bool `json:"edited,omitempty"`
}

type DeployDetected struct {
	// +kubebuilder:validation:Enum=manifest;compose;dockerfile;language;image;catalog;app;unknown
	Kind string `json:"kind"`
	// Path is the file the decision rests on (Dockerfile, compose.yaml).
	Path string `json:"path,omitempty"`
	Port int32  `json:"port,omitempty"`
	// Platforms the image runs on, as os/arch.
	Platforms []string `json:"platforms,omitempty"`
	// Services of a Compose file.
	Services []string `json:"services,omitempty"`
	// Scan is what rules read in the whole source folder (E-316): the
	// packer starts from it, the console shows it.
	Scan *DeployScan `json:"scan,omitempty"`
}

// DeployScan indexes a fetched source (E-316): the files that say how the
// app runs, the services and variables they name, and what the app needs.
// It holds names and classes, and a variable's example only when neither
// its name nor its value is a secret's.
type DeployScan struct {
	Files     []ScanFile     `json:"files,omitempty"`
	Services  []ScanService  `json:"services,omitempty"`
	Variables []ScanVariable `json:"variables,omitempty"`
	// Needs the source points at: postgres, mysql, mariadb, mongodb,
	// redis, s3, mail, oidc, turn, sfu.
	Needs []string `json:"needs,omitempty"`
	// Partial: the scan stopped at a limit; listDeployFiles reads on.
	Partial bool `json:"partial,omitempty"`
}

type ScanFile struct {
	// Path in the source.
	Path string `json:"path"`
	// Kind: manifest, compose, dockerfile, env, appjson, blueprint,
	// procfile, chart, config, infra, kubernetes, build, proxy, script,
	// docs or language.
	Kind string `json:"kind"`
	// Images a Dockerfile builds from: its FROM lines without earlier
	// stages, at most eight.
	// +optional
	Images []string `json:"images,omitempty"`
}

// ScanService is a service of a Compose file.
type ScanService struct {
	File  string `json:"file"`
	Name  string `json:"name"`
	Image string `json:"image,omitempty"`
	// Build is the folder it builds from, when it builds.
	Build     string   `json:"build,omitempty"`
	Ports     []string `json:"ports,omitempty"`
	Volumes   []string `json:"volumes,omitempty"`
	DependsOn []string `json:"dependsOn,omitempty"`
	// Profiles the Compose file runs it with only: an optional part.
	// +optional
	Profiles []string `json:"profiles,omitempty"`
}

// ScanVariable is an environment variable the source names.
type ScanVariable struct {
	Name string `json:"name"`
	// Class is the rules' guess: secret (generate it), credential (a
	// person enters it), database, cache, bucket, mail, login, url, port
	// or setting.
	Class   string `json:"class"`
	Example string `json:"example,omitempty"`
	// Required: a Compose file demands it (${X:?}) or app.json does.
	Required bool `json:"required,omitempty"`
	// From are the files that name it, at most three.
	From []string `json:"from,omitempty"`
}

type DeployEvent struct {
	Stage string      `json:"stage"`
	At    metav1.Time `json:"at"`
	Note  string      `json:"note,omitempty" said:"mixed"`
}

// +kubebuilder:object:root=true
type DeployList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Deploy `json:"items"`
}

// Settle makes spec the app the deploy installs: its name and owner,
// whatever the manifest says. A personal app stays behind the cell login,
// open to its owner only (E-190); a company app opens to the groups an admin
// chose (E-496). It says what of the manifest an own app goes without.
func (s *DeployStart) Settle(spec *AppSpec) (left []string) {
	// A person's assistant comes from its switch alone (E-503).
	spec.Owner, spec.Access.Subdomain, spec.Assistant = s.Owner, s.Name, nil
	if s.Owner != "" {
		// Only its owner reaches it, through the cell login: no ports, no
		// other names (E-189), and of the cell's services only what Own
		// leaves it (E-492). Nor reach rules: who opens it and where it
		// connects is its owner's switch alone (E-491).
		spec.Access.Groups, spec.Access.Ports, spec.Access.Hosts, spec.Access.Domain, spec.Access.Aliases, spec.Rules = nil, nil, nil, "", nil, nil
		left = spec.Needs.Own()
		spec.Access.Auth.Mode = "proxy"
	} else if d := spec.Needs.Database; d != nil && d.CopyOf != nil {
		// A company app starts with its own data, not a copy (E-493).
		c := *d
		c.CopyOf = nil
		spec.Needs.Database = &c
	}
	if s.Owner == "" && len(s.Groups) > 0 {
		spec.Access.Groups = s.Groups
		if spec.Access.Auth.Mode == "none" {
			// Nobody checks a group without a login.
			spec.Access.Auth.Mode = "proxy"
		}
	}
	return left
}

func init() {
	register(&Deploy{}, &DeployList{})
}
