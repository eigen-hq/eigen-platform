package api

import (
	"slices"
	"strings"
	"testing"
)

// staysInsideTool lists the agent's non-read tools that do NOT take what the
// conversation read past the person it works for, each with why. Its
// counterpart is carriesOut (the tools that do, held back from a private task
// in prepareAgentCall, server.go). Together they must cover every non-read
// tool an agent can call in a task, so a new one cannot slip through ungated:
// the gate only holds back what carriesOut names, and a missing entry fails
// open (round-2 code review, finding 3; found the reportProblem slip). When a
// new agent tool is added, put it in carriesOut if it carries what the task
// read outward (to the web, a note other tasks read, another person or agent,
// or the admins who read a separate task); else list it here with a reason.
var staysInsideTool = map[string]string{
	// Change cell or app state; nothing the conversation read leaves.
	"DELETE /v0/apps/{name}":                "removes an app (cell state)",
	"DELETE /v0/leftovers/{name}":           "clears leftover cell state",
	"PATCH /v0/apps/{name}":                 "changes an app (cell state)",
	"POST /v0/apps":                         "installs an app (cell state)",
	"POST /v0/apps/{name}/backups":          "makes a backup (cell state)",
	"POST /v0/apps/{name}/copy":             "copies an app (cell state)",
	"POST /v0/apps/{name}/database/restore": "restores an app database (cell state)",
	"POST /v0/apps/{name}/restart":          "restarts an app (cell state)",
	"POST /v0/apps/{name}/restore":          "restores an app (cell state)",
	"POST /v0/backups":                      "makes a cell backup (cell state)",
	"POST /v0/deploys":                      "adds a deploy (cell state)",
	"POST /v0/dns/records":                  "sets a cell DNS record (cell config, admin)",
	"POST /v0/mail/senders/{address}/hold":  "holds a mail sender (cell mail admin)",
	"POST /v0/alerts/{name}/sort":           "sorts an alert (cell state)",
	"POST /v0/support":                      "grants support access (x-opens, gated as reach; no conversation content)",
	"PUT /v0/apps/{name}/app-tools":         "sets an app's tools (cell config)",
	"PUT /v0/apps/{name}/bandwidth":         "sets an app's bandwidth (cell config)",
	"PUT /v0/apps/{name}/limits":            "sets an app's limits (cell config)",
	"PUT /v0/apps/{name}/reach":             "sets an app's reach (cell config)",
	"PUT /v0/apps/{name}/rules":             "sets an app's rules (cell config)",
	"PUT /v0/apps/{name}/setup":             "sets an app's setup (cell config)",
	"PUT /v0/apps/{name}/under-attack":      "sets an app's under-attack mode (cell config)",
	"PUT /v0/backup-target":                 "sets the backup target (cell config)",
	"PUT /v0/backups/{name}/keep":           "keeps a backup (cell state)",
	"PUT /v0/deploys/{name}/capabilities":   "sets a deploy's capabilities (cell config)",
	"PUT /v0/deploys/{name}/malware/edits":  "edits malware-scan results (cell state)",
	"PUT /v0/deploys/{name}/manifest":       "sets a deploy's manifest (cell state)",
	"PUT /v0/dns/zones/{zone}":              "sets a cell DNS zone (cell config, admin)",
	"PUT /v0/mail":                          "sets cell mail (cell config)",
	"PUT /v0/mail/domain":                   "sets the cell mail domain (cell config)",
	"PUT /v0/mail/sender-limits":            "sets mail sender limits (cell config)",
	"PUT /v0/models":                        "sets the cell's AI models (cell config)",
	"PUT /v0/models/cell/{name}":            "sets a cell-run model (cell config)",
	"PUT /v0/places/{place}":                "sets a place or site (cell config)",
	"PUT /v0/platform-update":               "sets the platform update (cell state)",
	"PUT /v0/protection":                    "sets cell protection (cell config)",
	"PUT /v0/requests/preparation":          "prepares a software request (cell state)",
	"PUT /v0/users/{name}/leave":            "offboards a user (cell state)",
	"PUT /v0/me/app-keys/{name}":            "sets the person's own app key (x-credential; stays with them)",
	// Act in the person's own app as them; runs with their login, stays inside.
	"POST /v0/apps/{name}/api":          "calls the person's own app as them",
	"POST /v0/apps/{name}/commands":     "runs a command in the person's own app",
	"POST /v0/apps/{name}/database/sql": "runs SQL in the person's own app",
	"POST /v0/apps/{name}/files/edit":   "edits the person's own app files",
	"POST /v0/apps/{name}/files/list":   "reads the person's own app files (brings in, carries nothing out)",
	"POST /v0/apps/{name}/files/read":   "reads the person's own app files (brings in)",
	"POST /v0/apps/{name}/help":         "reads an app's help (brings in)",
	"POST /v0/apps/{name}/tools/{tool}": "calls the person's own app tool as them",
	// Write to the agent's own task; withheld with it when private (E-236), and
	// the inbox skips a private task for anyone but its person (inbox.go).
	"POST /v0/rights":           "asks for a right in the agent's own task (task-local)",
	"POST /v0/todos":            "leaves a to-do in the agent's own task (task-local)",
	"POST /v0/todos/{id}/check": "reports on a to-do of the agent's own task (task-local)",
	// Stay with the same person's own or child task.
	"POST /v0/agents/{name}/messages": "asks the cell's agent in a child task for the same person (E-165)",
	"POST /v0/promises":               "wakes the person's own task (E-555)",
	// Dispatcher or proposal; the outgoing check sits on the inner step.
	"POST /v0/operations/{operation}": "callOperation; outgoing gated by tellsOthers on the operation it runs",
	"POST /v0/plans":                  "runPlan; the person reviews the plan before any step runs (E-202)",
}

// TestEveryAgentToolClassifiedForOutgoing fails on an agent tool that is in
// neither carriesOut nor staysInsideTool, so no outgoing tool is left ungated
// by accident (the reportProblem class of fail-open). The op-id table
// tellsOthers guards the callOperation path (an agent calling an operation as
// the person); a full per-operation policy over callOperation is the table
// rebuild that waits for the test-base milestone.
func TestEveryAgentToolClassifiedForOutgoing(t *testing.T) {
	ops, err := operations()
	if err != nil {
		t.Fatal(err)
	}
	reach := map[string]bool{}
	for call, op := range ops {
		if op.Agent {
			reach[call] = true
		}
	}
	for call := range asRequester {
		reach[call] = true
	}
	var missing, overlap []string
	for call := range reach {
		method, _, _ := strings.Cut(call, " ")
		if method == "GET" || ops[call].Reads {
			continue
		}
		in, stays := carriesOut[call], staysInsideTool[call] != ""
		switch {
		case in && stays:
			overlap = append(overlap, call)
		case !in && !stays:
			missing = append(missing, call)
		}
	}
	slices.Sort(missing)
	slices.Sort(overlap)
	if len(missing) > 0 {
		t.Errorf("agent tools in neither carriesOut nor staysInsideTool (%d); classify each — does it take what the conversation read past the person?:\n%s", len(missing), strings.Join(missing, "\n"))
	}
	if len(overlap) > 0 {
		t.Errorf("agent tools in BOTH carriesOut and staysInsideTool (pick one):\n%s", strings.Join(overlap, "\n"))
	}
	// staysInsideTool must not name routes that are not agent tools, or it
	// hides a real one that later takes the same route.
	for call := range staysInsideTool {
		if !reach[call] {
			t.Errorf("staysInsideTool names %q, which is not an agent tool", call)
		}
	}
}

// TestOutgoingTablesPinned pins the two tables that fail open (carriesOut,
// tellsOthers), so a change to either shows as a reviewed diff rather than
// quietly letting an operation out or holding it back (round-2 review).
func TestOutgoingTablesPinned(t *testing.T) {
	wantCarriesOut := []string{
		"DELETE /v0/notes/{id}", "GET /v0/web/page", "GET /v0/web/search",
		"POST /v0/mcp-servers/{name}/tools/{tool}", "POST /v0/notes",
		"POST /v0/problems", "POST /v0/remote-agents/{name}/messages",
		"POST /v0/tasks/{name}/handover", "PUT /v0/notes/{id}",
	}
	wantTellsOthers := []string{"answerMyRequest", "createContextEntry", "createMyRequest", "replyTask", "updateContextEntry"}
	if got := sortedBoolKeys(carriesOut); !slices.Equal(got, wantCarriesOut) {
		t.Errorf("carriesOut changed; if an operation now carries conversation content outward, classify it, then update this list:\n got: %v\nwant: %v", got, wantCarriesOut)
	}
	if got := sortedBoolKeys(tellsOthers); !slices.Equal(got, wantTellsOthers) {
		t.Errorf("tellsOthers changed; classify the change, then update this list:\n got: %v\nwant: %v", got, wantTellsOthers)
	}
}

func sortedBoolKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
