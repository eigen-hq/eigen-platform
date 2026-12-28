package controller

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"

	"sigs.k8s.io/yaml"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
)

// parseManifest reads an App file, or a bare App spec, strictly: a field
// the App does not know is a mistake to show, not to drop. The owner is
// the deploy's to set.
func parseManifest(text string) (*cellv1.AppSpec, string, error) {
	// A manifest written for an earlier release still works (E-670).
	js, err := format.AppJSON([]byte(text))
	if err != nil {
		return nil, "", err
	}
	var doc struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(js, &doc); err != nil {
		return nil, "", err
	}
	if js, err = cell.AppSpecJSON(js); err != nil {
		return nil, "", err
	}
	var spec cellv1.AppSpec
	dec := json.NewDecoder(bytes.NewReader(js))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&spec); err != nil {
		return nil, "", plainJSON(err)
	}
	// Nobody's manifest makes an app personal or a person's assistant:
	// only the switch in internal/api/ownassistant.go sets that (E-503).
	spec.Owner, spec.Assistant = "", nil
	return &spec, cmp.Or(doc.Metadata.Name, spec.Title), nil
}

// composeServices lists a Compose file's services and its project name:
// its name, else its first service.
func composeServices(text string) ([]string, string, error) {
	if err := format.TooLarge([]byte(text)); err != nil {
		return nil, "", err
	}
	var doc struct {
		Name     string         `json:"name"`
		Services map[string]any `json:"services"`
	}
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return nil, "", err
	}
	if len(doc.Services) == 0 {
		return nil, "", errors.New("it has no services")
	}
	services := make([]string, 0, len(doc.Services))
	for s := range doc.Services {
		services = append(services, s)
	}
	sort.Strings(services)
	return services, cmp.Or(doc.Name, services[0]), nil
}

// unreadFile is what a person reads when file, from their repository or as
// they sent it, cannot be read: where to look, and the parser's own words last.
func unreadFile(file string, err error) string {
	why := "something in it is not written the way such a file has to be"
	if line := cell.YAMLLine(err); line > 0 {
		why = fmt.Sprintf("there is a mistake in line %d or just before it", line)
	}
	return cell.Failure{What: file + " cannot be read", Why: why, Next: "Correct it where the app comes from, then try again", Raw: err.Error()}.String()
}

var notName = regexp.MustCompile(`[^a-z0-9-]+`)

// appNameFrom makes a proposed app name of s: lowercase letters, digits
// and dashes, starting with a letter, at most 40.
func appNameFrom(s string) string {
	s = strings.Trim(notName.ReplaceAllString(strings.ToLower(s), "-"), "-")
	s = strings.TrimLeft(s, "0123456789-")
	if len(s) > 40 {
		s = strings.TrimRight(s[:40], "-")
	}
	if cellv1.PlatformName(s) || s == "" {
		s = "app-" + strings.TrimPrefix(s, "cell-")
	}
	return strings.TrimRight(s, "-")
}

// imageOf is the image an app runs, repository:tag@digest, or "".
func imageOf(s *cellv1.AppSpec) string {
	if s.Source.Image == nil || s.Source.Image.Repository == "" {
		return ""
	}
	img := s.Source.Image.Repository + ":" + cmp.Or(s.Source.Image.Tag, s.Version)
	if dg := s.Digests[s.Version]; dg != "" {
		img += "@" + string(dg)
	}
	return img
}

// udpPorts puts the UDP ports an image declares into the plan as ports of
// the cell's address (E-214) and says which ones it leaves out.
func udpPorts(spec *cellv1.AppSpec, ports []int32) string {
	// An app holds at most 16 ports; more is a range, which the cell does
	// not open yet.
	if len(ports) > 16 {
		return fmt.Sprintf(" It declares %d UDP ports, a range: open the ones it needs on the app's page.", len(ports))
	}
	note := ""
	for _, n := range ports {
		if n == cell.TurnPort {
			// A TURN server of its own: the cell's shared one serves calls
			// in its place (E-252).
			spec.Needs.Turn = true
			note += fmt.Sprintf(" It wants UDP %d for calls: it gets the cell's own server for calls instead. Ask an agent to point the app's settings there.", n)
			continue
		}
		if cellv1.CellPort("UDP", n) {
			note += fmt.Sprintf(" It listens on UDP %d, which the cell keeps for itself: open it on another port on the app's page.", n)
			continue
		}
		spec.Access.Ports = append(spec.Access.Ports, cellv1.Port{Name: fmt.Sprintf("udp-%d", n), Port: n, Protocol: "UDP", Description: "UDP port the image declares"})
	}
	return note
}

// portsNote names the ports a change opens or moves, as the approval
// rules see them, so whoever approves sees the exposure without reading
// the manifest.
func portsNote(app string, before, after cellv1.Access) string {
	var list []string
	for _, p := range after.Ports {
		if !cellv1.OpensPorts(app, before, cellv1.Access{Ports: []cellv1.Port{p}, Service: after.Service}) {
			continue
		}
		to := portKey(p)
		if p.Target() != p.Port {
			to += fmt.Sprintf(" to port %d", p.Target())
		}
		if svc := cmp.Or(p.Service, after.Service); svc != "" {
			if name, err := cellv1.ServiceName(svc, app); err == nil {
				svc = name
			}
			to += " of " + svc
		}
		list = append(list, to)
	}
	for _, h := range after.Hosts {
		if cellv1.OpensPorts(app, before, cellv1.Access{Hosts: []cellv1.Host{h}, Service: after.Service, Port: after.Port}) {
			list = append(list, "host "+h.Subdomain)
		}
	}
	if len(list) == 0 {
		return ""
	}
	return " Opens " + strings.Join(list, ", ") + " on the cell's address."
}

func portKey(p cellv1.Port) string {
	return fmt.Sprintf("%s %d", cmp.Or(string(p.Protocol), "TCP"), p.Port)
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if len(s) > 300 {
		s = strings.ToValidUTF8(s[:300], "") + "..."
	}
	return s
}

// plainJSON says what is wrong with a manifest's field in words, not Go's
// (E-519): "the field needs.models holds a text, where a list belongs".
func plainJSON(err error) error {
	var typ *json.UnmarshalTypeError
	if errors.As(err, &typ) {
		kinds := map[string]string{"string": "a text", "number": "a number", "object": "a set of fields", "array": "a list", "bool": "true or false"}
		want := "a set of fields"
		switch typ.Type.Kind() {
		case reflect.String:
			want = "a text"
		case reflect.Slice, reflect.Array:
			want = "a list"
		case reflect.Bool:
			want = "true or false"
		case reflect.Int, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint32, reflect.Uint64, reflect.Float32, reflect.Float64:
			want = "a number"
		}
		return fmt.Errorf("the field %s holds %s, where %s belongs", typ.Field, cmp.Or(kinds[typ.Value], typ.Value), want)
	}
	if f, ok := strings.CutPrefix(err.Error(), "json: unknown field "); ok {
		return fmt.Errorf("the field %s is not part of an app manifest; check its spelling and indentation", f)
	}
	return err
}
