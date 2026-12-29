// Package v1alpha1 contains the API types of the cell.
//
// The API group is defined here and only here (placeholder, see O-03).
// +kubebuilder:object:generate=true
// +groupName=cell.internal
package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

var (
	GroupVersion  = schema.GroupVersion{Group: "cell.internal", Version: "v1alpha1"}
	SchemeBuilder runtime.SchemeBuilder
	// AddToScheme registers every type added with register.
	AddToScheme = SchemeBuilder.AddToScheme
)

// register adds the API types of this group to the scheme builder.
func register(objs ...runtime.Object) {
	SchemeBuilder.Register(func(s *runtime.Scheme) error {
		s.AddKnownTypes(GroupVersion, objs...)
		metav1.AddToGroupVersion(s, GroupVersion)
		return nil
	})
}

// Label keys put on everything the platform creates for an app.
var (
	LabelApp      = GroupVersion.Group + "/app"
	LabelRetained = GroupVersion.Group + "/retained"
	// LabelSetUp marks an app's namespace once the app no longer waits
	// for its setup (E-420), with what was set up (its image or chart): an
	// install of the same over the data it keeps is set up.
	LabelSetUp = GroupVersion.Group + "/set-up"
	// LabelBatch marks the backups started together by one request (E-401).
	LabelBatch = GroupVersion.Group + "/batch"
	// LabelFormerTarget marks a backup that went to the cell's former
	// backup target (E-403): the cell neither prunes nor reads it there.
	LabelFormerTarget = GroupVersion.Group + "/former-target"
	// LabelRestoreTest marks the copy a restore test made of the app it
	// names (E-275).
	LabelRestoreTest = GroupVersion.Group + "/restore-test"
	// LabelDeploy names the deploy a change or task belongs to (E-186).
	LabelDeploy = GroupVersion.Group + "/deploy"
	// LabelLeftover "true" marks a removal of the data a removed app left
	// (E-564): it never touches an app installed since.
	LabelLeftover = GroupVersion.Group + "/leftover"
	// AnnotationDescription and AnnotationCategory on a catalog entry say in
	// plain words what the app is for and where the catalog files it. In
	// other languages the first is AppSpec.Words.
	AnnotationDescription = GroupVersion.Group + "/description"
	AnnotationCategory    = GroupVersion.Group + "/category"
	// AnnotationSource on a catalog entry is the address of the project's
	// repository, where it publishes its releases (E-562).
	AnnotationSource = GroupVersion.Group + "/source"
	// AnnotationFollows on a catalog entry says which releases of its image
	// cells take by themselves (E-640): releases (every one), minor (within
	// the entry's major version) or patch (within its minor version). None:
	// only the entry's own version.
	AnnotationFollows = GroupVersion.Group + "/follows"
	// AnnotationFollowsAfter is how many days a release is out before a cell
	// takes it by itself (E-640), counted from when the cell first saw it.
	AnnotationFollowsAfter = GroupVersion.Group + "/follows-after-days"
	// AnnotationPerPerson "true" on a catalog entry: it runs one copy per
	// person who switches theirs on, never for the company (E-502).
	AnnotationPerPerson = GroupVersion.Group + "/per-person"
	// AnnotationShared "true" on a catalog entry: people put into it what the
	// others work with, so the first setup recommends to have Knowledge read
	// it (E-1672). Never on an app that keeps pay, sick notes, passwords or
	// messages: whoever may open an app finds everything in it.
	AnnotationShared = GroupVersion.Group + "/shared"
	// AnnotationDefaultSet "true" on a catalog entry: a new cell starts
	// with it (the default set); the first setup reads it (E-502).
	AnnotationDefaultSet = GroupVersion.Group + "/default-set"
	// AnnotationCapabilities on a catalog entry names the jobs the app does
	// (E-464), ids of internal/capability with commas between.
	AnnotationCapabilities = GroupVersion.Group + "/capabilities"
	// AnnotationDAV on a catalog entry, or on an app of the company's own,
	// is where the app keeps people's files over WebDAV (E-960), as JSON:
	// DAV in docs/app-manifest.md.
	AnnotationDAV = GroupVersion.Group + "/dav"
	// AnnotationOwner names the owner of a personal app's namespace (E-189);
	// an annotation, since a username need not be a valid label value.
	AnnotationOwner = GroupVersion.Group + "/owner"
	// AnnotationInstalledBy on an app is the person who installed it (E-420):
	// its first admin's login, unless the manifest names another.
	AnnotationInstalledBy = GroupVersion.Group + "/installed-by"
	// AnnotationCopyOf names the original of a copy's namespace (E-318):
	// the namespace goes with the copy, and only one made for it does.
	AnnotationCopyOf = GroupVersion.Group + "/copy-of"
	// AnnotationKeysSince on an app is when a restore last gave it the keys
	// of another installation (E-501), in RFC 3339: its backups from before
	// hold other keys than it has.
	AnnotationKeysSince = GroupVersion.Group + "/keys-since"
	// AnnotationAppGeneration on a change is the app's generation its patch
	// was made against; the change fails when the app moved on (E-195).
	AnnotationAppGeneration = GroupVersion.Group + "/app-generation"
	// AnnotationCallOutcome on a change of action call is how the call went,
	// as the platform API that sent it writes it (E-608): CallOutcome as
	// JSON.
	AnnotationCallOutcome = GroupVersion.Group + "/call-outcome"
	// AnnotationAskedWeb on a Task: its agent asked the person to let it
	// search the web, and asks once (E-938).
	AnnotationAskedWeb = GroupVersion.Group + "/asked-web"
	// AnnotationCallSent on a change of action call is when the platform
	// API took it to send (E-618), written before the call goes: a call is
	// sent once, and one taken without an outcome may have run.
	AnnotationCallSent = GroupVersion.Group + "/call-sent"
	// AnnotationAppUID on a change is the app its patch was made for; the
	// change fails on another app under the name, whoever approved it.
	AnnotationAppUID = GroupVersion.Group + "/app-uid"
	// AnnotationChange on an app is the UID of the change that last wrote
	// its spec, so a change never takes another writer's equal spec, nor
	// that of an earlier change under its name, for its own.
	AnnotationChange = GroupVersion.Group + "/change"
	// AnnotationChosen on an app are the settings a person set (E-690), a
	// JSON list of their paths in the manifest: an agent changes them only
	// when a person asks.
	AnnotationChosen = GroupVersion.Group + "/chosen"
	// AnnotationAfter on an agent's change names the one of its task it runs
	// after: the same person asked for both, so neither waits for another yes,
	// and when that one does not work, this one does not start (E-1289).
	AnnotationAfter = GroupVersion.Group + "/after"
	// AnnotationUndoes on an undo names the change it takes back (E-1341).
	AnnotationUndoes = GroupVersion.Group + "/undoes"
	// AnnotationWhyPerson on an agent's change that waits says why a person
	// decides on it (E-690).
	AnnotationWhyPerson = GroupVersion.Group + "/why-person"
	// AnnotationChangesTo on a completed backup asks for what changed in
	// the app's files from it to the newer backup it names, at
	// AnnotationChangesAsked (RFC 3339); the operator runs restic diff in a
	// Job whose pods carry LabelChangesOf, the backup's UID, and the API
	// reads their log (E-570). It ends with ChangesEnd: a machine that lost
	// the log says something else, which must not read as "nothing changed".
	AnnotationChangesTo    = GroupVersion.Group + "/changes-to"
	AnnotationChangesAsked = GroupVersion.Group + "/changes-asked"
	LabelChangesOf         = GroupVersion.Group + "/changes-of"
	ChangesEnd             = "end of changes"
	// AnnotationAssistant on a task is "true" when an app acting for a
	// person opened or answered it, and "false" when none did: a person's
	// own assistant or outside agent speaks for them (E-710). A task
	// without it predates the mark. Only "false" lets its agent's changes
	// apply themselves (E-205).
	AnnotationAssistant = GroupVersion.Group + "/assistant"
	// AnnotationWrittenBy on a task a person did not write themselves names
	// the task whose agent opened it in their name: what it starts with is
	// no request of theirs (E-690).
	AnnotationWrittenBy = GroupVersion.Group + "/written-by"
	// AnnotationFinding on a diagnose task names the warning of the cell's
	// health checks that opened it while nothing was down (E-460): its mail
	// waits for what the agent finds, and the console tells it as work
	// nobody asked for.
	AnnotationFinding = GroupVersion.Group + "/finding"
	// AnnotationReported on a diagnose task says that someone who works here
	// told an agent of the problem (E-892). As with a warning's, IT hears of
	// it by mail once it needs a person, and nobody when an agent solves it.
	AnnotationReported = GroupVersion.Group + "/reported"
	// AnnotationAskedBy on a round names who asked for it now (E-943). It is
	// the platform's own like any other; its letter is read where they asked,
	// so nobody gets it by mail.
	AnnotationAskedBy = GroupVersion.Group + "/asked-by"
	// AnnotationCredentialsVersion on an app's pod template carries the
	// version of its credentials, so its pods restart when people enter a
	// credential anew; the API treats a pod with it as one that may print
	// credentials.
	AnnotationCredentialsVersion = GroupVersion.Group + "/credentials-version"
	// AnnotationCertificateVersion on an app's pod template carries the
	// version of the certificate it ends TLS with (needs.certificate,
	// E-442), so its pods restart when it is renewed.
	AnnotationCertificateVersion = GroupVersion.Group + "/certificate-version"
	// AnnotationNeeds on an app's pod template names the optional needs
	// it has now (E-444), so it restarts when one arrives or goes, a
	// chart's pods too.
	AnnotationNeeds = GroupVersion.Group + "/needs"
	// LabelMovedIn on an install change, and AnnotationMovedIn on the app
	// it installs, name the export folder a move brings the app back from
	// (E-508): the operator then fills the app from it once.
	LabelMovedIn      = GroupVersion.Group + "/moved-in"
	AnnotationMovedIn = GroupVersion.Group + "/moved-in"
	// AnnotationMovedInBackup on an install change and its app names the
	// backup of a lost cell a move brings the app back from (E-522);
	// LabelMovedIn is then "backups".
	AnnotationMovedInBackup = GroupVersion.Group + "/moved-in-backup"
)
