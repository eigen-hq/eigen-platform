package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// VulnCounts are known vulnerabilities by severity, each counted once
// (E-606).
type VulnCounts struct {
	// +optional
	Critical int32 `json:"critical,omitempty"`
	// +optional
	High int32 `json:"high,omitempty"`
	// +optional
	Medium int32 `json:"medium,omitempty"`
	// +optional
	Low int32 `json:"low,omitempty"`
	// +optional
	Unknown int32 `json:"unknown,omitempty"`
}

// Total is all of them.
func (c VulnCounts) Total() int32 { return c.Critical + c.High + c.Medium + c.Low + c.Unknown }

// VulnImage is what the scan found in one image of an app.
type VulnImage struct {
	Image string `json:"image"`
	// OS is the image's system, such as "debian 13.8"; empty without one.
	// +optional
	OS string `json:"os,omitempty"`
	// +optional
	Counts VulnCounts `json:"counts,omitzero"`
	// Fixable are those a newer version of their package fixes.
	// +optional
	Fixable VulnCounts `json:"fixable,omitzero"`
	// Unread says why the image was not scanned; empty when it was.
	// +optional
	Unread string `json:"unread,omitempty" said:"platform"`
}

// VulnCheck is what the daily scan of an app's images for known
// vulnerabilities found (E-606). The list of each lives in the cell's
// registry, per image; the API serves it.
type VulnCheck struct {
	At metav1.Time `json:"at"`
	// Database is when the copy of the vulnerability database the scan
	// asked was built.
	// +optional
	Database *metav1.Time `json:"database,omitempty"`
	// Counts are the app's, a vulnerability in several images once.
	// +optional
	Counts VulnCounts `json:"counts,omitzero"`
	// +optional
	Fixable VulnCounts `json:"fixable,omitzero"`
	// +optional
	// +listType=atomic
	Images []VulnImage `json:"images,omitempty"`
	// Update is the catalog's newer version of the app, which may carry the
	// fixes; empty when there is none.
	// +optional
	Update string `json:"update,omitempty"`
}

// Urgent is whether a critical or high vulnerability has a fix.
func (c *VulnCheck) Urgent() bool {
	return c != nil && c.Fixable.Critical+c.Fixable.High > 0
}
