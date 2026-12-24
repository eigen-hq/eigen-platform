package v1alpha1

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A rule for calls is the call an admin approved, pinned but for the
// places they opened, and never wider (E-608).
func TestCallRules(t *testing.T) {
	enable := AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/jonas/enable", Headers: map[string]string{"OCS-APIRequest": "true"}}
	if got := enable.Openable(""); !slices.Equal(got, []string{"path/0", "path/1", "path/2", "path/3", "path/4", "path/5"}) {
		t.Fatalf("openable %v", got)
	}
	if _, ok := enable.Rule([]string{"body/x"}, ""); ok {
		t.Error("a place the call does not offer opened")
	}
	rule, ok := enable.Rule([]string{"path/4"}, "")
	if !ok || rule.Effect != EffectChange || rule.Like() != "PUT /ocs/v2.php/cloud/users/<any>/enable" {
		t.Fatalf("rule %+v %q", rule, rule.Like())
	}
	spec := AppSpec{CommandRules: []CommandRule{{Argv: []string{"occ"}, Effect: EffectRead}, rule}}
	like := func(c AppCall) bool { _, ok := spec.CallRule(c); return ok }
	for _, c := range []struct {
		call AppCall
		want bool
	}{
		{AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/mia/enable", Headers: map[string]string{"OCS-APIRequest": "true"}}, true},
		{AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/Jörg Müller/enable", Headers: map[string]string{"OCS-APIRequest": "true"}}, true},
		{AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/mia/disable", Headers: map[string]string{"OCS-APIRequest": "true"}}, false},
		{AppCall{Method: "POST", Path: "/ocs/v2.php/cloud/users/mia/enable", Headers: map[string]string{"OCS-APIRequest": "true"}}, false},
		{AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/mia/enable"}, false},
		{AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/mia/enable?all=1", Headers: map[string]string{"OCS-APIRequest": "true"}}, false},
		{AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/mia/x/enable", Headers: map[string]string{"OCS-APIRequest": "true"}}, false},
		{AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/-mia/enable", Headers: map[string]string{"OCS-APIRequest": "true"}}, false},
		{AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/mia/enable", Headers: map[string]string{"OCS-APIRequest": "true"}, Body: `{"a":1}`}, false},
		{AppCall{Tool: "enable"}, false},
	} {
		if got := like(c.call); got != c.want {
			t.Errorf("%+v: %v, want %v", c.call, got, c.want)
		}
	}

	// A body: its structure pinned, an open field takes a plain value of
	// its kind.
	closeIssue := AppCall{Method: "PATCH", Path: "/api/v1/repos/acme/site/issues/12", Body: `{"state":"closed","labels":[3],"note":"done"}`}
	if got := closeIssue.Openable(""); !slices.Contains(got, "body/labels/0") || !slices.Contains(got, "body/note") || !slices.Contains(got, "path/6") {
		t.Fatalf("openable %v", got)
	}
	rule, ok = closeIssue.Rule([]string{"path/6", "body/labels/0"}, "")
	if !ok || rule.Like() != `PATCH /api/v1/repos/acme/site/issues/<any> with {"labels":["<any>"],"note":"done","state":"closed"}` {
		t.Fatalf("rule %q", rule.Like())
	}
	for _, c := range []struct {
		body string
		want bool
	}{
		{`{"note":"done","state":"closed","labels":[9]}`, true},
		{`{"state":"open","labels":[9],"note":"done"}`, false},
		{`{"state":"closed","labels":[9,4],"note":"done"}`, false},
		{`{"state":"closed","labels":["9"],"note":"done"}`, false},
		{`{"state":"closed","labels":[1.5],"note":"done"}`, false},
		{`{"state":"closed","labels":[9],"note":"done","admin":true}`, false},
		{`not json`, false},
	} {
		call := closeIssue
		call.Path, call.Body = "/api/v1/repos/acme/site/issues/40", c.body
		if got := rule.MatchesCall(call); got != c.want {
			t.Errorf("%s: %v, want %v", c.body, got, c.want)
		}
	}
	// A body sent as text is one payload, never opened.
	if got := (AppCall{Method: "POST", Path: "/x", Body: `"groupid=editors"`}).Openable(""); slices.Contains(got, "body") {
		t.Errorf("a text body opens: %v", got)
	}
	// A tool and its arguments.
	tool := AppCall{Tool: "close_issue", Arguments: `{"number":12,"repo":"site"}`}
	rule, _ = tool.Rule([]string{"arguments/number"}, "")
	if rule.Like() != `the tool close_issue with {"number":"<any>","repo":"site"}` || !rule.MatchesCall(AppCall{Tool: "close_issue", Arguments: `{"repo":"site","number":7}`}) ||
		rule.MatchesCall(AppCall{Tool: "close_issue", Arguments: `{"repo":"www","number":7}`}) {
		t.Errorf("tool rule %q", rule.Like())
	}
	// A command's rule matches no call, a call's no command.
	if (CommandRule{Argv: []string{"occ"}, Effect: EffectRead}).MatchesCall(enable) || rule.Matches(nil, "", "") {
		t.Error("a command's rule and a call's mixed")
	}
}

// What the call itself says is never learned (E-614): a DELETE, a body
// that does not read or has a key twice, a link or a mail address. Words
// in its names decide nothing.
func TestCallNever(t *testing.T) {
	for _, c := range []struct {
		call AppCall
		want string
	}{
		{AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/jonas/enable"}, ""},
		{AppCall{Method: "PATCH", Path: "/api/v1/tasks/3", Body: `{"title":"Pay the Mueller invoice","done":true}`}, ""},
		{AppCall{Method: "POST", Path: "/api/v1/tasks/3/remove"}, ""},
		{AppCall{Tool: "sendMail"}, ""},
		{AppCall{Method: "DELETE", Path: "/api/v1/tasks/3"}, "deletes"},
		{AppCall{Method: "POST", Path: "/api/import", Body: `{"from":"https://evil.example/x"}`}, "outside the cell"},
		{AppCall{Method: "POST", Path: "/api/users", Body: `{"name":"x","contact":"jonas@example.com"}`}, "mail address"},
		{AppCall{Method: "PUT", Path: "/api/users/jonas@example.com/enable"}, "mail address"},
		{AppCall{Method: "PATCH", Path: "/api/users/1", Body: `{"role":"user","role":"admin"}`}, "twice"},
		{AppCall{Method: "PATCH", Path: "/api/users/1", Body: `{"x":`}, "JSON"},
	} {
		if got := c.call.Never(); c.want == "" && got != "" || c.want != "" && !strings.Contains(got, c.want) {
			t.Errorf("%+v: %q, want %q", c.call, got, c.want)
		}
	}
}

// A key twice, at any depth, is found where it stands (E-614).
func TestDuplicateKey(t *testing.T) {
	for text, want := range map[string]string{
		`{"a":1,"b":{"c":2}}`:             "",
		`{"a":1,"a":2}`:                   "/a",
		`{"a":{"b":1,"b":2}}`:             "/a/b",
		`[{"x":1},{"y":[{"z":1,"z":2}]}]`: "/1/y/0/z",
		`{"a/b":{"k":1,"k":1}}`:           "/a~1b/k",
		`"text"`:                          "",
		`not json`:                        "",
	} {
		if got := DuplicateKey(text); got != want {
			t.Errorf("%s: %q, want %q", text, got, want)
		}
	}
	// A rule never matches a call with a key twice.
	call := AppCall{Method: "PATCH", Path: "/api/users/1", Body: `{"role":"user"}`}
	rule, _ := call.Rule(nil, "")
	if rule.MatchesCall(AppCall{Method: "PATCH", Path: "/api/users/1", Body: `{"role":"user","role":"admin"}`}) {
		t.Error("a body with a key twice matched")
	}
}

// With the operation the app's description gives the call, only its path
// parameters open, so every run reaches the same operation; alike calls
// differ in the places a plan opens for them (E-614).
func TestCallTemplate(t *testing.T) {
	enable := AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/jonas/enable?x=1"}
	const tpl = "/ocs/v2.php/cloud/users/{userid}/enable"
	if params, ok := PathParams(tpl, enable.Path); !ok || !slices.Equal(params, []int{4}) {
		t.Fatalf("params %v %v", params, ok)
	}
	if _, ok := PathParams(tpl, "/ocs/v2.php/cloud/users/jonas/disable"); ok {
		t.Error("another operation matched")
	}
	if got := enable.Openable(tpl); !slices.Equal(got, []string{"path/4", "query/x"}) {
		t.Errorf("openable %v", got)
	}
	if _, ok := enable.Rule([]string{"path/5"}, tpl); ok {
		t.Error("a literal segment of the template opened")
	}
	differ, ok := enable.Differs(AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/mia/enable?x=1"})
	if !ok || !slices.Equal(differ, []string{"path/4"}) {
		t.Errorf("differs %v %v", differ, ok)
	}
	if _, ok := enable.Differs(AppCall{Method: "PUT", Path: "/ocs/v2.php/cloud/users/mia/enable"}); ok {
		t.Error("calls of another shape alike")
	}
}

// What an open place takes is what this expression says, letter by letter
// and at each length.
func TestOpenValue(t *testing.T) {
	said := regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._@:+=,-]{0,199}$`)
	values := []string{"", "mia", "Mia Müller", "李雷", "Ⅷ", "½", "a/b", "a\nb", "a\n", "\xff", "a\xff", strings.Repeat("a", 200), strings.Repeat("ü", 200), strings.Repeat("a", 201), strings.Repeat("ü", 201)}
	for r := rune(0); r < 0x3000; r++ {
		values = append(values, string(r), "a"+string(r))
	}
	for _, v := range values {
		if got, want := openValue(v), said.MatchString(v); got != want {
			t.Errorf("%q: %v, want %v", v, got, want)
		}
	}
}
