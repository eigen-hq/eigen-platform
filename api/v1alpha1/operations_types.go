package v1alpha1

import (
	"bytes"
	"cmp"
	"encoding/json"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	jsonpatch "github.com/evanphx/json-patch/v5"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Lifecycle of Backup, Restore, ChangeRequest and Task.
// +kubebuilder:validation:Enum=Pending;WaitingForApproval;WaitingForInput;Running;Completed;Failed;Succeeded;RolledBack;Rejected
type RunPhase string

const (
	RunPending            RunPhase = "Pending"
	RunWaitingForApproval RunPhase = "WaitingForApproval"
	RunWaitingForInput    RunPhase = "WaitingForInput"
	RunRunning            RunPhase = "Running"
	RunCompleted          RunPhase = "Completed"
	RunFailed             RunPhase = "Failed"
	RunSucceeded          RunPhase = "Succeeded"
	RunRolledBack         RunPhase = "RolledBack"
	RunRejected           RunPhase = "Rejected"
)

// Ended tells whether a ChangeRequest in phase p is over: it applied,
// failed, rolled back or was rejected.
func (p RunPhase) Ended() bool {
	switch p {
	case RunSucceeded, RunFailed, RunRolledBack, RunRejected:
		return true
	}
	return false
}

// Backup is one backup of an app outside the cell: its database (base
// backup in the object store, WAL archived continuously) and its volumes
// (restic snapshot tagged with the backup name and database backup).
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster
// +kubebuilder:printcolumn:name="App",type=string,JSONPath=`.spec.app`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Completed",type=date,JSONPath=`.status.completedAt`
type Backup struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   BackupSpec   `json:"spec"`
	Status BackupStatus `json:"status,omitempty"`
}

type BackupSpec struct {
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="app is immutable"
	App string `json:"app"`
	// Reason: scheduled, manual, pre-change or a free text.
	Reason string `json:"reason,omitempty"`
	// Keep keeps the backup beyond the retention until it is released
	// (E-403). The status says what of it is kept in the target.
	Keep bool `json:"keep,omitempty"`
}

type BackupStatus struct {
	Phase       RunPhase     `json:"phase,omitempty"`
	Message     string       `json:"message,omitempty"`
	StartedAt   *metav1.Time `json:"startedAt,omitempty"`
	CompletedAt *metav1.Time `json:"completedAt,omitempty"`
	// Database is set when the app has a database.
	Database *DatabaseBackup `json:"database,omitempty"`
	// Volumes is the restic snapshot of the app's volumes.
	VolumesSnapshot string `json:"volumesSnapshot,omitempty"`
	// Claims are the volumes in the snapshot.
	Claims []string `json:"claims,omitempty"`
	// ClaimsRecorded is true when Claims is the complete list (also when
	// empty); older backups did not record their volumes.
	ClaimsRecorded bool `json:"claimsRecorded,omitempty"`
	// Bucket is true when the snapshot holds the objects of the app's
	// bucket (E-300).
	Bucket bool `json:"bucket,omitempty"`
	// Dump names the engine (mariadb or mysql) of the app's database whose
	// dump the snapshot holds (E-301).
	Dump string `json:"dump,omitempty"`
	// Keys is true when the snapshot holds the app's keys: its generated
	// secrets and passwords and what people entered for it, without which a
	// new cell may not open its data (E-501).
	Keys bool `json:"keys,omitempty"`
	// Hooks are how the app's backup hooks went, in the order they ran
	// (E-402).
	Hooks []HookResult `json:"hooks,omitempty"`
	// KeptVolumes: the snapshot is on the app's list of kept backups in
	// the target, which a cell that comes after reads too (E-403).
	KeptVolumes bool `json:"keptVolumes,omitempty"`
	// KeptDatabase: the base backup carries barman's keep annotation.
	KeptDatabase bool `json:"keptDatabase,omitempty"`
	// KeepMessage says why the last mark of the keep in the target failed.
	KeepMessage string `json:"keepMessage,omitempty"`
}

// Kept tells whether the backup is kept in the target as asked: its
// snapshot on the list, its base backup annotated (E-403).
func (b *Backup) Kept() bool {
	return b.Spec.Keep && b.Status.KeptVolumes && (b.Status.Database == nil || b.Status.KeptDatabase)
}

// HookResult is how one backup hook went (E-402).
type HookResult struct {
	Name string `json:"name"`
	When string `json:"when"`
	// Phase: Succeeded, Failed, or Skipped while no pod of the app runs
	// its container.
	Phase string `json:"phase"`
	// Message says why it failed or was skipped: an exit code, a timeout.
	// The command's output is not kept: it may hold a secret.
	Message string      `json:"message,omitempty"`
	At      metav1.Time `json:"at"`
}

// NewestCompleted is the app's backup that completed last, if any.
func NewestCompleted(backups []Backup, app string) *Backup {
	var last *Backup
	for i := range backups {
		b := &backups[i]
		if b.Spec.App == app && b.Status.Phase == RunCompleted && b.Status.CompletedAt != nil &&
			(last == nil || b.Status.CompletedAt.After(last.Status.CompletedAt.Time)) {
			last = b
		}
	}
	return last
}

type DatabaseBackup struct {
	// ServerName is the archive the backup and its WAL live in.
	ServerName string `json:"serverName"`
	BackupID   string `json:"backupId,omitempty"`
}

// +kubebuilder:object:root=true
type BackupList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Backup `json:"items"`
}

// Restore brings an app back to the state of a backup: it stops the app,
// restores its volumes and database, and starts it again. The backup is
// found by name in the object store, so a fresh cell can restore too.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster
// +kubebuilder:printcolumn:name="App",type=string,JSONPath=`.spec.app`
// +kubebuilder:printcolumn:name="Backup",type=string,JSONPath=`.spec.backup`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
type Restore struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   RestoreSpec   `json:"spec"`
	Status RestoreStatus `json:"status,omitempty"`
}

type RestoreSpec struct {
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="app is immutable"
	App string `json:"app"`
	// Backup name, or "latest" for the newest backup of the app.
	// +kubebuilder:default=latest
	Backup string `json:"backup,omitempty"`
	// Change names the ChangeRequest this restore rolls back; it then runs
	// under that change's hold on the app.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="change is immutable"
	Change string `json:"change,omitempty"`
	// Machine names a machine declared gone: the restore brings back only
	// the volumes whose only copy was on it, and the database only if its
	// volume was there. The app keeps all else as it is.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="machine is immutable"
	Machine string `json:"machine,omitempty"`
	// Export names the folder of an export (E-507) under exports/ of the
	// backup target: the restore fills the app from its part there instead
	// of a backup (E-508). Backup is then ignored.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="export is immutable"
	Export string `json:"export,omitempty"`
	// At brings back only the app's PostgreSQL database, as it was at this
	// moment, from Backup's base backup and the WAL archive after it
	// (E-534). The volumes, bucket and keys stay as they are.
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="at is immutable"
	At *metav1.Time `json:"at,omitempty"`
}

// LostClaim is a volume claim of the app whose only copy was on a machine
// declared gone, as it was: the restore makes it again from this.
type LostClaim struct {
	Name            string                           `json:"name"`
	UID             string                           `json:"uid"`
	Labels          map[string]string                `json:"labels,omitempty"`
	Annotations     map[string]string                `json:"annotations,omitempty"`
	OwnerReferences []metav1.OwnerReference          `json:"ownerReferences,omitempty"`
	Spec            corev1.PersistentVolumeClaimSpec `json:"spec"`
}

type RestoreStatus struct {
	Phase       RunPhase     `json:"phase,omitempty"`
	Message     string       `json:"message,omitempty"`
	StartedAt   *metav1.Time `json:"startedAt,omitempty"`
	CompletedAt *metav1.Time `json:"completedAt,omitempty"`
	// Blocked: the cell failed the restore (no room, a volume that did not
	// attach, a chart that did not deploy), not the backup (E-476).
	Blocked bool `json:"blocked,omitempty"`
	// Step is the current step: lookup, check, stop, volumes, database, start.
	Step string `json:"step,omitempty"`
	// Resolved is what the backup name pointed to in the object store.
	Resolved *ResolvedBackup `json:"resolved,omitempty"`
	// Replicas of the app's workloads before it was stopped.
	Replicas map[string]int32 `json:"replicas,omitempty"`
	// AppUID binds the restore to the app it started on.
	AppUID string `json:"appUID,omitempty"`
	// AppStartedAt is when the restore started the app again; its after
	// hooks (E-402) wait for it from then.
	AppStartedAt *metav1.Time `json:"appStartedAt,omitempty"`
	// PrepareFrom is when the restore began to wait for the operator to
	// prepare the app for its spec (step start); it waits a limited time.
	PrepareFrom *metav1.Time `json:"prepareFrom,omitempty"`
	// Hooks are how the app's after hooks went once it ran again.
	Hooks []HookResult `json:"hooks,omitempty"`
	// Lost and LostDatabase are what a restore for a machine declared gone
	// brings back: volume claims, and whether the database's volume.
	Lost         []LostClaim `json:"lost,omitempty"`
	LostDatabase bool        `json:"lostDatabase,omitempty"`
}

type ResolvedBackup struct {
	Backup          string          `json:"backup"`
	VolumesSnapshot string          `json:"volumesSnapshot,omitempty"`
	Database        *DatabaseBackup `json:"database,omitempty"`
	// Claims in the snapshot, complete if ClaimsRecorded.
	Claims         []string `json:"claims,omitempty"`
	ClaimsRecorded bool     `json:"claimsRecorded,omitempty"`
	// Bucket: the snapshot holds the objects of the app's bucket.
	Bucket bool `json:"bucket,omitempty"`
	// Dump: the engine of the database whose dump the snapshot holds.
	Dump string `json:"dump,omitempty"`
	// Keys: the snapshot holds the app's keys.
	Keys bool `json:"keys,omitempty"`
}

// +kubebuilder:object:root=true
type RestoreList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Restore `json:"items"`
}

// ChangeRequest is a proposed or executed change to an app: who wants it,
// why, the diff, and what happened. All ChangeRequests together are the
// change log. An approved change runs as backup, change, health check and,
// on failure, rollback to the backup.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=cr
// +kubebuilder:printcolumn:name="App",type=string,JSONPath=`.spec.app`
// +kubebuilder:printcolumn:name="Requester",type=string,JSONPath=`.spec.requester.name`
// Its backup and rollback are named <name>-pre and <name>-rollback.
// +kubebuilder:validation:XValidation:rule="size(self.metadata.name) <= 244",message="name must be at most 244 characters"
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type ChangeRequest struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ChangeRequestSpec   `json:"spec"`
	Status ChangeRequestStatus `json:"status,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="!has(oldSelf.patch) || self.patch == oldSelf.patch || (self.action == 'update' && !has(oldSelf.approval.decision) && has(self.approval.decision) && self.approval.decision == 'Approved')",message="patch changes only in the approval of an update"
// +kubebuilder:validation:XValidation:rule="has(self.proposed) == has(oldSelf.proposed) ? (!has(self.proposed) || self.proposed == oldSelf.proposed) : (has(self.proposed) && has(oldSelf.patch) && self.patch != oldSelf.patch)",message="proposed is set with the edit of a patch, then kept"
// +kubebuilder:validation:XValidation:rule="self.action == oldSelf.action",message="action is immutable"
// +kubebuilder:validation:XValidation:rule="has(self.replace) == has(oldSelf.replace) && (!has(self.replace) || self.replace == oldSelf.replace)",message="replace is immutable"
// +kubebuilder:validation:XValidation:rule="has(self.backup) == has(oldSelf.backup) && (!has(self.backup) || self.backup == oldSelf.backup)",message="backup is immutable"
// +kubebuilder:validation:XValidation:rule="(has(self.deleteData) && self.deleteData) == (has(oldSelf.deleteData) && oldSelf.deleteData)",message="deleteData is immutable"
// +kubebuilder:validation:XValidation:rule="self.action in ['remove', 'restore', 'restart', 'isolate', 'reconnect', 'command', 'direct', 'call', 'password'] || has(self.patch)",message="install and update need a patch"
// +kubebuilder:validation:XValidation:rule="(self.action == 'direct') == has(self.direct)",message="a direct access names what it reaches, and only a direct access does"
// +kubebuilder:validation:XValidation:rule="has(self.direct) == has(oldSelf.direct) && (!has(self.direct) || self.direct == oldSelf.direct)",message="direct is immutable"
// +kubebuilder:validation:XValidation:rule="self.action != 'direct' || has(self.reason) && size(self.reason) > 0",message="a direct access says why the app's own ways cannot do it"
// +kubebuilder:validation:XValidation:rule="(self.action == 'command') == has(self.command)",message="a command change names the command, and only a command change does"
// +kubebuilder:validation:XValidation:rule="has(self.command) == has(oldSelf.command) && (!has(self.command) || self.command == oldSelf.command)",message="command is immutable"
// +kubebuilder:validation:XValidation:rule="(self.action == 'call') == has(self.call)",message="a call change names the call, and only a call change does"
// +kubebuilder:validation:XValidation:rule="has(self.call) == has(oldSelf.call) && (!has(self.call) || self.call == oldSelf.call)",message="call is immutable"
// +kubebuilder:validation:XValidation:rule="!(self.action in ['restart', 'isolate', 'reconnect', 'command', 'direct', 'call', 'password']) || !has(self.patch)",message="restart, isolate, reconnect, command, direct, call and password take no patch"
// +kubebuilder:validation:XValidation:rule="self.action == 'restore' || !has(self.backup)",message="backup is only for action restore"
// +kubebuilder:validation:XValidation:rule="has(self.at) == has(oldSelf.at) && (!has(self.at) || self.at == oldSelf.at)",message="at is immutable"
// +kubebuilder:validation:XValidation:rule="self.action == 'restore' || !has(self.at)",message="at is only for action restore"
// +kubebuilder:validation:XValidation:rule="self.action != 'restore' || (has(self.backup) && size(self.backup) > 0 && self.backup != 'latest')",message="restore needs the name of a backup"
// +kubebuilder:validation:XValidation:rule="self.action == 'remove' || !has(self.deleteData) || !self.deleteData",message="deleteData is only for action remove"
// +kubebuilder:validation:XValidation:rule="has(self.accepts) == has(oldSelf.accepts) && (!has(self.accepts) || self.accepts == oldSelf.accepts)",message="accepts is immutable"
// +kubebuilder:validation:XValidation:rule="self.action == 'reconnect' || !has(self.accepts)",message="accepts is only for action reconnect"
// +kubebuilder:validation:XValidation:rule="has(self.task) == has(oldSelf.task) && (!has(self.task) || self.task == oldSelf.task)",message="task is immutable"
// +kubebuilder:validation:XValidation:rule="!has(oldSelf.approval.decision) || (has(self.checks) == has(oldSelf.checks) && (!has(self.checks) || self.checks == oldSelf.checks))",message="checks change only until the change is decided"
// +kubebuilder:validation:XValidation:rule="self.action in ['update', 'install', 'restart'] || !has(self.checks)",message="checks are only for update, install and restart"
type ChangeRequestSpec struct {
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="app is immutable"
	App string `json:"app"`
	// Action: update applies Patch as a JSON merge patch on the App spec;
	// install creates the app with Patch as its spec; remove deletes the
	// app; restore brings back the data of Backup; restart rolls out new
	// pods of the app's workloads, spec and data unchanged; isolate cuts the
	// app off from the network and then takes a backup, and reconnect puts it
	// back (E-463); command runs one of the app's admin commands (E-531);
	// direct reaches the app's files or database past the app, the last
	// resort in an emergency (E-536); call records an agent's call inside
	// the app that a rule an admin gave the app let run by itself (E-608);
	// password gives the app's own admin a new password (E-635).
	// +kubebuilder:validation:Enum=update;install;remove;restore;restart;isolate;reconnect;command;direct;call;password
	// +kubebuilder:default=update
	Action string `json:"action,omitempty"`
	// Backup to restore (action restore), by name: approvers see what comes
	// back, and the change's own backup cannot be mistaken for "latest".
	Backup string `json:"backup,omitempty"`
	// At (action restore) brings back only the app's PostgreSQL database,
	// as it was at this moment: Backup is then the base backup it starts
	// from, replayed from the WAL archive up to At (E-534).
	At *metav1.Time `json:"at,omitempty"`
	// Path (action restore) brings back one file of Backup, as the backup
	// holds it: its volume, then the path in the volume. It comes back next
	// to the original and overwrites nothing; the app runs on (E-570).
	Path string `json:"path,omitempty"`
	// DeleteData (action remove) also deletes the data the app leaves in
	// the cell: volumes, database and secrets. Its backups stay.
	DeleteData bool `json:"deleteData,omitempty"`
	// Command (action command) is one of the app's admin commands with its
	// arguments (E-531). The operator reads the command from the app's
	// manifest as it is when the change runs.
	Command *ChangeCommand `json:"command,omitempty"`
	// Direct (action direct) reaches the app's files or database past the
	// app (E-536).
	Direct *ChangeDirect `json:"direct,omitempty"`
	// Call (action call) is an agent's call inside the app that a rule of
	// the app let run by itself (E-608). The platform API sends it as the
	// task's person and writes how it went on the change
	// (AnnotationCallOutcome); the operator only records that.
	Call      *AppCall  `json:"call,omitempty"`
	Requester Requester `json:"requester"`
	// Task an agent proposed the change in (its steps lead up to it).
	Task   string `json:"task,omitempty"`
	Reason string `json:"reason,omitempty"`
	// +kubebuilder:validation:Enum=low;medium;high
	// +kubebuilder:default=medium
	Risk string `json:"risk,omitempty"`
	// Patch is a JSON merge patch on the App spec (install: the spec).
	// +kubebuilder:pruning:PreserveUnknownFields
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:Type=object
	Patch *apiextensionsv1.JSON `json:"patch,omitempty"`
	// Proposed is the patch as it was proposed, kept when the person who
	// approved the update edited it in the same write (E-527): the change
	// log shows who changed what.
	// +kubebuilder:pruning:PreserveUnknownFields
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:Type=object
	Proposed *apiextensionsv1.JSON `json:"proposed,omitempty"`
	// Manifest is the whole app spec a deploy's update puts in place, which
	// later deploys of the app compare with (E-195); an install's is its
	// Patch.
	// +kubebuilder:pruning:PreserveUnknownFields
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:Type=object
	Manifest *apiextensionsv1.JSON `json:"manifest,omitempty"`
	// Replace is the whole app spec a deploy's update writes instead of
	// applying Patch, when the update sets a null, which a merge patch
	// cannot write (E-195). The update pins the app's generation, so no
	// edit since is lost.
	// +kubebuilder:pruning:PreserveUnknownFields
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:Type=object
	Replace *apiextensionsv1.JSON `json:"replace,omitempty"`
	// Approval is required before anything changes. Only the platform API
	// decides, in a call of its own or by a policy when it records the
	// change (E-95), and records who decided (admission policy
	// cell-change-approval).
	// +kubebuilder:default={"required":true}
	Approval Approval `json:"approval,omitempty"`
	// Checks the app must pass once it is healthy with the change (E-108).
	// +kubebuilder:validation:MaxItems=8
	Checks []Check `json:"checks,omitempty"`
	// Accepts (action reconnect) are the keys of the malicious packages the
	// admin lets run, as a false alarm (E-463).
	// +kubebuilder:validation:MaxItems=200
	// +kubebuilder:validation:items:MaxLength=500
	// +optional
	Accepts []string `json:"accepts,omitempty"`
}

// ChangeCommand is a command a change runs in the app's container
// (E-531): one an agent found out from the app's docs and help (argv), or
// the help of the app's CLI (help).
// +kubebuilder:validation:XValidation:rule="has(self.argv) != has(self.help)",message="a command is exactly one of argv or help"
// +kubebuilder:validation:XValidation:rule="!has(self.help) || self.effect == 'read' && !has(self.trusted)",message="reading help only reads"
// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="command is immutable"
type ChangeCommand struct {
	// Argv is a command found out, run as given: no shell.
	// +kubebuilder:validation:MaxItems=32
	// +kubebuilder:validation:items:MaxLength=1000
	// +optional
	Argv []string `json:"argv,omitempty"`
	// Help are the words of the app's CLI and its subcommands whose help is
	// read: the operator runs the program with --help right after it.
	// +kubebuilder:validation:MaxItems=6
	// +kubebuilder:validation:items:Pattern=`^[A-Za-z0-9/][A-Za-z0-9/:._@=+-]*$`
	// +kubebuilder:validation:items:MaxLength=200
	// +optional
	Help []string `json:"help,omitempty"`
	// Container runs it; default app.
	// +kubebuilder:validation:Pattern=`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`
	// +kubebuilder:validation:MaxLength=63
	// +optional
	Container string `json:"container,omitempty"`
	// User runs it as this user of the container, through runuser; default
	// the container's own.
	// +kubebuilder:validation:Pattern=`^[a-z_][a-z0-9_-]*$`
	// +kubebuilder:validation:MaxLength=32
	// +optional
	User string `json:"user,omitempty"`
	// Trusted says that a rule of the app lets it run by itself; Effect is
	// then the rule's. The operator checks the rule again before it runs.
	// +optional
	Trusted bool `json:"trusted,omitempty"`
	// Effect is what the agent expects for argv, which decides nothing, or
	// the rule's for a trusted one; read for help.
	// +kubebuilder:validation:Enum=read;add;change;delete
	Effect string `json:"effect"`
}

// ByItself tells a command that runs without a person deciding (E-531):
// the help of a CLI, or one an admin's rule covers. An agent's word on a
// command it found out counts for nothing.
func (c *ChangeCommand) ByItself() bool {
	return c != nil && (len(c.Help) > 0 || c.Trusted)
}

// Quiet tells a command that changes nothing or only adds, as far as an
// admin said: it needs no backup and has nothing to roll back.
func (c *ChangeCommand) Quiet() bool {
	return c != nil && (len(c.Help) > 0 || c.Trusted && (c.Effect == EffectRead || c.Effect == EffectAdd))
}

// Reads tells a command that changes nothing, as far as an admin said.
func (c *ChangeCommand) Reads() bool {
	return c != nil && (len(c.Help) > 0 || c.Trusted && c.Effect == EffectRead)
}

// Openable are the words of a command found out an admin's yes may open
// in a rule: every word but the program that is a plain value. nil when it
// offers no rule (help, or one a rule covers already).
func (c *ChangeCommand) Openable() []int32 {
	if c == nil || c.Trusted || len(c.Argv) == 0 {
		return nil
	}
	open := []int32{}
	for i, w := range c.Argv[1:] {
		if plainValue.MatchString(w) {
			open = append(open, int32(i+1))
		}
	}
	return open
}

// Rule is the rule an admin's yes on the command makes with the words they
// opened: every other word stays as approved (E-531).
func (c *ChangeCommand) Rule(open []int32) (CommandRule, bool) {
	can := c.Openable()
	if can == nil || slices.ContainsFunc(open, func(i int32) bool { return !slices.Contains(can, i) }) {
		return CommandRule{}, false
	}
	open = slices.Compact(slices.Sorted(slices.Values(open)))
	if len(open) == 0 {
		open = nil
	}
	return CommandRule{Argv: slices.Clone(c.Argv), Open: open, Container: c.Container, User: c.User, Effect: c.Effect}, true
}

// plainArg is an argument a person reads as it is, without quotes.
var plainArg = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// ArgvText is argv as a person reads it before it runs, whole: any argument
// but plain ASCII is quoted, and what is not ASCII shows as its escape, so
// where one ends and what it holds both show.
func ArgvText(argv []string) string {
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = a
		if !plainArg.MatchString(a) {
			out[i] = strconv.QuoteToASCII(a)
		}
	}
	return strings.Join(out, " ")
}

// Says is the command as a person reads it.
func (c *ChangeCommand) Says() string {
	if len(c.Help) > 0 {
		return "the help of " + strings.Join(c.Help, " ")
	}
	return ArgvText(c.Argv)
}

// What a direct access does (E-536).
const (
	DirectList  = "list"
	DirectRead  = "read"
	DirectEdit  = "edit"
	DirectQuery = "query"
	DirectSQL   = "sql"
)

// ChangeDirect is direct access to an app's files or database, past the
// app's own API, CLI and tools (E-536): the last resort when those cannot
// do it, as when the app does not start. An admin approves each one.
// +kubebuilder:validation:XValidation:rule="(self.kind in ['list', 'read', 'edit']) == has(self.path)",message="list, read and edit name a path, query and sql none"
// +kubebuilder:validation:XValidation:rule="(self.kind == 'edit') == has(self.edits)",message="edit names its edits, and only edit does"
// +kubebuilder:validation:XValidation:rule="(self.kind in ['query', 'sql']) == has(self.sql)",message="query and sql name their SQL, and only they do"
type ChangeDirect struct {
	// Kind: list a folder, read a file or edit one on a volume of the app;
	// query (one statement that only reads) or sql (may write) in the
	// app's own database (PostgreSQL, MariaDB or MySQL).
	// +kubebuilder:validation:Enum=list;read;edit;query;sql
	Kind string `json:"kind"`
	// Path of the folder or file as the app's containers see it, on one of
	// its volumes.
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Path string `json:"path,omitempty"`
	// Edits replace text in the file, in order: each old text occurs
	// exactly once in the file as it is when the change runs.
	// +kubebuilder:validation:MinItems=1
	// +kubebuilder:validation:MaxItems=10
	// +optional
	Edits []FileEdit `json:"edits,omitempty"`
	// SQL runs in the app's own database as the app's own role or login.
	// +kubebuilder:validation:MaxLength=20000
	// +optional
	SQL string `json:"sql,omitempty"`
}

// FileEdit replaces Old with New in a file.
type FileEdit struct {
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=8000
	Old string `json:"old"`
	// +kubebuilder:validation:MaxLength=8000
	New string `json:"new"`
}

// Reads tells a direct access that changes nothing: the platform makes
// sure of it (a read-only volume, a read-only transaction).
func (d *ChangeDirect) Reads() bool {
	return d != nil && (d.Kind == DirectList || d.Kind == DirectRead || d.Kind == DirectQuery)
}

// Says is the direct access as a person reads it.
func (d *ChangeDirect) Says() string {
	switch d.Kind {
	case DirectList:
		return "list the folder " + d.Path
	case DirectRead:
		return "read the file " + d.Path
	case DirectEdit:
		n := "1 edit"
		if len(d.Edits) != 1 {
			n = strconv.Itoa(len(d.Edits)) + " edits"
		}
		return "edit the file " + d.Path + " (" + n + ")"
	case DirectQuery:
		return "read the database: " + d.SQL
	}
	return "change the database: " + d.SQL
}

// FollowTask is status.followedBy of a change its task hears the news of
// (E-109).
const FollowTask = "Task"

// AppliesItself tells whether the change is one an agent may make without
// a person (E-95, E-205, E-237): a restart; an update to another version,
// with other resources or with other env and files, which the operator's
// snapshot and rollback bring back (NeedsPerson holds the configuration to
// what the app marks safe); or an install, which a remove undoes (the API
// holds it to the catalog). Anything else, and anything it cannot read,
// waits for a person.
func (s ChangeRequestSpec) AppliesItself() bool {
	if s.Replace != nil || s.Manifest != nil {
		return false
	}
	switch s.Action {
	case "restart":
		return s.Patch == nil
	case "command":
		return s.Patch == nil && s.Command.ByItself()
	case "call":
		// Only a call a rule covers is recorded as a change (E-608).
		return s.Patch == nil && s.Call != nil
	case "install":
		// An app that reaches people's mailboxes (E-446) or other apps'
		// tools in their names (E-529), or comes with rules for commands
		// (E-531), waits for a person.
		var spec AppSpec
		return s.Patch != nil && json.Unmarshal(s.Patch.Raw, &spec) == nil && !spec.Needs.Mailboxes && len(spec.Access.AppTools) == 0 && len(spec.CommandRules) == 0
	case "update":
		// Also with checks (E-460): one that fails puts the spec back and
		// leaves the data, and NeedsPerson holds a change the data may not
		// survive.
		// A new reach only: NeedsPerson lets it apply itself while it
		// narrows (E-528).
		_, reach := reachOnly(s.Patch)
		return s.Patch != nil && (patchWithin(s.Patch.Raw, selfApplying) || reach || edgeOnly(s.Patch))
	}
	return false
}

// Next is the spec the change writes on app (nil for an install), exactly
// as the change controller makes it: the whole spec of an install or a
// replace, else the merge patch on the app's spec, each read by
// encoding/json. ok is false for a change that writes no spec.
func (s ChangeRequestSpec) Next(app *App) (next AppSpec, ok bool, err error) {
	switch {
	case s.Replace != nil:
		err = json.Unmarshal(s.Replace.Raw, &next)
	case s.Patch == nil:
		return next, false, nil
	case s.Action == "install" || app == nil:
		err = json.Unmarshal(s.Patch.Raw, &next)
	default:
		var base, merged []byte
		if base, err = json.Marshal(app.Spec); err == nil {
			if merged, err = jsonpatch.MergePatch(base, s.Patch.Raw); err == nil {
				err = json.Unmarshal(merged, &next)
			}
		}
	}
	return next, true, err
}

// BuildOnly says why change s does more to app than take a new build of
// it, "" when it only does that: another version, its digests,
// architectures and image tag, as a deploy run again writes them (E-385).
func (s ChangeRequestSpec) BuildOnly(app *App) string {
	if s.Action != "update" || app == nil {
		return "it is no update of an installed app"
	}
	next, ok, err := s.Next(app)
	if !ok || err != nil {
		return "the spec it writes cannot be read"
	}
	var cur AppSpec
	if b, err := json.Marshal(app.Spec); err != nil || json.Unmarshal(b, &cur) != nil {
		return "the app's spec cannot be read"
	}
	next.Version, next.Digests, next.Architectures = cur.Version, cur.Digests, cur.Architectures
	if next.Source.Image != nil && cur.Source.Image != nil {
		next.Source.Image.Tag = cur.Source.Image.Tag
	}
	a, err1 := json.Marshal(cur)
	b, err2 := json.Marshal(next)
	if err1 != nil || err2 != nil || !bytes.Equal(a, b) {
		return "it changes more than the app's build"
	}
	return ""
}

// ForAdmin says why the owner of personal app (nil for an install) may not
// decide the change alone, "" when they may. Their own app is theirs to
// change, new outbound ports and a grown volume too (E-381, E-383), except
// port 25: mail an app sends straight to the internet speaks for the cell's
// address, and spam lands it on block lists for everyone. A new or moved
// address in the company's own network reaches what others keep there
// (E-419). An app cut off from the network for a malicious package comes
// back only by an admin (E-463). A spec it cannot read is for an admin.
func (s ChangeRequestSpec) ForAdmin(app *App) string {
	switch s.Action {
	case "reconnect":
		return "it puts an app with a malicious package back on the network"
	case "direct":
		return "it reaches the app's data past the app's own sign-in and rights"
	}
	var cur AppSpec
	if app != nil {
		cur = app.Spec
	}
	next, ok, err := s.Next(app)
	switch {
	case !ok:
		return ""
	case err != nil:
		return "the spec it writes cannot be read"
	}
	if smtp := func(o Outbound) bool {
		return o.Address == "" && (o.Port == 0 || o.Port == 25 && o.Protocol != corev1.ProtocolUDP)
	}; slices.ContainsFunc(next.Needs.Outbound, smtp) && !slices.ContainsFunc(cur.Needs.Outbound, smtp) {
		return "it may send mail straight to the internet on port 25"
	}
	if d := next.Needs.Database; d != nil && d.CopyOf != nil && (cur.Needs.Database == nil || cur.Needs.Database.CopyOf == nil || *cur.Needs.Database.CopyOf != *d.CopyOf) {
		return "it gets a copy of the data of " + d.CopyOf.App
	}
	if b := GrantsAppTools(cur.Access, next.Access); b != "" {
		return "it uses the tools of " + b + " for people, in their names"
	}
	if AddsCommandRules(&cur, &next) {
		return "it lets commands run in the app without anyone deciding"
	}
	same := func(a, b Outbound) bool {
		return a.Address == b.Address && a.Port == b.Port && cmp.Or(a.Protocol, corev1.ProtocolTCP) == cmp.Or(b.Protocol, corev1.ProtocolTCP)
	}
	for _, o := range next.Needs.Outbound {
		if o.Address != "" && !slices.ContainsFunc(cur.Needs.Outbound, func(c Outbound) bool { return same(c, o) }) {
			return "it reaches " + o.Address + " in the company's own network"
		}
	}
	return ""
}

// Grown names what next grows of cur (E-383): its volumes and database,
// such as "volume data from 1Gi to 2Gi". A rollback cannot shrink them.
func Grown(cur, next AppSpec) []string {
	var out []string
	for _, v := range next.Needs.Volumes {
		for _, c := range cur.Needs.Volumes {
			if c.Name == v.Name && v.Size.Cmp(c.Size) > 0 {
				out = append(out, "volume "+v.Name+" from "+c.Size.String()+" to "+v.Size.String())
			}
		}
	}
	if c, n := cur.Needs.Database, next.Needs.Database; c != nil && n != nil {
		if was, now := c.Room(), n.Room(); now.Cmp(was) > 0 {
			out = append(out, "the database from "+was.String()+" to "+now.String())
		}
	}
	return out
}

// Room is the database's size, 1Gi when it has none ("0").
func (d *Database) Room() resource.Quantity {
	if d.Size.IsZero() {
		return resource.MustParse("1Gi")
	}
	return d.Size
}

// KeepSizes gives s the sizes of cur's volumes and database where they are
// larger: a rollback to s keeps what a change grew (E-383).
func (s *AppSpec) KeepSizes(cur AppSpec) {
	for i := range s.Needs.Volumes {
		for _, c := range cur.Needs.Volumes {
			if c.Name == s.Needs.Volumes[i].Name && c.Size.Cmp(s.Needs.Volumes[i].Size) > 0 {
				s.Needs.Volumes[i].Size = c.Size
			}
		}
	}
	if c, d := cur.Needs.Database, s.Needs.Database; c != nil && d != nil {
		// A copy of company data stays a copy (E-493).
		if d.CopyOf == nil {
			d.CopyOf = c.CopyOf
		}
		// The field grows only, also from no size to the 1Gi it had.
		if bigger, now := c.Room(), d.Room(); bigger.Cmp(now) > 0 || c.Size.Cmp(d.Size) > 0 {
			d.Size = bigger
		}
	}
}

// PausePatch tells whether a merge patch only pauses or starts the app
// (E-569), and which: {"paused": true} pauses, false or null starts.
func PausePatch(raw []byte) (paused, ok bool) {
	var p map[string]*bool
	if json.Unmarshal(raw, &p) != nil || len(p) != 1 {
		return false, false
	}
	v, ok := p["paused"]
	return v != nil && *v, ok
}

// AppliesItselfOn is AppliesItself for a change of app (nil while it is not
// installed). A copy is the agent's to try a change on (E-319): it holds no
// one's work, reaches no other app but through its sign-in (E-318) and
// keeps no backups, so its making (E-460) and the removal of one an agent
// made apply themselves, and so does an update of the fields any update may
// patch on its own. Its
// access and source stay a person's to change: it holds its original's data.
func (s ChangeRequestSpec) AppliesItselfOn(app *App) bool {
	if app == nil || app.Spec.CopyOf == nil || s.Replace != nil || s.Manifest != nil {
		return s.AppliesItself()
	}
	return s.Action == "remove" && app.Spec.CopyOf.Trial || s.AppliesItself()
}

// Postgres tells whether the app's database is CloudNativePG's.
func (a *App) Postgres() bool {
	return a.Spec.Needs.Database != nil && a.Spec.Needs.Database.Engine == "postgres"
}

// Claimable tells whether a visitor could make themselves the app's first
// admin (E-420): it lets the first person in, has a well-known password,
// or does not say.
func (s *AppSpec) Claimable() bool {
	f := s.FirstSignIn
	return f == nil || f.Way == "" || f.Way == "wizard" || f.Way == "default"
}

// Guarded tells whether only the cell's admins reach the app until an admin
// marks its setup done (E-420).
func (s *AppSpec) Guarded() bool {
	return s.FirstSignIn != nil && s.FirstSignIn.Pending && s.Owner == ""
}

// Block tells whether the app is a database of the cell on its own
// (E-372): no workload, apps bind it by name (needs.sharedDatabase).
func (a *App) Block() bool {
	return a.Spec.Source.Helm == nil && a.Spec.Source.Image == nil
}

// MySQL tells whether the app's database is a MariaDB or MySQL of its own.
func (a *App) MySQL() bool {
	return a.Spec.Needs.Database != nil && a.Spec.Needs.Database.Engine != "postgres"
}

// HasData tells whether the app keeps data of its own: a database,
// volumes, a bucket, or a chart (whose volumes show only once it runs).
func (a *App) HasData() bool {
	return a.Spec.Needs.Database != nil || len(a.Spec.Needs.Volumes) > 0 || a.Spec.Needs.Bucket || a.Spec.Source.Helm != nil
}

// Backed tells whether the platform backs the app up: an app with data
// that is neither a person's trial (E-189; their assistant is backed,
// E-503) nor a copy (E-318). A copy reads its original's backups and
// writes none.
func (a *App) Backed() bool {
	return a.HasData() && !a.Spec.OwnTrial() && a.Spec.CopyOf == nil
}

// CopySpec is the spec of a copy of the app that a backup fills (E-318):
// the same app, its title and subdomain marked with suffix, without its
// ports, hosts, domains, MCP endpoint, second copy, public bucket,
// people's mailboxes (E-446), call server (E-448), connector (E-479) and
// other apps' tools (E-529: trying must not reach their real data). An app
// on a shared database has no copy (E-372).
func (a *App) CopySpec(backup, suffix, title string) AppSpec {
	spec := a.Spec.DeepCopy()
	spec.CopyOf = &CopyOf{App: a.Name, Backup: backup}
	spec.Title = cmp.Or(spec.Title, a.Name) + " (" + title + ")"
	spec.Access.Subdomain = cmp.Or(spec.Access.Subdomain, a.Name) + suffix
	spec.Access.Ports, spec.Access.Hosts, spec.Access.Domain, spec.Access.Aliases, spec.Access.Clients, spec.Access.AppTools = nil, nil, "", nil, nil, nil
	spec.MCP, spec.SecondCopy, spec.Needs.BucketPublic, spec.Needs.Mailboxes, spec.Needs.SFU, spec.Connector = nil, false, false, false, nil, nil
	// A copy of a paused app runs: trying it is what it is for (E-569).
	spec.Paused = false
	return *spec
}

// Hidden tells whether the app is a restore test's copy (E-275): nobody
// opens it, so it has no address, no certificate and no way in from
// outside (E-476).
func (a *App) Hidden() bool {
	return a.Spec.CopyOf != nil && a.Labels[LabelRestoreTest] != ""
}

// DatabaseName is the name of the app's PostgreSQL database and of its
// owner: its source's for a copy of company data (E-493), else the one of
// the app whose backups it reads.
func (a *App) DatabaseName() string {
	if d := a.Spec.Needs.Database; d != nil && d.CopyOf != nil {
		return strings.ReplaceAll(d.CopyOf.App, "-", "_")
	}
	return strings.ReplaceAll(a.BackupApp(), "-", "_")
}

// BackupApp is the app whose backups the app's restores read: its original
// for a copy, else itself.
func (a *App) BackupApp() string {
	if a.Spec.CopyOf != nil {
		return a.Spec.CopyOf.App
	}
	return a.Name
}

// NeedsPerson reports whether a person decides on a change that applies
// itself by its kind (E-205), as the app, as it is or after the change's
// merge patch (nil for none), may end up where no rollback brings it back
// or its configuration changes too. New pods can start a newer
// image than the one that ran: an image app on an unpinned `latest` tag,
// which Kubernetes pulls again on every start. A patch that does not
// apply, a tag with a placeholder other than the version, or an update of
// a chart, whose images show only once it runs, or of an image app whose
// repository holds a placeholder, which may name another image then,
// counts as one. So does a patch of more than the title or resources of an
// app with data: a new version may migrate the data on start, and the old
// one may not run on it again; and a new version of an app whose templates
// read the version or digest outside the image tags, which changes its
// configuration with it. A change of a chart app waits: a restart may
// drop what one of its workloads keeps only in memory (a queue without
// persistence), which the platform cannot see; while the app does not
// answer nobody uses that, and a restart runs (E-460). A copy holds no one's work
// (E-319): of all this only a configuration that is not safe counts.
func (a *App) NeedsPerson(patch *apiextensionsv1.JSON) bool {
	// A new reach changes the app's routes, never its data or workloads:
	// one that lets in nobody new applies itself (E-95, E-528).
	if to, ok := reachOnly(patch); ok {
		return !a.Spec.Narrows(to)
	}
	// Reach rules change the app's routes and network rules, never its
	// data: rules that let in and reach nothing new apply themselves (E-545).
	if patch != nil && patchWithin(patch.Raw, map[string]any{"rules": true}) {
		next, err := a.Spec.merged(patch)
		return err != nil || !a.Spec.RulesNarrow(next)
	}
	// Route limits and bandwidth change the app's routes and pods, never
	// its data: what only holds it back more applies itself (E-541).
	if edgeOnly(patch) {
		raw, err := json.Marshal(a.Spec)
		if err == nil {
			raw, err = jsonpatch.MergePatch(raw, patch.Raw)
		}
		var next AppSpec
		return err != nil || json.Unmarshal(raw, &next) != nil || !a.Spec.HoldsBack(next)
	}
	tries := a.Spec.CopyOf != nil
	down := meta.IsStatusConditionFalse(a.Status.Conditions, "Ready")
	if !tries && (a.Spec.Source.Helm != nil && (patch != nil || !down) || pullsLatest(a.Spec)) {
		return true
	}
	if patch == nil {
		return false
	}
	if !tries && a.HasData() && !patchWithin(patch.Raw, keepsData) {
		return true
	}
	raw, err := json.Marshal(a.Spec)
	if err == nil {
		raw, err = jsonpatch.MergePatch(raw, patch.Raw)
	}
	var next AppSpec
	if err != nil || json.Unmarshal(raw, &next) != nil || !configSafe(a.Spec, next) {
		return true
	}
	if tries {
		return false
	}
	if pullsLatest(next) || next.Source.Helm != nil {
		return true
	}
	if (next.Version != a.Spec.Version || next.Digests[next.Version] != a.Spec.Digests[a.Spec.Version]) && rendersVersion(a.Spec) {
		return true
	}
	src := next.Source.Image
	return src != nil && (strings.Contains(src.Repository, "{{") ||
		slices.ContainsFunc(src.Containers, func(c Container) bool { return strings.Contains(c.Repository, "{{") }))
}

func pullsLatest(s AppSpec) bool {
	src := s.Source.Image
	if src == nil {
		return false
	}
	tag := src.Tag
	if tag == "" {
		tag = s.Version
	}
	return floats(tag, s.Version) && s.Digests[s.Version] == "" ||
		slices.ContainsFunc(src.Containers, func(c Container) bool { return c.Tag != "" && floats(c.Tag, s.Version) })
}

// RunsLatest reports whether one of the pod specs (of pods or of workload
// templates) has an image without a digest on the `latest` tag or none,
// which a new pod pulls again (E-205), or one pulled Always, which a
// workload keeps after an update drops the digest: it covers what a chart
// renders, which the app's spec does not show.
func RunsLatest(specs ...corev1.PodSpec) bool {
	for _, p := range specs {
		for _, c := range append(slices.Clone(p.InitContainers), p.Containers...) {
			name := c.Image[strings.LastIndex(c.Image, "/")+1:]
			tag, tagged := "", strings.Contains(name, ":")
			if tagged {
				tag = name[strings.LastIndex(name, ":")+1:]
			}
			if !strings.Contains(c.Image, "@") && (!tagged || tag == "latest") || c.ImagePullPolicy == corev1.PullAlways {
				return true
			}
		}
	}
	return false
}

// rendersVersion tells whether a template outside the image tags may read
// the app's version or digest: any but a plain field other than those.
func rendersVersion(s AppSpec) bool {
	if src := s.Source.Image; src != nil {
		img := *src
		img.Tag, img.Containers = "", slices.Clone(src.Containers)
		for i := range img.Containers {
			img.Containers[i].Tag = ""
		}
		s.Source.Image = &img
	}
	raw, err := json.Marshal(s)
	if err != nil {
		return true
	}
	for _, m := range templateAction.FindAllSubmatch(raw, -1) {
		f := string(m[1])
		if !plainField.MatchString(f) || f == ".app" || f == ".app.version" || f == ".app.digest" {
			return true
		}
	}
	return false
}

var (
	templateAction = regexp.MustCompile(`\{\{-?\s*(.*?)\s*-?\}\}`)
	plainField     = regexp.MustCompile(`^(\.[A-Za-z_][A-Za-z0-9_]*)+$`)
)

// versionPlaceholder is the app's version in a template ({{ .app.version }}).
var versionPlaceholder = regexp.MustCompile(`\{\{-?\s*\.app\.version\s*-?\}\}`)

// floats tells whether an image tag, its version filled in, is `latest` or
// holds a placeholder the version does not fill.
func floats(tag, version string) bool {
	// The renderer may trim what is left around it ({{ .app.version -}}).
	tag = strings.TrimSpace(versionPlaceholder.ReplaceAllLiteralString(tag, version))
	return tag == "latest" || strings.Contains(tag, "{{")
}

// selfApplying is what an update may patch on its own: true for a field
// taken whole, a map for an object whose fields count one by one. Not the
// chart, its repository or the image (as unreviewed as a new manifest),
// needs and subdomain (they can cost money or reach outside), access
// (rights), the health check (it decides on the rollback), owner, tools
// for assistants, backups or architectures.
// keepsData is what an update of an app with data may patch on its own:
// neither changes the image the data was written by.
// Env and files count only as far as the app marks them safe (configSafe).
var keepsData = map[string]any{
	"title":  true,
	"source": map[string]any{"image": map[string]any{"resources": true, "env": true, "files": true}},
}

var selfApplying = map[string]any{
	"version": true, "digests": true, "title": true,
	"source": map[string]any{
		"helm":  map[string]any{"version": true},
		"image": map[string]any{"tag": true, "resources": true, "env": true, "files": true},
	},
}

// configSafe tells whether the env and files of next differ from those of
// s only in what s marks safe (E-237), each set to a plain value: one read
// from elsewhere or with a template may bring in a secret, and a file that
// runs is code.
func configSafe(s, next AppSpec) bool {
	var from, to ImageSource
	if s.Source.Image != nil {
		from = *s.Source.Image
	}
	if next.Source.Image != nil {
		to = *next.Source.Image
	}
	// No template of ours and no $(VAR) of Kubernetes: either would put
	// another value, a secret too, where the agent reads it back in logs.
	plain := func(v string) bool { return !strings.Contains(v, "{{") && !strings.Contains(v, "$(") }
	was := map[string]corev1.EnvVar{}
	for _, e := range from.Env {
		was[e.Name] = e
	}
	now := map[string]corev1.EnvVar{}
	for _, e := range to.Env {
		now[e.Name] = e
		if old, ok := was[e.Name]; (!ok || !reflect.DeepEqual(old, e)) && (!slices.Contains(s.SafeConfig.Env, e.Name) || e.ValueFrom != nil || !plain(e.Value)) {
			return false
		}
	}
	for name := range was {
		if _, ok := now[name]; !ok && !slices.Contains(s.SafeConfig.Env, name) {
			return false
		}
	}
	files := map[string]File{}
	for _, f := range from.Files {
		files[f.Path] = f
	}
	kept := map[string]bool{}
	for _, f := range to.Files {
		kept[f.Path] = true
		if old, ok := files[f.Path]; (!ok || old != f) && (!slices.Contains(s.SafeConfig.Files, f.Path) || f.Executable || !plain(f.Content)) {
			return false
		}
	}
	for p := range files {
		if !kept[p] && !slices.Contains(s.SafeConfig.Files, p) {
			return false
		}
	}
	return true
}

// patchWithin tells whether the merge patch raw is an object that sets
// only fields of allowed.
func patchWithin(raw json.RawMessage, allowed map[string]any) bool {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil || obj == nil {
		return false
	}
	for k, v := range obj {
		switch a := allowed[k].(type) {
		case bool:
		case map[string]any:
			if !patchWithin(v, a) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// Check is what a change must show beyond the health check, for a span
// from when the app is healthy with it: its memory, processor or response
// time stays below a limit, or no container restarts. A check that fails while the
// change still holds the app fails the change (an update rolls back); one
// that fails later opens a diagnose task.
//
// +kubebuilder:validation:XValidation:rule="self.kind in ['noRestarts', 'logLineGone'] ? !has(self.max) : has(self.max)",message="memoryBelow, cpuBelow and responseTimeBelow take max, noRestarts and logLineGone take none"
// +kubebuilder:validation:XValidation:rule="(self.kind == 'logLineGone') == has(self.text)",message="logLineGone takes the text of the line, the other kinds take none"
// +kubebuilder:validation:XValidation:rule="self.kind != 'responseTimeBelow' || self.max < 10000",message="responseTimeBelow takes a max below 10000 ms: a probe gives up after 10 s"
type Check struct {
	// Kind: memoryBelow (bytes of all the app's containers together),
	// cpuBelow (millicores of all its containers together),
	// responseTimeBelow (milliseconds of the probes through the app's public
	// address, E-312), noRestarts, or logLineGone (no log line of the app
	// holds Text, E-317).
	// +kubebuilder:validation:Enum=memoryBelow;cpuBelow;responseTimeBelow;noRestarts;logLineGone
	Kind string `json:"kind"`
	// Text is the phrase a logLineGone check looks for in the app's log
	// lines, as written there.
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=200
	// +optional
	Text string `json:"text,omitempty"`
	// Max is the limit the app stays below: bytes, millicores or
	// milliseconds.
	// +kubebuilder:validation:Minimum=1
	Max int64 `json:"max,omitempty"`
	// For is how long the check runs, in seconds of whole minutes: the
	// metrics store measures it by minute.
	// +kubebuilder:validation:Minimum=60
	// +kubebuilder:validation:Maximum=604800
	// +kubebuilder:validation:MultipleOf=60
	For int64 `json:"for"`
}

type CheckResult struct {
	// State is empty while the check runs. Passed and Failed are the
	// verdict; Inconclusive: the metrics store did not answer enough;
	// Ended: a later change of the app, or its removal, came first.
	// +kubebuilder:validation:Enum=Passed;Failed;Inconclusive;Ended
	State string `json:"state,omitempty"`
	// Observed is the highest value of the check's span: bytes,
	// millicores, milliseconds or restarts; for logLineGone the lines that
	// held the text.
	Observed *int64 `json:"observed,omitempty"`
	// Before is the highest value of as long a span before the change
	// (at most a day), for comparison.
	Before  *int64       `json:"before,omitempty"`
	Message string       `json:"message,omitempty"`
	At      *metav1.Time `json:"at,omitempty"`
}

type Requester struct {
	// +kubebuilder:validation:Enum=Human;Agent;Operator
	Kind string `json:"kind"`
	Name string `json:"name"`
	// ID is the account id of a Human requester, where it is recorded: a
	// later account of the same name is someone else (E-227).
	// +optional
	ID string `json:"id,omitempty"`
}

type Approval struct {
	// +kubebuilder:default=true
	Required bool `json:"required,omitempty"`
	// +kubebuilder:validation:Enum=Approved;Rejected
	Decision string `json:"decision,omitempty"`
	By       string `json:"by,omitempty"`
	// ByID is the decider's account id: a private task hears only its
	// requester's reason (E-236).
	ByID string       `json:"byID,omitempty"`
	At   *metav1.Time `json:"at,omitempty"`
	// Reason is why the decider rejected the change, if they said: the
	// task that proposed it hears it as their reply (E-178).
	// +kubebuilder:validation:MaxLength=1000
	// +optional
	Reason string `json:"reason,omitempty"`
	// The groups a decider limited to some apps decides for: their
	// departments and those departments' teams. The change runs only while
	// its app, as it is and as the change makes it, is Within them.
	// +optional
	Scope []string `json:"scope,omitempty"`
	// The app such a decider decided on: one installed again under its
	// name since is another app.
	// +optional
	AppUID string `json:"appUID,omitempty"`
}

// Within tells whether an app open to groups is within scope: every group
// is in it, and there is one at least, as an app open to everyone is no
// department's.
func Within(scope, groups []string) bool {
	for _, g := range groups {
		if !slices.Contains(scope, g) {
			return false
		}
	}
	return len(groups) > 0
}

// ServiceName resolves the service an app's port reaches: the app's own
// name when tmpl is empty, else tmpl as a template over what no change
// moves, the app's name and namespace ({{ .app.name }}). A template that
// reads more, say the version, is an error (E-214).
func ServiceName(tmpl, app string) (string, error) {
	if tmpl == "" {
		return app, nil
	}
	t, err := Placeholder(tmpl)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	if err := t.Execute(&b, map[string]any{"app": map[string]any{"name": app, "namespace": "app-" + app}}); err != nil {
		return "", err
	}
	return b.String(), nil
}

// Domains are the app's own names (E-441, E-442): its domain, if it has
// one, its aliases and its hosts' own names.
func (a Access) Domains() []string {
	var names []string
	if a.Domain != "" {
		names = append(names, a.Domain)
	}
	names = append(names, a.Aliases...)
	for _, h := range a.Hosts {
		if h.Domain != "" {
			names = append(names, h.Domain)
		}
	}
	return names
}

// Subdomains are the app's subdomain and those of its extra hosts.
func (a Access) Subdomains() []string {
	subs := []string{a.Subdomain}
	for _, h := range a.Hosts {
		subs = append(subs, h.Subdomain)
	}
	return subs
}

// GrantsPlatformAPI tells whether access after lets the app call a
// platform operation for people that access before does not (E-445): that
// widens what it does in everyone's name, so an admin decides. So does
// hearing of their requests (E-495).
func GrantsPlatformAPI(before, after Access) bool {
	return before.PlatformEvents == nil && after.PlatformEvents != nil || slices.ContainsFunc(after.PlatformAPI, func(op string) bool { return !slices.Contains(before.PlatformAPI, op) })
}

// GrantsAppTools names an app whose tools access after lets the app use
// for more people than access before does (E-529): a new app, groups
// added, or groups dropped so that it is for everyone. That reaches other
// data in people's names, so an admin decides. "" when it grants nothing.
func GrantsAppTools(before, after Access) string {
	for _, t := range after.AppTools {
		i := slices.IndexFunc(before.AppTools, func(b AppTools) bool { return b.App == t.App })
		if i < 0 || len(before.AppTools[i].Groups) > 0 && (len(t.Groups) == 0 || !Within(before.AppTools[i].Groups, t.Groups)) {
			return t.App
		}
	}
	return ""
}

// AddsSFU tells whether after starts a call server before lacks: it opens
// ports on the cell's address (E-448), so an admin decides.
func AddsSFU(before, after *AppSpec) bool { return before.Needs.SFU == nil && after.Needs.SFU != nil }

// WidensReach tells whether after opens the app to anyone before kept out
// (E-528): beyond a manager's departments, so an admin decides. Read on
// after as a whole, its login with it: the company network's limit or the
// cell login goes.
func WidensReach(before, after *AppSpec) bool {
	return before.Reach() == AppReachNetwork && after.Reach() != AppReachNetwork || before.CellLogin() && !after.CellLogin() || !before.RulesNarrow(after)
}

// merged is the spec after a JSON merge patch.
func (s *AppSpec) merged(patch *apiextensionsv1.JSON) (*AppSpec, error) {
	raw, err := json.Marshal(s)
	if err == nil {
		raw, err = jsonpatch.MergePatch(raw, patch.Raw)
	}
	var next AppSpec
	if err == nil {
		err = json.Unmarshal(raw, &next)
	}
	return &next, err
}

// AddsMailboxes tells whether after lets the app read and send people's
// mail where before does not: an admin decides (E-446).
func AddsMailboxes(before, after *AppSpec) bool {
	return !before.Needs.Mailboxes && after.Needs.Mailboxes
}

// OpensPorts tells whether app's access after holds a port or an extra
// host (E-228) that access before does not, as it reaches it: one opened or
// moved, also onto the pods of another service, skips the cell login and
// reaches past any department. Closing one, describing or naming it anew
// or spelling out a default opens nothing.
func OpensPorts(app string, before, after Access) bool {
	hosts := func(a Access) []Host {
		hs := make([]Host, 0, len(a.Hosts))
		for _, h := range a.Hosts {
			// An own name leads to the same host: it opens nothing more.
			h.Name, h.Domain, h.Kind, h.Port = "", "", cmp.Or(h.Kind, "http"), cmp.Or(h.Port, a.Port)
			if svc, err := ServiceName(cmp.Or(h.Service, a.Service), app); err == nil {
				h.Service = svc
			}
			hs = append(hs, h)
		}
		return hs
	}
	had := hosts(before)
	for _, h := range hosts(after) {
		if !slices.Contains(had, h) {
			return true
		}
	}
	reach := func(a Access) []Port {
		ps := make([]Port, 0, len(a.Ports))
		for _, p := range a.Ports {
			p.Description, p.TargetPort = "", p.Target()
			if p.Protocol == "" {
				p.Protocol = corev1.ProtocolTCP
			}
			if p.Service == "" {
				p.Service = a.Service
			}
			// A name that does not resolve opens no port: its text stands.
			if svc, err := ServiceName(p.Service, app); err == nil {
				p.Service = svc
			}
			ps = append(ps, p)
		}
		return ps
	}
	was := reach(before)
	for _, p := range reach(after) {
		if !slices.Contains(was, p) {
			return true
		}
	}
	return false
}

type ChangeRequestStatus struct {
	Phase      RunPhase     `json:"phase,omitempty"`
	Message    string       `json:"message,omitempty"`
	StartedAt  *metav1.Time `json:"startedAt,omitempty"`
	FinishedAt *metav1.Time `json:"finishedAt,omitempty"`
	// Backup taken before the change (rollback point).
	Backup string `json:"backup,omitempty"`
	// AppliedAt is when the change was written to the App.
	AppliedAt *metav1.Time `json:"appliedAt,omitempty"`
	// HealthFrom is when the health window started: once the operator and
	// Flux were done with the applied spec.
	HealthFrom *metav1.Time `json:"healthFrom,omitempty"`
	// Restore used for the rollback.
	Restore string `json:"restore,omitempty"`
	// PreviousSpec is the App spec before the change.
	// +kubebuilder:pruning:PreserveUnknownFields
	// +kubebuilder:validation:Schemaless
	// +kubebuilder:validation:Type=object
	PreviousSpec *apiextensionsv1.JSON `json:"previousSpec,omitempty"`
	// BaseGeneration is the App generation PreviousSpec was read at.
	BaseGeneration int64 `json:"baseGeneration,omitempty"`
	// AppliedGeneration is the App generation that carries the change.
	AppliedGeneration int64 `json:"appliedGeneration,omitempty"`
	// AppUID binds the change to the app it started on.
	AppUID string `json:"appUID,omitempty"`
	// Output is what an admin command printed, output and errors, at most
	// 8 KiB (E-531), what a direct access read, at most 32 KiB (E-536), or
	// where a file brought back lies in its volume (E-570).
	// +kubebuilder:validation:MaxLength=33000
	Output string `json:"output,omitempty"`
	// RolledOutAt is, for a restart, when every workload ran its new pods.
	RolledOutAt *metav1.Time `json:"rolledOutAt,omitempty"`
	// CheckedFrom is when the checks started: the app was healthy with the
	// change and had a moment to settle.
	CheckedFrom *metav1.Time `json:"checkedFrom,omitempty"`
	// Checks holds the result of each of spec.checks, in its order.
	Checks []CheckResult `json:"checks,omitempty"`
	// FollowedBy is who hears how the change went (E-109): Task, the task
	// that proposed it, woken with each news; Diagnose, diagnose tasks, as
	// for a change no task proposed, because its task could not take the
	// news; Deploy, the person of the deploy that recorded it (E-197).
	// Empty for a change nobody follows.
	// +kubebuilder:validation:Enum=Task;Deploy;Diagnose
	FollowedBy string `json:"followedBy,omitempty"`
	// Told is the last news its task heard, as a hash: new news wakes the
	// task again.
	Told string `json:"told,omitempty"`
	// Answered is the last news its task answered with a receipt, as a hash
	// like told: the operator follows a news until then.
	Answered string `json:"answered,omitempty"`
}

// +kubebuilder:object:root=true
type ChangeRequestList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []ChangeRequest `json:"items"`
}

func init() {
	register(&Backup{}, &BackupList{}, &Restore{}, &RestoreList{}, &ChangeRequest{}, &ChangeRequestList{})
}

// The reaches of an app (E-528).
const (
	AppReachAnyone   = "anyone"
	AppReachSignedIn = "signedIn"
	AppReachNetwork  = "network"
)

// Reach is from where people open the app: access.reach, else what its
// way in gives: signedIn behind the cell login (auth proxy), anyone else.
func (s *AppSpec) Reach() string {
	switch {
	case s.Access.Reach != "":
		return s.Access.Reach
	case s.Access.Auth.Mode == "proxy":
		return AppReachSignedIn
	}
	return AppReachAnyone
}

// CellLogin tells whether the cell's login stands in front of the app by
// its reach: signedIn, and network for an app with no login of its own
// (auth proxy). The setup guard puts it there too (Guarded).
func (s *AppSpec) CellLogin() bool {
	r := s.Reach()
	return r == AppReachSignedIn || r == AppReachNetwork && s.Access.Auth.Mode == "proxy"
}

// Open tells whether no login asks who opens the app, once any setup is
// done: it has none of its own and the cell's is not in front (E-528), so
// access groups cannot apply.
func (s *AppSpec) Open() bool {
	return (s.Access.Auth.Mode == "none" || s.Access.Auth.Mode == "proxy") && !s.CellLogin()
}

// Narrows tells whether reach to lets in nobody whom the app's reach
// keeps out now: the company network's limit and the cell login each stay
// or come. Not a total order: signedIn to network drops the cell login of an
// app with a login of its own.
func (s *AppSpec) Narrows(to string) bool {
	next := *s
	next.Access.Reach = to
	return s.Reach() != to && (s.Reach() != AppReachNetwork || to == AppReachNetwork) && (!s.CellLogin() || next.CellLogin())
}

// reachOnly reads a patch that sets access.reach and nothing else.
// edgeOnly tells whether a patch changes only an app's route limits or
// what it sends out (E-541).
func edgeOnly(patch *apiextensionsv1.JSON) bool {
	return patch != nil && patchWithin(patch.Raw, map[string]any{"access": map[string]any{"limits": true}, "needs": map[string]any{"bandwidth": true}})
}

// HoldsBack tells whether next holds the app back at least as much as s:
// no route limit taken away or loosened, and no more bandwidth. From the
// cell's own bandwidth (0) only a person decides, as the cell's figure is
// not known here.
func (s *AppSpec) HoldsBack(next AppSpec) bool {
	was := map[string]RouteLimit{}
	for _, l := range s.Access.Limits {
		was[l.Path] = l
	}
	for _, l := range next.Access.Limits {
		if m, ok := was[l.Path]; ok && !l.Tighter(m) {
			return false
		}
		delete(was, l.Path)
	}
	b, n := s.Needs.Bandwidth, next.Needs.Bandwidth
	return len(was) == 0 && (n == b || b > 0 && n > 0 && n <= b)
}

func reachOnly(patch *apiextensionsv1.JSON) (string, bool) {
	if patch == nil || !patchWithin(patch.Raw, map[string]any{"access": map[string]any{"reach": true}}) {
		return "", false
	}
	var p struct {
		Access struct {
			Reach string `json:"reach"`
		} `json:"access"`
	}
	if json.Unmarshal(patch.Raw, &p) != nil || p.Access.Reach == "" {
		return "", false
	}
	return p.Access.Reach, true
}

// MountOf is where the app's containers see volume v, or "" for a
// chart's volume, whose mounts are the chart's own (E-570).
func (s *AppSpec) MountOf(v string) string {
	for _, n := range s.Needs.Volumes {
		if n.Name == v && n.MountPath != "" {
			return strings.TrimSuffix(n.MountPath, "/")
		}
	}
	if s.Source.Image != nil {
		for _, c := range s.Source.Image.Containers {
			for _, m := range c.Mounts {
				if m.Volume == v {
					return strings.TrimSuffix(m.Path, "/")
				}
			}
		}
	}
	return ""
}

// VolumeAt is the volume of the app that holds path p, as its containers
// see it, and p inside that volume ("" for its root): by the longest mount
// that holds it (E-536). A chart's volumes are its own; none is found.
func (s *AppSpec) VolumeAt(p string) (volume, rel string, ok bool) {
	best := -1
	try := func(mount, vol string) {
		mount = strings.TrimSuffix(mount, "/")
		if (p == mount || strings.HasPrefix(p, mount+"/")) && len(mount) > best {
			best, volume, rel, ok = len(mount), vol, strings.TrimPrefix(strings.TrimPrefix(p, mount), "/"), true
		}
	}
	for _, v := range s.Needs.Volumes {
		if v.MountPath != "" {
			try(v.MountPath, v.Name)
		}
	}
	if s.Source.Image != nil {
		for _, c := range s.Source.Image.Containers {
			for _, m := range c.Mounts {
				try(m.Path, m.Volume)
			}
		}
	}
	return volume, rel, ok
}
