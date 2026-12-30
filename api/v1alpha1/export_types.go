package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Export is one copy of everything the company has in the cell, in open
// formats, in the folder exports/<folder> of the backup target (E-507).
// The operator writes each app's part, the API the cell's own parts and,
// last, export.json, which marks it complete.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster
// +kubebuilder:printcolumn:name="Folder",type=string,JSONPath=`.spec.folder`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Completed",type=date,JSONPath=`.status.completedAt`
type Export struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   ExportSpec   `json:"spec"`
	Status ExportStatus `json:"status,omitempty"`
}

type ExportSpec struct {
	// Folder is the export's folder under exports/ of the backup target:
	// the cell's domain and the UTC time it started.
	// +kubebuilder:validation:Pattern=`^[a-z0-9][a-z0-9.-]{0,120}$`
	// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="folder is immutable"
	Folder string `json:"folder"`
	// Reason: "by <who>" for one started by hand, "scheduled" for one the
	// schedule started.
	Reason string `json:"reason,omitempty"`
	// By is the person who started it.
	By string `json:"by,omitempty"`
}

// ExportStatus is written by two: the operator owns Apps and AppsDone, the
// API everything else. Each writes its fields with a merge patch.
type ExportStatus struct {
	Phase       RunPhase     `json:"phase,omitempty"`
	Message     string       `json:"message,omitempty"`
	StartedAt   *metav1.Time `json:"startedAt,omitempty"`
	CompletedAt *metav1.Time `json:"completedAt,omitempty"`
	// Apps are the apps' parts, in the order they ran.
	Apps []ExportedApp `json:"apps,omitempty"`
	// AppsDone: every app's job ran.
	AppsDone bool `json:"appsDone,omitempty"`
	// Parts are the cell's own parts: people, groups, mail, knowledge,
	// settings, manifests.
	Parts []ExportPart `json:"parts,omitempty"`
	// Left is what did not move, each with what to do.
	Left []ExportLeft `json:"left,omitempty"`
}

// ExportedApp is one app's part of an export.
type ExportedApp struct {
	Name  string   `json:"name"`
	Title string   `json:"title,omitempty"`
	Phase RunPhase `json:"phase"`
	// Message says why the part failed, or what runs now.
	Message string `json:"message,omitempty" said:"platform"`
	// Volumes are the app's volumes in files/.
	Volumes []string `json:"volumes,omitempty"`
	Files   int64    `json:"files,omitempty"`
	Bytes   int64    `json:"bytes,omitempty"`
	// Database is the engine of the dump in database/, if any.
	Database      string `json:"database,omitempty"`
	DatabaseBytes int64  `json:"databaseBytes,omitempty"`
	// Bucket: the objects of the app's bucket are in bucket/.
	Bucket        bool  `json:"bucket,omitempty"`
	BucketObjects int64 `json:"bucketObjects,omitempty"`
	BucketBytes   int64 `json:"bucketBytes,omitempty"`
	// Keys is how many of the app's keys are in keys/<Secret>/<key>: what
	// the cell made for it and people entered for it (E-501, E-521).
	Keys int64 `json:"keys,omitempty"`
	// Seal is set where the part is encrypted, a person's assistant (E-1669):
	// it tells the key that opens it from a wrong one.
	Seal string `json:"seal,omitempty"`
	// Hooks are how the app's backup hooks went around its part (E-402).
	Hooks []HookResult `json:"hooks,omitempty"`
}

// ExportPart is one of the cell's own parts of an export.
type ExportPart struct {
	// Name: people, groups, mail, knowledge, settings or manifests.
	Name    string   `json:"name"`
	Phase   RunPhase `json:"phase"`
	Message string   `json:"message,omitempty" said:"platform"`
	// Count is what the part holds: people, groups, mailboxes (with
	// Messages), entries, settings or apps.
	Count    int64 `json:"count,omitempty"`
	Messages int64 `json:"messages,omitempty"`
	Bytes    int64 `json:"bytes,omitempty"`
}

// ExportLeft is something that did not move, why, and what to do.
type ExportLeft struct {
	What string `json:"what" said:"platform"`
	Why  string `json:"why" said:"platform"`
	Todo string `json:"todo" said:"platform"`
}

// +kubebuilder:object:root=true
type ExportList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Export `json:"items"`
}

func init() {
	register(&Export{}, &ExportList{})
}
