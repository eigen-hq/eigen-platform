package v1alpha1

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"slices"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/eigen-hq/eigen-platform/internal/inwords"
)

// Internet tells whether the app reaches the internet on ports 80 and 443
// (E-491): what its manifest says, else a company app does and a person's
// own app does not.
func (s *AppSpec) Internet() bool {
	if s.Needs.Internet != nil {
		return *s.Needs.Internet
	}
	return s.Owner == ""
}

// HoldsCopy tells whether the app works on a copy of company data (E-493).
func (s *AppSpec) HoldsCopy() bool {
	return s.Needs.Database != nil && s.Needs.Database.CopyOf != nil
}

// Inside tells whether an app reaches nothing outside the cell: a person's
// own app its owner opened nothing for. It is told no name from outside
// either, as a question for one can carry data out.
func (s *AppSpec) Inside() bool {
	return s.Owner != "" && !s.Internet() && len(s.Needs.Outbound) == 0
}

// Names tells whether the manifest names a setting for the whole cell, such as
// "company": its pods carry it, so a new one restarts them (E-1247).
func (s *AppSpec) Names(setting string) bool {
	b, err := json.Marshal(s)
	return err == nil && bytes.Contains(b, []byte(".cell."+setting))
}

// The wishes of an own app that are no outbound port.
const (
	WishInternet = "internet"
	WishModels   = "models"
)

// OwnRoom is the most a volume or the database of a person's own app holds
// (E-500); a copy of company data an admin approved may hold more.
var OwnRoom = resource.MustParse("10Gi")

// OwnDatabaseMemory is the most memory the database of an own app gets
// (E-500); one with a copy of company data keeps what the copy got.
var OwnDatabaseMemory = resource.MustParse("2Gi")

// What a container of an app asks for and may use where it names nothing
// (E-601): every app's namespace gives it these, an own app's asks for
// OwnMemoryRequest and is held to less (E-500).
var (
	AppMemoryRequest = resource.MustParse("128Mi")
	AppMemoryLimit   = resource.MustParse("1Gi")
	OwnMemoryRequest = resource.MustParse("64Mi")
	// A computer asks for what it holds while nothing runs on it.
	ComputerMemoryRequest = resource.MustParse("64Mi")
)

// PodsMemory is the memory each pod of a new app of s requests, as the
// operator makes them and the scheduler counts them: the app's own (its
// containers, each with its namespace's default where it names none), the
// cache, its computer, a database with what archives it. A chart's pods show
// only once they run: its values say what it asks for at least.
func (s *AppSpec) PodsMemory() []int64 {
	ask := func(r corev1.ResourceRequirements) int64 {
		if m := r.Requests.Memory().Value(); m > 0 {
			return m
		}
		if m := r.Limits.Memory().Value(); m > 0 {
			return m // Kubernetes asks for the limit then
		}
		if s.Owner != "" {
			return OwnMemoryRequest.Value()
		}
		return AppMemoryRequest.Value()
	}
	var pods []int64
	if img := s.Source.Image; img != nil {
		m := ask(img.Resources)
		for _, c := range img.Containers {
			m += ask(c.Resources)
		}
		pods = append(pods, m)
	}
	if h := s.Source.Helm; h != nil && h.Values != nil {
		var values any
		if json.Unmarshal(h.Values.Raw, &values) == nil {
			pods = requested(values, pods)
		}
	}
	if c := s.Needs.Cache; c != nil {
		pods = append(pods, cmp.Or(c.Memory.Value(), 256<<20))
	}
	if m := s.Needs.Computer; m != nil {
		pods = append(pods, cmp.Or(m.Resources.Requests.Memory().Value(), ComputerMemoryRequest.Value()))
	}
	if db := s.Needs.Database; db != nil {
		mysql := db.Engine == "mariadb" || db.Engine == "mysql"
		names := ask(corev1.ResourceRequirements{}) // what its namespace gives a container that names none
		var m int64
		switch {
		case db.Memory != nil:
			m = db.Memory.Value()
		case mysql:
			m = 256 << 20
		default:
			m = names
		}
		if !mysql && s.Owner == "" {
			m += names // what archives a Postgres runs beside it
		}
		pods = append(pods, m)
	}
	return pods
}

// requested adds each resources.requests.memory in a chart's values to
// found, but for the parts that are off.
func requested(v any, found []int64) []int64 {
	switch v := v.(type) {
	case []any:
		for _, x := range v {
			found = requested(x, found)
		}
	case map[string]any:
		if v["enabled"] == false {
			return found
		}
		if r, ok := v["requests"].(map[string]any); ok {
			if q, err := resource.ParseQuantity(fmt.Sprint(r["memory"])); err == nil && q.Sign() > 0 {
				found = append(found, q.Value())
			}
		}
		for _, x := range v {
			found = requested(x, found)
		}
	}
	return found
}

// Disks is the size of each volume a new app of s gets, its database's too. A
// chart's own are not known.
func (s *AppSpec) Disks() []int64 {
	var out []int64
	for _, v := range s.Needs.Volumes {
		out = append(out, v.Size.Value())
	}
	if m := s.Needs.Computer; m != nil && s.CopyOf == nil { // a copy gets none
		size := m.Room()
		out = append(out, size.Value())
	}
	if d := s.Needs.Database; d != nil {
		size := d.Room()
		out = append(out, size.Value())
	}
	return out
}

// Own keeps of n what an own app may have (E-492) and says what it leaves
// out, in a person's words. What is its own (database, cache, bucket,
// files, secrets) stays, the cell's models and malware check it shares by a
// login with limits, and its mail login sends nothing. Everything else of
// the cell belongs to others or opens a way out: a company database it
// gets as a copy (E-493), never a login to it.
func (n *Needs) Own() (left []string) {
	for what, has := range map[string]bool{
		"the company's database " + n.SharedDatabase: n.SharedDatabase != "",
		"speech":                          n.Speech,
		"writing to the cell's knowledge": n.Context,
		"the cell's relay for calls":      n.Turn,
		"a call server":                   n.SFU != nil,
		"people's mailboxes":              n.Mailboxes,
		"a bucket open to the internet":   n.BucketPublic,
		"a certificate for ports":         n.Certificate,
	} {
		if has {
			left = append(left, what)
		}
	}
	// No volume or database holds more than OwnRoom (E-500): one person's
	// app does not fill the machines' disks.
	clamp := func(what string, q *resource.Quantity) {
		if q.Cmp(OwnRoom) > 0 {
			left = append(left, fmt.Sprintf("room beyond %s for %s", inwords.Size(OwnRoom.Value()), what))
			*q = OwnRoom.DeepCopy()
		}
	}
	if n.Computer != nil {
		m := *n.Computer
		clamp("its computer", &m.Size)
		n.Computer = &m
	}
	n.Volumes = slices.Clone(n.Volumes)
	for i := range n.Volumes {
		clamp("volume "+n.Volumes[i].Name, &n.Volumes[i].Size)
	}
	if n.Database != nil {
		// Only an admin's yes puts a copy in (E-493): a deploy keeps the
		// one the app has, with its room.
		d := *n.Database
		d.CopyOf = nil
		clamp("the database", &d.Size)
		if d.Memory != nil && d.Memory.Cmp(OwnDatabaseMemory) > 0 {
			left = append(left, "database memory beyond "+inwords.Size(OwnDatabaseMemory.Value()))
			m := OwnDatabaseMemory.DeepCopy()
			d.Memory = &m
		}
		n.Database = &d
	}
	slices.Sort(left)
	*n = Needs{Database: n.Database, Volumes: n.Volumes, Secrets: n.Secrets, Credentials: n.Credentials, Models: n.Models, Cache: n.Cache, Computer: n.Computer,
		Bucket: n.Bucket, MalwareScan: n.MalwareScan, Mail: n.Mail, Optional: withoutTurn(n.Optional), Outbound: n.Outbound, Internet: n.Internet}
	return left
}

// withoutTurn is optional without turn, for an app that has no TURN: the
// CRD refuses an optional need the app does not declare.
func withoutTurn(optional []string) []string {
	return slices.DeleteFunc(slices.Clone(optional), func(o string) bool { return o == "turn" })
}

// Wish is something outside its own walls a person's own app wants, which
// its owner allows or not (E-491).
type Wish struct {
	// Key names it: internet, models, or an entry of needs.outbound as
	// outbound:993/TCP, outbound:445/TCP@nas.office.lan.
	// +kubebuilder:validation:MaxLength=300
	Key string `json:"key"`
	// Text is what it wants to reach, after "It wants to reach": the fact
	// the network enforces, and in quotes what the app says it is for.
	// +kubebuilder:validation:MaxLength=600
	Text string `json:"text" said:"platform"`
}

// Key names an entry of needs.outbound among an app's wishes.
func (o Outbound) Key() string {
	k := fmt.Sprintf("outbound:%d/%s", o.Port, cmp.Or(o.Protocol, corev1.ProtocolTCP))
	if o.Address != "" {
		k += "@" + o.Address
	}
	return k
}

func (o Outbound) text() string {
	t := fmt.Sprintf("any server on the internet on port %d", o.Port)
	switch {
	case o.Address != "":
		t = fmt.Sprintf("%s in the company's own network on port %d", o.Address, o.Port)
	case o.Port == 0:
		t = "any server on the internet on every port"
	}
	if o.Purpose != "" {
		t += fmt.Sprintf(" (it says: %q)", o.Purpose)
	}
	return t
}

// Wishes are what an own app reaches outside its own walls. Its database,
// its cache, its bucket and its files are its own: no question.
func (s *AppSpec) Wishes() []Wish {
	if s.Owner == "" {
		return nil
	}
	var out []Wish
	if s.Internet() {
		out = append(out, Wish{Key: WishInternet, Text: "the internet"})
	}
	if len(s.Needs.Models) > 0 {
		out = append(out, Wish{Key: WishModels, Text: "the company's AI models"})
	}
	for _, o := range s.Needs.Outbound {
		out = append(out, Wish{Key: o.Key(), Text: o.text()})
	}
	return out
}

// Refuse takes the wishes of these keys out of the spec.
func (s *AppSpec) Refuse(keys []string) {
	if slices.Contains(keys, WishInternet) {
		s.Needs.Internet = nil
	}
	if slices.Contains(keys, WishModels) {
		s.Needs.Models = nil
		// Without models there is nothing for {{ .models.* }} to read.
		if img := s.Source.Image; img != nil {
			models := func(e corev1.EnvVar) bool { return refersTo(e, "models") }
			img.Env = slices.DeleteFunc(img.Env, models)
			for i := range img.Containers {
				img.Containers[i].Env = slices.DeleteFunc(img.Containers[i].Env, models)
			}
		}
	}
	s.Needs.Outbound = slices.DeleteFunc(s.Needs.Outbound, func(o Outbound) bool { return slices.Contains(keys, o.Key()) })
}

// Asks are the wishes of spec the person who started the deploy has not
// decided, after taking out the ones they refused. What they switched on
// themselves, and what the app they update reaches already (cur), is
// decided; what an app switched on for them is not.
//
// A new own app has the internet and the AI models without a question
// (E-1670), unless its manifest or its owner closed the internet. The spec
// then says so, so that an app from before keeps what its owner knows of it.
// One that holds company data asks.
func (d *DeploySpec) Asks(spec *AppSpec, cur *AppSpec) []Wish {
	own := spec.Owner != "" && !spec.IsAssistant()
	fresh := own && cur == nil && !spec.HoldsCopy()
	if own && spec.Needs.Internet == nil && !slices.Contains(d.Answers.Refused, WishInternet) && (fresh || cur != nil && cur.Internet()) {
		on := true
		spec.Needs.Internet = &on
	}
	spec.Refuse(d.Answers.Refused)
	var has []Wish
	if cur != nil {
		has = cur.Wishes()
	}
	if fresh {
		has = append(has, Wish{Key: WishInternet}, Wish{Key: WishModels})
	}
	on := func(b *SetupBlock) bool { return b != nil && b.Use }
	if st := d.Start; st != nil && st.Setup != nil && !st.Assistant {
		if on(st.Setup.Internet) {
			has = append(has, Wish{Key: WishInternet})
		}
		if on(st.Setup.Models) {
			has = append(has, Wish{Key: WishModels})
		}
	}
	return slices.DeleteFunc(spec.Wishes(), func(w Wish) bool {
		return slices.Contains(d.Answers.Allowed, w.Key) || slices.ContainsFunc(has, func(h Wish) bool { return h.Key == w.Key })
	})
}

// KeepCopy carries cur's copy of company data into s, with its room and
// memory (E-493): only an admin's yes puts one in, and what a deploy or a
// setup writes keeps it.
func (s *AppSpec) KeepCopy(cur *AppSpec) {
	c, d := cur.Needs.Database, s.Needs.Database
	if c == nil || c.CopyOf == nil || d == nil || s.Owner == "" || s.Owner != cur.Owner {
		return
	}
	d.CopyOf, d.Memory = c.CopyOf, c.Memory
	if c.Size.Cmp(d.Size) > 0 {
		d.Size = c.Size
	}
}
