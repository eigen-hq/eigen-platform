package api

import (
	"slices"
	"strings"
	"testing"
)

// What people ask for in their own words finds the operation that does it
// (E-894), among the first four, which come with all they take. A request
// that a cell's agent or a person's assistant did not get goes in here.
func TestFindsWhatPeopleMean(t *testing.T) {
	ops, err := callables()
	if err != nil {
		t.Fatal(err)
	}
	for want, jobs := range map[string][]string{
		"createUser":          {"create an account for a program", "service account for a script", "technical user", "account for an export tool", "add an employee", "robot login", "new colleague starts", "account for an external accountant"},
		"setGuestApps":        {"let the tax adviser into another app", "our tax adviser needs access to one app", "external person for a while", "the freelancer should no longer open the wiki"},
		"createUserToken":     {"new password for a script"},
		"inviteUser":          {"invite a colleague", "employee forgot password"},
		"replacePassword":     {"clicked on a phishing link and entered the password", "someone knows my colleague's password", "stolen password"},
		"setLeave":            {"someone leaves the company", "last day of an employee"},
		"lockUser":            {"lock a user", "block a person at once"},
		"getMySignIn":         {"change my own password", "I have a new phone, connect it to my sign-in"},
		"removeMyPhone":       {"take my old phone out of my sign-in"},
		"resetSecondFactor":   {"reset second factor", "new phone, authenticator is gone", "reset 2fa"},
		"loseDevice":          {"laptop was stolen", "lost computer", "lock a laptop"},
		"findDevice":          {"Jonas brought his laptop back", "unlock a computer"},
		"eraseDevice":         {"wipe stolen computer"},
		"setDeviceWiFi":       {"change wifi password", "office wlan on the laptops"},
		"createGroup":         {"create a department", "new team"},
		"changeGroupMembers":  {"make someone admin", "add a person to a team"},
		"setAccess":           {"give a department access to an app"},
		"getAccess":           {"who may open an app"},
		"createMailbox":       {"create a mailbox"},
		"createSharedMailbox": {"shared inbox for info", "team mailbox"},
		"setSharedMailboxApp": {"let the help desk answer the shared mailbox", "an app reads our invoices mailbox by itself"},
		"setMailDomain":       {"mail with our own domain"},
		"updateMyAssistant":   {"rename my assistant"},
		"setModelsBudget":     {"set a spending limit for AI", "change the AI budget"},
		"getModelsSpend":      {"how much did AI cost"},
		"setModels":           {"connect chatgpt", "change AI provider"},
		"createBackups":       {"back up everything now"},
		"undoChange":          {"undo the last change"},
		"getBoundary":         {"where does our data go"},
		"createExport":        {"export all our data"},
		"moveOutPlan":         {"move to another hoster"},
		"createJoin":          {"add a server"},
		"setUpdateSettings":   {"stop automatic updates", "update everything at night"},
		"setChannel":          {"send warnings to slack"},
		"setPingAddress":      {"warn us when the whole cell is down", "connect healthchecks.io"},
		"listActions":         {"who changed this", "audit log"},
		"getSecurity":         {"is our data safe"},
		"grantSupport":        {"let support in"},
		"setCompany":          {"company logo", "change company name"},
		"setWebAccess":        {"turn on web search", "allow agents the internet"},
		"addModelKey":         {"add an AI key for a developer tool"},
		"addDatabaseClient":   {"connect database from excel"},
		"removeApp":           {"uninstall an app"},
		"createContextEntry":  {"share a note with everyone"},
		"setLoginPolicy":      {"force everyone to use 2fa"},
		"setMyPreferences":    {"my language", "quiet hours"},
		"liftBan":             {"unblock an address"},
		"setRounds":           {"how often the agent makes its round"},

		"createEmergencySheet": {"what if the server burns down", "prepare for losing the whole cell", "disaster recovery"},
	} {
		if ops[want] == nil {
			t.Errorf("there is no operation %s", want)
			continue
		}
		for _, job := range jobs {
			hits, _ := found(ops, job)
			var got []string
			for _, op := range hits {
				got = append(got, op.ID)
			}
			if at := slices.Index(got, want); at < 0 || at >= maxTakes {
				t.Errorf("%q should find %s: %s", job, want, strings.Join(got, " "))
			}
		}
	}

	// No table knows every way to say it: what is not among the first is
	// never passed over in silence, the names of everything come along. These
	// were written down before anyone looked what the search makes of them.
	for job, want := range map[string]string{
		"fire someone today":                     "setLeave",
		"bot user for our website":               "createUser",
		"new hire next monday":                   "createUser",
		"who has admin rights":                   "getSecurity",
		"a freelancer should only see one board": "setGuestApps",
		"notebook left in the train":             "loseDevice",
		"give Anna admin rights":                 "changeGroupMembers",
		"delete a department":                    "deleteGroup",
		"see when backups ran":                   "listAllBackups",
		"keep a backup forever":                  "keepBackup",
		"put yesterday's version back":           "restoreApp",
		"who reads our data at the AI vendor":    "getBoundary",
		"cap AI spending per month":              "setModelsBudget",
		"what does the server cost":              "hosting",
		"get another server":                     "bookMachine",
		"block visitors from abroad":             "setReachRules",
		"mail us in Teams when something breaks": "setChannel",
		"take the company data home":             "createExport",
		"certificate expired":                    "listCertificates",
		"virus found in upload":                  "getQuarantine",
		"proof for the ISO auditor":              "createEvidence",
		"connect another agent":                  "setRemoteAgent",
		"MCP server for our CRM":                 "setMCPServer",
		"DNS record for a subdomain":             "setDNSRecords",
		"turn off a service we do not need":      "setExtra",
		"delay an update":                        "postponeUpdate",
		"run our own model":                      "setCellModel",
		"how full is the disk":                   "getStorage",
		"sign everyone out":                      "endSessions",
		"app from github":                        "createDeploy",
		"which apps talk to each other":          "getWiring",
	} {
		if ops[want] == nil {
			t.Errorf("there is no operation %s", want)
		}
		hits, sure := found(ops, job)
		if at := slices.IndexFunc(hits, func(op *callable) bool { return op.ID == want }); sure && (at < 0 || at >= maxTakes) {
			t.Errorf("%q should find %s, or say that it is not sure: %s first", job, want, hits[0].ID)
		}
	}

	// Words that are not ours get the whole list to pick from.
	if hits, sure := found(ops, "xylophone quartz"); sure || len(hits) > 0 {
		t.Errorf("found something for nonsense: %d, sure %t", len(hits), sure)
	}
}
