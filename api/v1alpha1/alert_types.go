package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// Alert is what the sensor saw an app do while it runs (E-516): one per
// app, rule and program, counted while it goes on. The platform API records
// it from the sensor's hits; the operator cuts the app off, has an agent
// sort it and tells the admins.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster
// +kubebuilder:printcolumn:name="App",type=string,JSONPath=`.spec.app`
// +kubebuilder:printcolumn:name="Rule",type=string,JSONPath=`.spec.rule`
// +kubebuilder:printcolumn:name="Verdict",type=string,JSONPath=`.status.verdict`
// +kubebuilder:printcolumn:name="Count",type=integer,JSONPath=`.status.count`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type Alert struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   AlertSpec   `json:"spec"`
	Status AlertStatus `json:"status,omitempty"`
}

// +kubebuilder:validation:XValidation:rule="self == oldSelf",message="what the sensor saw is immutable"
type AlertSpec struct {
	// +kubebuilder:validation:Pattern=`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`
	App string `json:"app"`
	// AppUID is the app it was seen in: one installed again under the name
	// is another.
	// +kubebuilder:validation:MaxLength=64
	AppUID string `json:"appUID"`
	// +kubebuilder:validation:Enum=miner;reverse-shell;secrets;shell;new-program;fan-out
	Rule string `json:"rule"`
	// What the sensor saw first. Program, Command and the rest come from the
	// app: whatever it chose to call them.
	// +kubebuilder:validation:MaxLength=1024
	Program string `json:"program"`
	// +kubebuilder:validation:MaxLength=1024
	Command string `json:"command,omitempty"`
	// +kubebuilder:validation:MaxLength=256
	Parent string `json:"parent,omitempty"`
	// File it read, for secrets.
	// +kubebuilder:validation:MaxLength=1024
	File string `json:"file,omitempty"`
	// Connection its input or output went to, for a reverse shell; for
	// fan-out how many addresses it reached in a minute, and some of them.
	// +kubebuilder:validation:MaxLength=256
	Connection string `json:"connection,omitempty"`
	// +kubebuilder:validation:MaxLength=253
	Pod string `json:"pod,omitempty"`
	// Sandboxed: seen inside the sandbox of own apps (gVisor).
	Sandboxed bool `json:"sandboxed,omitempty"`
}

// The verdicts on an alert.
const (
	// VerdictHarmless: what the app does for its job.
	VerdictHarmless = "harmless"
	// VerdictMalicious: what an attacker does.
	VerdictMalicious = "malicious"
	// VerdictUnsure: the agent could not tell; a person decides.
	VerdictUnsure = "unsure"
)

type AlertStatus struct {
	// Count is how often the sensor saw it, from FirstAt to LastAt.
	// +kubebuilder:validation:Minimum=0
	Count   int32        `json:"count,omitempty"`
	FirstAt *metav1.Time `json:"firstAt,omitempty"`
	LastAt  *metav1.Time `json:"lastAt,omitempty"`
	// Cut is the change that cut the app off for it.
	// +kubebuilder:validation:MaxLength=253
	Cut string `json:"cut,omitempty"`
	// Task is the agent's task that sorts it.
	// +kubebuilder:validation:MaxLength=253
	Task string `json:"task,omitempty"`
	// Verdict is the agent's, or an admin's (Decided), empty until one
	// sorted the alert.
	// +kubebuilder:validation:Enum=harmless;malicious;unsure
	Verdict string `json:"verdict,omitempty"`
	// Reason is the agent's or the admin's, in plain words.
	// +kubebuilder:validation:MaxLength=2000
	Reason   string       `json:"reason,omitempty"`
	SortedAt *metav1.Time `json:"sortedAt,omitempty"`
	// ToldAt: the admins were told.
	ToldAt *metav1.Time `json:"toldAt,omitempty"`
	// Decided is the admin who set the verdict, and when: the agent's
	// verdict does not change it any more.
	Decided *AlertDecision `json:"decided,omitempty"`
}

// AlertDecision is an admin's decision on an alert.
type AlertDecision struct {
	By string `json:"by"`
	// +optional
	ByID string      `json:"byID,omitempty"`
	At   metav1.Time `json:"at"`
}

// Acts says whether the platform cuts an app off at once on rule, before
// anyone looks: what no app does for a good reason (E-516).
func Acts(rule string) bool {
	return rule == "miner" || rule == "reverse-shell" || rule == "secrets" || rule == "fan-out"
}

// TaskAlert is the kind of a task that sorts an alert of the sensor, and
// AlertCalls the operations its agent may call, whatever its tools are: what
// the app chose to call its programs steers it, so it reads that app and
// decides nothing but its verdict (E-517).
const TaskAlert = "alert"

var AlertCalls = []string{"getApp", "listPods", "appLogs", "appEvents", "appUsage", "listChanges", "getChange",
	"getMalware", "listBackups", "getAlert", "sortAlert"}

// +kubebuilder:object:root=true
type AlertList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []Alert `json:"items"`
}

func init() {
	register(&Alert{}, &AlertList{})
}
