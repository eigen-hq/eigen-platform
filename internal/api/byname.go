package api

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// An AI passes on what its person said: "take Lea Hoffmann into Vertrieb, for
// Eigen ERP too, and she leaves on 31 December", not lea, vertrieb, erp and
// 2026-12-31T22:59:59Z. The call says who and what is meant, so the platform
// puts in what the API takes (E-1219). What can be an id already is never
// looked up: it stays what it says.

// anID is how the names the API takes look: no capital, space or umlaut.
var anID = regexp.MustCompile(`^(\*|[a-z0-9][a-z0-9._-]*)$`)

// kindIn is of which kind the names in a field of a body are, and holdNames
// are the fields that hold more of them.
var (
	kindIn    = map[string]string{"app": "apps", "apps": "apps", "group": "groups", "groups": "groups", "parent": "groups", "reader": "users"}
	holdNames = []string{"patch", "access", "people", "members", "person", "steps", "command", "tool", "call"}
)

// asSaid puts the ids into p where it calls people, groups, apps and
// computers as people do, and the moment where it says a day, for an AI that
// calls op: an agent or a person's assistant. Nobody learns more by it than
// they may read anyway: another name stays as it is, and op answers.
func (s *Server) asSaid(ctx context.Context, c *Caller, op *callable, p *planOperation) error {
	if c.Role != RoleAgent && c.Via != ViaAssistant {
		return nil
	}
	if err := s.days(ctx, op, p); err != nil {
		return err
	}
	n := &namer{s: s, c: c, may: map[string]bool{}, quiet: slices.Contains([]string{"runPlan", "createTask", "createNote"}, op.ID)}
	parts := strings.Split(op.Path, "/")
	for i, part := range parts {
		in, ok := strings.CutPrefix(part, "{")
		if in = strings.TrimSuffix(in, "}"); !ok || p.Path[in] == "" || kindSays[parts[i-1]].list == "" {
			continue
		}
		var err error
		if p.Path[in], err = n.id(ctx, parts[i-1], p.Path[in]); err != nil {
			return err
		}
	}
	if app := p.Query["app"]; app != "" {
		var err error
		if p.Query["app"], err = n.id(ctx, "apps", app); err != nil {
			return err
		}
	}
	return n.fields(ctx, p.Body, strings.HasSuffix(op.Path, "/members"))
}

// callAsSaid does asSaid' work on a call an agent makes with a tool of its
// own, which comes as a plain request.
func (s *Server) callAsSaid(r *http.Request, c *Caller, rt route) (*http.Request, error) {
	named, err := operationOf(rt)
	if err != nil || named.ID == "" || named.ID == "callOperation" {
		return r, err
	}
	op, err := callableOf(named.ID)
	if err != nil || op.file {
		return r, err
	}
	p := planOperation{Path: strs{}, Query: strs{}}
	path, _ := op.takes["path"].(map[string]any)
	in, _ := path["properties"].(map[string]any)
	for name := range in {
		p.Path[name] = r.PathValue(name)
	}
	query := r.URL.Query()
	for name := range query {
		p.Query[name] = query.Get(name)
	}
	if op.takes["body"] != nil && r.Body != nil {
		raw, err := io.ReadAll(io.LimitReader(r.Body, maxCallBody))
		if err != nil {
			return r, err
		}
		r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(raw), r.Body))
		if json.Unmarshal(raw, &p.Body) != nil {
			return r, nil // the operation says what is wrong with it
		}
	}
	as := planOperation{Path: maps.Clone(p.Path), Query: maps.Clone(p.Query), Body: maps.Clone(p.Body)}
	if err := s.asSaid(r.Context(), c, op, &as); err != nil {
		return r, err
	}
	if maps.Equal(as.Path, p.Path) && maps.Equal(as.Query, p.Query) &&
		maps.EqualFunc(as.Body, p.Body, func(a, b json.RawMessage) bool { return bytes.Equal(a, b) }) {
		return r, nil
	}
	out, err := op.request(r.Context(), as)
	if err != nil {
		return r, err
	}
	out.Host, out.RemoteAddr, out.Header = r.Host, r.RemoteAddr, r.Header.Clone()
	out.Header.Del("Content-Length")
	return out, nil
}

// kindSays is how the platform says that nothing of a kind is called %s, and
// the operation that lists all of it.
var kindSays = map[string]struct{ none, list string }{
	"users":   {"Nobody here is called %s", "listUsers"},
	"groups":  {"There is no group called %s", "listGroups"},
	"apps":    {"There is no app called %s", "listApps"},
	"devices": {"There is no computer called %s", "listDevices"},
}

// namer finds what a caller means by a name.
type namer struct {
	s *Server
	c *Caller
	// quiet leaves a name nothing here has: it may be of something the same
	// call makes, or takes in from elsewhere.
	quiet bool
	all   inCell
	may   map[string]bool // kinds the caller may list
}

// known are the people, groups, apps and computers the caller may read of.
func (n *namer) known(ctx context.Context) error {
	if n.all != nil {
		return nil
	}
	all, err := n.s.known(ctx)
	if err != nil {
		return err
	}
	who, role := n.c.Username, roleAs(n.c)
	if n.c.Role == RoleAgent {
		who, role = taskOf(ctx).Requester.Name, cmp.Or(n.c.For, RoleAdmin)
	}
	for _, rt := range n.s.routes() {
		if kind := strings.TrimPrefix(rt.path, "/v0/"); rt.method == http.MethodGet && kindSays[kind].list != "" {
			n.may[kind] = mayFor(role, rt.role, rt.method+" "+rt.path)
		}
	}
	var apps cellv1.AppList
	if !n.may["apps"] {
		if err := n.s.Kube.List(ctx, &apps); err != nil {
			return err
		}
	}
	n.all = slices.DeleteFunc(all, func(k called) bool {
		if n.may[k.kind] {
			return false
		}
		i := slices.IndexFunc(apps.Items, func(a cellv1.App) bool { return k.kind == "apps" && a.Name == k.ids[0] })
		if i < 0 {
			return true
		}
		ok, err := n.s.mayUse(ctx, who, &apps.Items[i])
		return err != nil || !ok
	})
	return nil
}

// id is what the API calls the one thing of kind that people call name.
func (n *namer) id(ctx context.Context, kind, name string) (string, error) {
	if name = strings.TrimSpace(name); name == "" || anID.MatchString(name) {
		return name, nil
	}
	if err := n.known(ctx); err != nil {
		return "", err
	}
	if slices.ContainsFunc(n.all, func(k called) bool { return k.kind == kind && k.ids[0] == name }) {
		return name, nil // its own name comes before what others are called
	}
	var ids, near []string
	for _, k := range n.all {
		switch {
		case k.kind != kind:
		case k.is(name) || slices.ContainsFunc(k.ways, func(w string) bool { return strings.EqualFold(w, name) }):
			if !slices.Contains(ids, k.ids[0]) {
				ids = append(ids, k.ids[0])
			}
		case slices.ContainsFunc(strings.Fields(name), func(word string) bool {
			return len(word) > 2 && slices.ContainsFunc(k.ways, func(way string) bool { return mentions(way, word) })
		}):
			near = append(near, k.ids[0])
		}
	}
	says := kindSays[kind]
	switch {
	case len(ids) == 1:
		return ids[0], nil
	case !n.may[kind] || n.quiet:
		return name, nil
	case len(ids) > 1:
		return "", &Error{Status: http.StatusConflict, Code: "which-one", Msg: fmt.Sprintf("More than one here is called %s", name),
			Detail: "They are " + strings.Join(ids, ", ") + ". Nothing was done.",
			Next:   []Step{{Text: "Take the one the person means, or ask them.", Operation: says.list}}}
	}
	e := &Error{Status: http.StatusNotFound, Code: "none-called-so", Msg: fmt.Sprintf(says.none, name), Detail: "Nothing was done.",
		Next: []Step{{Text: "See what there is, and ask the person before you take another.", Operation: says.list}}}
	if len(near) > 0 {
		e.Detail = "These come close: " + strings.Join(near[:min(len(near), 8)], ", ") + ". Nothing was done."
	}
	return "", e
}

// fields does id's work in the fields of a body. people says that add and
// remove hold people.
func (n *namer) fields(ctx context.Context, body map[string]json.RawMessage, people bool) error {
	for field, raw := range body {
		if slices.Contains(holdNames, field) {
			as, err := n.within(ctx, field, raw)
			if err != nil {
				return err
			}
			body[field] = as
			continue
		}
		kind := kindIn[field]
		if people && (field == "add" || field == "remove") {
			kind = "users"
		}
		if kind == "" {
			continue
		}
		var one string
		var several []string
		var as any
		var err error
		switch {
		case json.Unmarshal(raw, &one) == nil:
			as, err = n.id(ctx, kind, one)
		case json.Unmarshal(raw, &several) == nil:
			for i := range several {
				if several[i], err = n.id(ctx, kind, several[i]); err != nil {
					break
				}
			}
			as = several
		default:
			continue
		}
		if err != nil {
			return err
		}
		if string(raw) == "null" {
			continue
		}
		if body[field], err = json.Marshal(as); err != nil {
			return err
		}
	}
	return nil
}

// within does fields' work inside a field that holds an object or several.
func (n *namer) within(ctx context.Context, field string, raw json.RawMessage) (json.RawMessage, error) {
	var several []map[string]json.RawMessage
	if json.Unmarshal(raw, &several) == nil && several != nil {
		for _, one := range several {
			if err := n.fields(ctx, one, false); err != nil {
				return nil, err
			}
		}
		return json.Marshal(several)
	}
	var one map[string]json.RawMessage
	if json.Unmarshal(raw, &one) != nil || one == nil {
		return raw, nil
	}
	if err := n.fields(ctx, one, field == "people" || field == "members"); err != nil {
		return nil, err
	}
	return json.Marshal(one)
}

// dayMeans is which end of a day a field means that gets a day alone. Where
// a day does not say enough, such as the moment a database goes back to, the
// field needs its time.
func dayMeans(op, field string) string {
	switch {
	case field == "since" || op == "snoozeInbox":
		return "start"
	case field == "until" || field == "end" || field == "due" || op == "setLeave":
		return "end"
	}
	return ""
}

// zoneless is a time as people write it, without the zone.
var zoneless = []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"}

// days puts in the moment where p gives a day or a time without a zone, in
// the cell's zone.
func (s *Server) days(ctx context.Context, op *callable, p *planOperation) error {
	moment := func(field, given string) (string, error) {
		if _, err := time.Parse(time.RFC3339, given); err == nil || given == "" {
			return given, nil
		}
		zone, err := cell.Zone(ctx, s.Kube)
		if err != nil {
			return "", err
		}
		for _, form := range zoneless {
			if t, err := time.ParseInLocation(form, given, zone); err == nil {
				return t.UTC().Format(time.RFC3339), nil
			}
		}
		means := dayMeans(op.ID, field)
		t, err := time.ParseInLocation(time.DateOnly, given, zone)
		example := s.now().In(zone).Truncate(time.Hour).Format(time.RFC3339)
		if err != nil {
			return "", errorf(http.StatusBadRequest, "The platform cannot read this time | Nothing was done. | Write it like %s. | raw: %s: %q", example, field, given)
		}
		switch means {
		case "":
			return "", errorf(http.StatusBadRequest, "A day alone is not enough here | It needs the time too. Nothing was done. | Ask the person for the time if they did not say it, and write it like %s. | raw: %s: %q", example, field, given)
		case "end":
			t = t.AddDate(0, 0, 1).Add(-time.Second)
			if now := s.now(); field == "end" && t.After(now) {
				t = now // a reading of today
			}
		}
		return t.UTC().Format(time.RFC3339), nil
	}
	query, _ := op.takes["query"].(map[string]any)
	in, _ := query["properties"].(map[string]any)
	for name, given := range p.Query {
		if field, _ := in[name].(map[string]any); field["format"] == "date-time" && name != "before" { // a cursor
			as, err := moment(name, given)
			if err != nil {
				return err
			}
			p.Query[name] = as
		}
	}
	body, _ := op.takes["body"].(map[string]any)
	return dates(body, p.Body, moment)
}

// dates has moment read each time in a body of schema.
func dates(schema map[string]any, body map[string]json.RawMessage, moment func(field, given string) (string, error)) error {
	in, _ := schema["properties"].(map[string]any)
	for name, raw := range body {
		field, _ := in[name].(map[string]any)
		var as any
		switch field["type"] {
		case "string":
			var given string
			if field["format"] != "date-time" || json.Unmarshal(raw, &given) != nil {
				continue
			}
			at, err := moment(name, given)
			if err != nil {
				return err
			}
			if at == given {
				continue
			}
			as = at
		case "object":
			var one map[string]json.RawMessage
			if field["properties"] == nil || json.Unmarshal(raw, &one) != nil || one == nil {
				continue
			}
			if err := dates(field, one, moment); err != nil {
				return err
			}
			as = one
		case "array":
			var several []map[string]json.RawMessage
			items, _ := field["items"].(map[string]any)
			if items["properties"] == nil || json.Unmarshal(raw, &several) != nil || several == nil {
				continue
			}
			for _, one := range several {
				if err := dates(items, one, moment); err != nil {
					return err
				}
			}
			as = several
		default:
			continue
		}
		var err error
		if body[name], err = json.Marshal(as); err != nil {
			return err
		}
	}
	return nil
}
