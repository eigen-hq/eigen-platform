package agent

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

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
		"getModelJobs", "getModelRoom", "getModels", "getModelsSpend", "getModelsTokens", "getPlatformUpdate", "getPlatformUpdateNotes", "getProcessing", "getProtection", "getQuarantine", "getReachRules", "getRemoteTask", "getSetup", "getSignIns", "getStepElsewhere", "getStorage", "getSwitchover", "getVulnerabilities", "getWiring", "grantSupport", "handOver", "holdMailSender", "hosting",
		"installApp", "judgeRoom", "keepBackup", "listAllBackups", "listAppFiles", "listAppTools", "listApps", "listBackupGaps", "listBackups", "listBans", "listBookings", "listBreaches", "listCatalog", "listCellModels", "listCertificates", "listChanges",
		"listDatabases", "listDeployFiles", "listDevices", "listExtras", "listGroups", "listInbox", "listMCPServers", "listMCPTools", "listMailSenders", "listMyApps", "listNodes", "listOpenModels", "listPlaces", "listPods", "listRemoteAgents", "listTodos",
		"listUsers", "moveOutPlan", "nodeUsage", "prepareRequest", "queryAppData", "readAppFile", "readAppHelp", "readWebPage", "removalPlan", "removeApp", "removeLeftover", "replaceDeployPackages", "reportProblem", "requestRight", "restartApp", "restoreApp",
		"restoreDatabase", "runAppCommand", "runAppSql", "runPlan", "searchContext", "searchEverything", "sendRemoteMessage", "setAppBandwidth", "setAppSetup", "setAppTools", "setBackupTarget", "setCellModel", "setDNSRecords",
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
