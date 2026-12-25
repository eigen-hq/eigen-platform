package v1alpha1

import (
	"slices"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Request is what someone of the company asked for (E-494): an app, access
// to one, or their own app for the company. It belongs to one person; the
// admin's view joins the requests for the same. Only the platform API
// writes it.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster
// +kubebuilder:printcolumn:name="Kind",type=string,JSONPath=`.spec.kind`
// +kubebuilder:printcolumn:name="Person",type=string,JSONPath=`.spec.person.name`
// +kubebuilder:printcolumn:name="State",type=string,JSONPath=`.status.state`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type Request struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   RequestSpec   `json:"spec"`
	Status RequestStatus `json:"status,omitempty"`
}

// The kinds of a request.
const (
	RequestApp    = "app"
	RequestAccess = "access"
	RequestShare  = "share"
)

// The states of a request.
const (
	RequestSent      = "sent"
	RequestLooking   = "looking"
	RequestQuestion  = "question"
	RequestApproved  = "approved"
	RequestSetup     = "setup"
	RequestReady     = "ready"
	RequestDeclined  = "declined"
	RequestWithdrawn = "withdrawn"
)

// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="what someone asked for is immutable; what they add is in its messages"
type RequestSpec struct {
	// +kubebuilder:validation:Enum=app;access;share
	Kind   string    `json:"kind"`
	Person Requester `json:"person"`
	// Via is how they asked: assistant, or app/<name> for a workspace tool;
	// empty for a client of the platform's own.
	// +kubebuilder:validation:MaxLength=60
	Via string `json:"via,omitempty"`
	// What they want to do with it, in their words.
	// +kubebuilder:validation:MaxLength=2000
	What string `json:"what,omitempty"`
	// For is who it is for: me, groups (Groups) or everyone.
	// +kubebuilder:validation:Enum=me;groups;everyone
	For string `json:"for"`
	// +kubebuilder:validation:MaxItems=16
	Groups []string `json:"groups,omitempty"`
	// Until is the day it matters by, such as 2027-01-31.
	// +kubebuilder:validation:Pattern=`^[0-9]{4}-[0-9]{2}-[0-9]{2}$`
	Until string `json:"until,omitempty"`
	// Product is a name or link they like.
	// +kubebuilder:validation:MaxLength=300
	Product string `json:"product,omitempty"`
	// Catalog is the catalog's app they picked.
	// +kubebuilder:validation:MaxLength=63
	Catalog string `json:"catalog,omitempty"`
	// App is the app they want access to, or their own to share, AppUID the
	// installation they meant.
	// +kubebuilder:validation:MaxLength=40
	App string `json:"app,omitempty"`
	// +kubebuilder:validation:MaxLength=36
	AppUID string `json:"appUID,omitempty"`
}

type RequestStatus struct {
	// +kubebuilder:validation:Enum=sent;looking;question;approved;setup;ready;declined;withdrawn
	State string `json:"state,omitempty"`
	// ChangedAt is when the person last had something new to see: no two
	// changes of the cell's requests share one, so it is also the place to
	// read on from.
	ChangedAt metav1.MicroTime `json:"changedAt,omitempty"`
	// Why is the reason of a no, or why it was withdrawn.
	// +kubebuilder:validation:MaxLength=1000
	Why string `json:"why,omitempty"`
	// +kubebuilder:validation:MaxItems=50
	Messages []RequestMessage `json:"messages,omitempty"`
	// Task is the agent's that prepares it, Found what it found.
	Task  string        `json:"task,omitempty"`
	Found *RequestFound `json:"found,omitempty"`
	// Deploy reads, and after the yes installs, what comes from outside the
	// catalog or shares their own app.
	Deploy string `json:"deploy,omitempty"`
	// Decision is the last yes or no.
	Decision *RequestDecision `json:"decision,omitempty"`
	// Failed is how the last yes went wrong: the request is back with the
	// admin.
	// +kubebuilder:validation:MaxLength=2000
	Failed string `json:"failed,omitempty" said:"platform"`
	// App is the app it led to.
	App string `json:"app,omitempty"`
	// Heard is, by app, the change of the request it last took (E-495).
	Heard map[string]metav1.MicroTime `json:"heard,omitempty"`
	// Mailed is the step the person was last told of by mail, Told whether the
	// admins heard that it waits.
	Mailed string `json:"mailed,omitempty"`
	Told   bool   `json:"told,omitempty"`
}

type RequestMessage struct {
	At metav1.Time `json:"at"`
	// By is the account's name; Admin says that one who decides wrote it.
	By    string `json:"by"`
	Admin bool   `json:"admin,omitempty"`
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=2000
	Text string `json:"text"`
}

// RequestFound is what the agent found for a request no rule settles
// (E-496): its words, shown to the admin as the agent's.
type RequestFound struct {
	By string      `json:"by"`
	At metav1.Time `json:"at"`
	// Catalog is the catalog's app that does it.
	Catalog string         `json:"catalog,omitempty"`
	Source  *RequestSource `json:"source,omitempty"`
	// +kubebuilder:validation:MaxLength=400
	Summary string `json:"summary"`
	// +kubebuilder:validation:MaxItems=3
	// +kubebuilder:validation:items:MaxLength=200
	Concerns []string `json:"concerns,omitempty"`
}

// RequestSource is an app outside the catalog.
type RequestSource struct {
	// +kubebuilder:validation:Enum=image;git
	Kind string `json:"kind"`
	// +kubebuilder:validation:MaxLength=500
	URL string `json:"url"`
	// +kubebuilder:validation:MaxLength=200
	Ref string `json:"ref,omitempty"`
}

// RequestDecision is an admin's yes or no and what the yes does.
type RequestDecision struct {
	By   string      `json:"by"`
	ByID string      `json:"byID"`
	At   metav1.Time `json:"at"`
	// Way: catalog, access, share or source; empty for a no.
	// +kubebuilder:validation:Enum=catalog;access;share;source
	// +optional
	Way string `json:"way,omitempty"`
	// App is the app's name, Groups who opens it (none: everyone).
	App    string   `json:"app,omitempty"`
	Groups []string `json:"groups,omitempty"`
	// Gets are the ids of what the slip showed the app gets past itself: a
	// change that wants more waits for an admin (E-496).
	// +kubebuilder:validation:MaxItems=64
	Gets []string `json:"gets,omitempty"`
	// Change is the change that carries it out.
	Change string `json:"change,omitempty"`
	// People join Group, the app's own or one that has access; each gets in
	// once the app is there.
	Group string `json:"group,omitempty"`
}

// Open tells whether the request waits for a decision or an answer.
func (r *Request) Open() bool {
	return slices.Contains([]string{RequestSent, RequestLooking, RequestQuestion}, r.Status.State)
}

// Runs tells whether a yes is being carried out.
func (r *Request) Runs() bool {
	return r.Status.State == RequestApproved || r.Status.State == RequestSetup
}

// +kubebuilder:object:root=true
type RequestList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Request `json:"items"`
}

func init() {
	register(&Request{}, &RequestList{})
}
