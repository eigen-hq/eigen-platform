// Package vulns reads what the vulnerability scanner (Trivy) found in an
// image into the platform's own short form (E-606): one line per package
// and vulnerability, with its severity and the version that fixes it. The
// cell keeps one report per image in its registry; the operator counts them
// per app, the API serves them.
package vulns

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// StaleAfter is how old the database may get before the platform warns: it
// is refreshed every night.
const StaleAfter = 3 * 24 * time.Hour

// Severities, the most serious first.
var Severities = []string{"critical", "high", "medium", "low", "unknown"}

// Rank orders a severity: critical 4 down to unknown 0.
func Rank(s string) int {
	if i := slices.Index(Severities, s); i >= 0 {
		return len(Severities) - 1 - i
	}
	return 0
}

// Find is one known vulnerability of one package of an image.
type Find struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Package  string `json:"package"`
	// Installed is the version the image has, Fixed the first that fixes
	// it; empty while none does.
	Installed string `json:"installed"`
	Fixed     string `json:"fixed,omitempty"`
	// Title in the words of the database, at most maxTitle characters.
	Title string `json:"title,omitempty"`
	// Kind is where the package comes from: the system's ("debian") or a
	// language's ("npm", "gobinary", "composer").
	Kind string `json:"kind,omitempty"`
}

// Report is what the scan found in one image.
type Report struct {
	// Database is when the database it asked was built.
	Database time.Time `json:"database,omitzero"`
	Scanned  time.Time `json:"scanned"`
	OS       string    `json:"os,omitempty"`
	// Unread says why the image was not scanned; empty when it was.
	Unread string `json:"unread,omitempty" said:"platform"`
	Found  []Find `json:"found"`
}

// Meta is the database's metadata.json.
type Meta struct {
	Version    int       `json:"Version"`
	UpdatedAt  time.Time `json:"UpdatedAt"`
	NextUpdate time.Time `json:"NextUpdate"`
}

const maxTitle = 160

// kernel are the packages of a Linux kernel and its headers: an image
// carries them for building, but no container runs its own kernel. Their
// holes are the machine's kernel's, not the app's, and left out.
var kernel = regexp.MustCompile(`^(linux-(libc-dev|headers|image|modules|kbuild|tools|source)(-.*)?|kernel(-headers|-devel)?|linux-api-headers)$`)

// FromTrivy reads Trivy's JSON report (--format json).
func FromTrivy(raw []byte) (Report, error) {
	var t struct {
		Metadata struct {
			OS *struct {
				Family string `json:"Family"`
				Name   string `json:"Name"`
			} `json:"OS"`
		} `json:"Metadata"`
		Results []struct {
			Type            string `json:"Type"`
			Vulnerabilities []struct {
				VulnerabilityID  string `json:"VulnerabilityID"`
				PkgName          string `json:"PkgName"`
				InstalledVersion string `json:"InstalledVersion"`
				FixedVersion     string `json:"FixedVersion"`
				Severity         string `json:"Severity"`
				Title            string `json:"Title"`
			} `json:"Vulnerabilities"`
		} `json:"Results"`
	}
	if err := json.Unmarshal(raw, &t); err != nil {
		return Report{}, fmt.Errorf("the scanner's report: %w", err)
	}
	r := Report{Found: []Find{}}
	if os := t.Metadata.OS; os != nil {
		r.OS = strings.TrimSpace(os.Family + " " + os.Name)
	}
	for _, res := range t.Results {
		for _, v := range res.Vulnerabilities {
			if v.VulnerabilityID == "" || kernel.MatchString(v.PkgName) {
				continue
			}
			sev := strings.ToLower(v.Severity)
			if !slices.Contains(Severities, sev) {
				sev = "unknown"
			}
			title := strings.Join(strings.Fields(v.Title), " ")
			if len(title) > maxTitle {
				title = strings.ToValidUTF8(title[:maxTitle-3], "") + "..."
			}
			r.Found = append(r.Found, Find{ID: v.VulnerabilityID, Severity: sev, Package: v.PkgName, Installed: v.InstalledVersion,
				Fixed: strings.TrimSpace(v.FixedVersion), Title: title, Kind: res.Type})
		}
	}
	return r, nil
}

// Vuln is one vulnerability of an app with every package it is in.
type Vuln struct {
	ID       string `json:"id"`
	Severity string `json:"severity"`
	Title    string `json:"title,omitempty"`
	// Fixable: a newer version of a package it is in fixes it.
	Fixable  bool  `json:"fixable"`
	Packages []Pkg `json:"packages"`
}

// Pkg is a package a vulnerability is in.
type Pkg struct {
	Name      string `json:"name"`
	Installed string `json:"installed"`
	Fixed     string `json:"fixed,omitempty"`
	Kind      string `json:"kind,omitempty"`
	Image     string `json:"image,omitempty"`
}

// Group joins the finds of several images by vulnerability, the most
// serious first, then the fixable ones.
func Group(reports map[string]Report) []Vuln {
	by := map[string]*Vuln{}
	images := make([]string, 0, len(reports))
	for img := range reports {
		images = append(images, img)
	}
	slices.Sort(images)
	for _, img := range images {
		for _, f := range reports[img].Found {
			v := by[f.ID]
			if v == nil {
				v = &Vuln{ID: f.ID, Severity: f.Severity, Title: f.Title}
				by[f.ID] = v
			}
			if Rank(f.Severity) > Rank(v.Severity) {
				v.Severity = f.Severity
			}
			v.Title = cmp.Or(v.Title, f.Title)
			v.Fixable = v.Fixable || f.Fixed != ""
			p := Pkg{Name: f.Package, Installed: f.Installed, Fixed: f.Fixed, Kind: f.Kind, Image: img}
			if !slices.Contains(v.Packages, p) {
				v.Packages = append(v.Packages, p)
			}
		}
	}
	out := make([]Vuln, 0, len(by))
	for _, v := range by {
		out = append(out, *v)
	}
	slices.SortFunc(out, func(a, b Vuln) int {
		if c := cmp.Compare(Rank(b.Severity), Rank(a.Severity)); c != 0 {
			return c
		}
		if a.Fixable != b.Fixable {
			if a.Fixable {
				return -1
			}
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// Count counts the vulnerabilities by severity, each once: all, and those
// with a fix.
func Count(vs []Vuln) (all, fixable cellv1.VulnCounts) {
	for _, v := range vs {
		add(&all, v.Severity)
		if v.Fixable {
			add(&fixable, v.Severity)
		}
	}
	return all, fixable
}

func add(c *cellv1.VulnCounts, sev string) {
	switch sev {
	case "critical":
		c.Critical++
	case "high":
		c.High++
	case "medium":
		c.Medium++
	case "low":
		c.Low++
	default:
		c.Unknown++
	}
}
