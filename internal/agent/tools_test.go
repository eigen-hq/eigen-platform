package agent

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// A long tool result keeps its start and, more of it, its end, cut on
// whole characters, with a marker that says how many bytes it left out.
func TestCutMiddle(t *testing.T) {
	marker := regexp.MustCompile(`\n\[(\d+) bytes left out\]\n`)
	for _, s := range []string{"", "abc", strings.Repeat("x", 60), strings.Repeat("a", 100) + strings.Repeat("b", 100),
		strings.Repeat("ä", 100), "a" + strings.Repeat("€", 70) + "b"} {
		got := cutMiddle(s, 60)
		if len(s) <= 60 {
			if got != s {
				t.Errorf("cutMiddle(%q) = %q, want it whole", s, got)
			}
			continue
		}
		loc := marker.FindStringSubmatchIndex(got)
		if len(got) > 60 || !utf8.ValidString(got) || loc == nil {
			t.Errorf("cutMiddle(%q) = %q: %d bytes, valid %v", s, got, len(got), utf8.ValidString(got))
			continue
		}
		head, tail := got[:loc[0]], got[loc[1]:]
		left, _ := strconv.Atoi(got[loc[2]:loc[3]])
		if !strings.HasPrefix(s, head) || !strings.HasSuffix(s, tail) || left != len(s)-len(head)-len(tail) || len(tail) <= len(head) || head == "" {
			t.Errorf("cutMiddle(%q) = %q: head %q, tail %q, left %d", s, got, head, tail, left)
		}
	}
}

// A list says how many it holds, and one too long for the model keeps every
// entry: it loses its largest fields, never apps from its middle.
func TestForModel(t *testing.T) {
	if got := forModel([]byte(`[{"name":"wiki"},{"name":"chat"}]`), 100); got != "[2 in this list]\n"+`[{"name":"wiki"},{"name":"chat"}]` {
		t.Errorf("a short list: %q", got)
	}
	if got := forModel([]byte(`[]`), 100); got != "[0 in this list]\n[]" {
		t.Errorf("an empty list: %q", got)
	}
	for _, s := range []string{`{"name":"wiki"}`, "null", "a log line"} {
		if got := forModel([]byte(s), 100); got != s {
			t.Errorf("no list: %q", got)
		}
	}
	if got := forModel([]byte(`{"on":true,"devices":[1,2,3,4,5],"asks":[]}`), 100); !strings.HasPrefix(got, "[5 in devices]\n{") {
		t.Errorf("lists of an object: %q", got)
	}
	var apps []map[string]string
	for i := range 7 {
		apps = append(apps, map[string]string{"name": "app-" + strconv.Itoa(i), "phase": "Ready", "spec": strings.Repeat("x", 500)})
	}
	body, err := json.Marshal(apps)
	if err != nil {
		t.Fatal(err)
	}
	got := forModel(body, 1000)
	if !strings.HasPrefix(got, "[7 in this list]\n") || !strings.Contains(got, "without: spec.") || strings.Contains(got, "left out]") || strings.Count(got, `"phase":"Ready"`) != 7 {
		t.Errorf("a long list: %q", got)
	}
}

// The agents' tools are the operations api/openapi.yaml marks x-agent. A
// new one is a decision (E-96), not a side effect of the contract.
func TestOperations(t *testing.T) {
	ops, err := operations()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, op := range ops {
		names = append(names, op.Name)
		params, _ := json.Marshal(op.Params)
		if op.Description == "" || strings.Contains(string(params), "$ref") || strings.Contains(string(params), "nullable") {
			t.Errorf("%s: description %q, params %s", op.Name, op.Description, params)
		}
		// A parameter marked x-agent: false is for people only.
		if op.Name == "appLogs" && strings.Contains(string(params), "follow") {
			t.Errorf("appLogs offers agents to follow a log: %s", params)
		}
		// A credential is a person's to enter (E-202).
		for _, c := range []string{"secretKey", "password", "privateKey", "apiKey", "secret"} {
			if strings.Contains(string(params), `"`+c+`"`) {
				t.Errorf("%s offers agents the credential %s: %s", op.Name, c, params)
			}
		}
	}
	want := []string{
		"appEvents", "appLogs", "appUsage", "askAgent", "callAppApi", "callAppTool", "callMCPTool", "callOperation", "capacity", "cellHealth", "checkOutsidePorts", "checkPackages", "checkReach", "checkTodo",
		"copyApp", "createBackup", "createBackups", "createDeploy", "createNote", "createPromise", "createTodo", "deleteNote", "describeAppData", "editAppFile", "findAppApi", "findOperation", "getAIReport", "getAccess", "getAdaptation", "getAgentTask",
		"getAlert", "getApp", "getBackupTarget", "getCapabilityMap", "getCatalogEntry", "getChange", "getContextEntry", "getDNS", "getDeploy", "getEvidence", "getGroupRemoval", "getMail", "getMailDomain", "getMalware",
		"getModelRoom", "getModels", "getModelsSpend", "getModelsTokens", "getPlatformUpdate", "getPlatformUpdateNotes", "getProtection", "getQuarantine", "getReachRules", "getRemoteTask", "getSetup", "getSignIns", "getStorage", "getSwitchover", "getVulnerabilities", "getWiring", "grantSupport", "handOver", "holdMailSender", "hosting",
		"installApp", "judgeRoom", "keepBackup", "listAllBackups", "listAppFiles", "listAppTools", "listApps", "listBackupGaps", "listBackups", "listBans", "listBookings", "listCatalog", "listCellModels", "listCertificates", "listChanges",
		"listDatabases", "listDeployFiles", "listDevices", "listExtras", "listGroups", "listInbox", "listMCPServers", "listMCPTools", "listMailSenders", "listMyApps", "listNodes", "listPlaces", "listPods", "listRemoteAgents", "listTodos",
		"listUsers", "moveOutPlan", "nodeUsage", "prepareRequest", "queryAppData", "readAppFile", "readAppHelp", "readWebPage", "removalPlan", "removeApp", "removeLeftover", "replaceDeployPackages", "reportProblem", "requestRight", "restartApp", "restoreApp",
		"restoreDatabase", "runAppCommand", "runAppSql", "runPlan", "searchContext", "sendRemoteMessage", "setAppBandwidth", "setAppSetup", "setAppTools", "setBackupTarget", "setCellModel", "setDNSRecords",
		"setDNSZone", "setDeployCapabilities", "setDeployManifest", "setLeave", "setMail", "setMailDomain", "setModels", "setMyAppKey", "setPlace", "setPlatformUpdate", "setProtection", "setReach", "setReachRules", "setRouteLimits", "setSenderLimit", "setUnderAttack",
		"sortAlert", "trends", "updateApp", "updateNote", "webSearch",
	}
	if !slices.Equal(names, want) {
		t.Errorf("tools %q, want %q", names, want)
	}
}

// The answer tool takes the contract's TaskAnswer without what only the
// API's answers carry: what a block's step read (E-126).
func TestAnswerSchema(t *testing.T) {
	schema, err := answerSchema()
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(schema)
	if s := string(raw); !strings.Contains(s, `"figure"`) || strings.Contains(s, `"read"`) || strings.Contains(s, "readOnly") {
		t.Errorf("answer schema: %s", s)
	}
}

// callOperation with one of the agent's own tools is a call of that tool
// (E-795); one it lacks, or with a field for the person, goes to the API.
func TestDirectly(t *testing.T) {
	tools, err := (&Agent{}).tools("x", []string{"*"}, []string{"listUsers"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// A run takes tools out of the list, which leaves empty places.
	tools = append(tools, tool{})
	for _, c := range []struct{ args, tool, flat string }{
		{`{"operation":"listGroups"}`, "listGroups", `{}`},
		{`{"operation":"listGroups","askedFor":"open it"}`, "listGroups", `{}`},
		{`{"operation":"updateApp","path":{"name":"notes"},"body":{"patch":{"version":"2"}},"askedFor":"update it"}`, "updateApp", `{"askedFor":"update it","name":"notes","patch":{"version":"2"}}`},
		{`{"operation":"appLogs","path":{"name":"notes"},"query":{"tail":5}}`, "appLogs", `{"name":"notes","tail":5}`},
		{`{"operation":"listUsers"}`, "", ""},
		{`{"operation":"setAccess","path":{"name":"notes"}}`, "", ""},
		{`{"operation":"callOperation"}`, "", ""},
		{`{"body":{"name":"notes"}}`, "", ""},
		{`{"operation":"updateApp","enter":["password"]}`, "", ""},
		{`[]`, "", ""},
	} {
		own, flat, ok := directly(tools, json.RawMessage(c.args))
		if own.Name != c.tool || string(flat) != c.flat || ok != (c.tool != "") {
			t.Errorf("%s: %s %s %v", c.args, own.Name, flat, ok)
		}
	}
}

func TestRequest(t *testing.T) {
	ops, err := operations()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ op, args, path, body, err string }{
		{op: "appLogs", args: `{"name":"a b","tail":50,"previous":true}`, path: "/v0/apps/a%20b/logs?previous=true&tail=50"},
		{op: "updateApp", args: `{"name":"notes","patch":{"version":"2"},"reason":"r"}`, path: "/v0/apps/notes", body: `{"patch":{"version":"2"},"reason":"r"}`},
		{op: "restartApp", args: `{"name":"notes"}`, path: "/v0/apps/notes/restart", body: `{}`},
		{op: "removeApp", args: `{"name":"notes","reason":"asked"}`, path: "/v0/apps/notes?reason=asked"},
		{op: "listApps", path: "/v0/apps"},
		{op: "updateNote", args: `{"id":"12","text":"t"}`, path: "/v0/notes/12", body: `{"text":"t"}`},
		{op: "deleteNote", args: `{"id":"12"}`, path: "/v0/notes/12"},
		{op: "checkTodo", args: `{"id":2,"done":true,"note":"n"}`, path: "/v0/todos/2/check", body: `{"done":true,"note":"n"}`},
		{op: "checkTodo", args: `{"id":"2","done":true,"note":"n"}`, path: "/v0/todos/2/check", body: `{"done":true,"note":"n"}`},
		{op: "checkTodo", args: `{"id":"..","done":true,"note":"n"}`, err: `argument "id": a number is required`},
		{op: "checkTodo", args: `{"done":true,"note":"n"}`, err: `argument "id": a number is required`},
		{op: "listChanges", args: `{"app":null}`, path: "/v0/changes"},
		{op: "getApp", args: `{}`, err: `argument "name": a name is required`},
		{op: "getApp", args: `{"name":""}`, err: `argument "name": a name is required`},
		{op: "getApp", args: `{"name":3}`, err: `argument "name": a name is required`},
		{op: "getApp", args: `{"name":".."}`, err: `argument "name": a name is required`},
		{op: "getApp", args: `{"name":"."}`, err: `argument "name": a name is required`},
		{op: "getApp", args: `{"name":"x","app":"y"}`, err: `unknown argument "app"; getApp takes name`},
	} {
		i := slices.IndexFunc(ops, func(o operation) bool { return o.Name == c.op })
		if i < 0 {
			t.Fatalf("no tool %s", c.op)
		}
		path, body, err := ops[i].request(json.RawMessage(c.args))
		got := ""
		if body != nil {
			b, _ := json.Marshal(body)
			got = string(b)
		}
		if path != c.path || got != c.body || (err == nil) != (c.err == "") || (err != nil && err.Error() != c.err) {
			t.Errorf("%s %s: %q %s %v, want %q %s %q", c.op, c.args, path, got, err, c.path, c.body, c.err)
		}
	}
}

// A list some models write as text is the list they mean (E-937).
func TestListed(t *testing.T) {
	schema, err := answerSchema()
	if err != nil {
		t.Fatal(err)
	}
	for args, want := range map[string]string{
		`{"summary":"x","unchecked":"the mail server"}`:        `{"summary":"x","unchecked":["the mail server"]}`,
		`{"summary":"x","unchecked":"[\"a\",\"b\"]"}`:          `{"summary":"x","unchecked":["a","b"]}`,
		`{"summary":"x","affected":"","findings":"[]"}`:        `{"affected":[],"findings":[],"summary":"x"}`,
		`{"summary":"x","findings":"it is broken"}`:            `{"summary":"x","findings":"it is broken"}`,
		`{"summary":"[1]","followUps":["Why?"],"other":"[2]"}`: `{"summary":"[1]","followUps":["Why?"],"other":"[2]"}`,
		`not JSON`: `not JSON`,
	} {
		if got := string(listed(schema, json.RawMessage(args))); got != want {
			t.Errorf("%s: %s, want %s", args, got, want)
		}
	}
}

// The agent is offered what an admin gave it (E-462), and requestRight
// names what it still lacks.
func TestToolsWithRights(t *testing.T) {
	a := &Agent{}
	tools, err := a.tools("x", []string{"getApp", "requestRight"}, nil, []string{"restartApp"})
	if err != nil {
		t.Fatal(err)
	}
	has := map[string]string{}
	for _, x := range tools {
		has[x.Name] = x.Description
	}
	if _, ok := has["restartApp"]; !ok || len(has) != 5 { // with answer and ask
		t.Errorf("tools: %d, restartApp %v", len(has), ok)
	}
	if d := has["requestRight"]; !strings.Contains(d, "\n- appLogs: ") || strings.Contains(d, "\n- restartApp: ") || strings.Contains(d, "\n- getApp: ") {
		t.Errorf("requestRight says it lacks: %s", d)
	}
}

// Nothing found with a filter is not nothing there (E-845).
func TestNoneFor(t *testing.T) {
	if got := noneFor("/v0/apps?for=our+notes", []byte(`[]`)); !strings.Contains(got, "for=our notes") || !strings.Contains(got, "look through all") {
		t.Errorf("an empty search: %q", got)
	}
	for path, body := range map[string]string{"/v0/apps": `[]`, "/v0/apps?for=a": `[{"name":"a"}]`, "/v0/inbox?x=1": `{"items":[]}`, "/v0/apps?for=b": `null`} {
		if got := noneFor(path, []byte(body)); got != "" {
			t.Errorf("%s %s: %q", path, body, got)
		}
	}
}
