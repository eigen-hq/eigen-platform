package cell

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// The sensor for apps that run (E-515): what it posts its hits with, and how
// the platform says what a rule saw, the same in the console, in mail and
// to the agent.

// Sensor names the sensor's DaemonSet, the Secret whose key it posts its
// hits with, and the ConfigMap with what admins let each app do for good
// (E-518): a key per app. The ConfigMap ships without data, so an update
// keeps it; only the API writes it.
const Sensor = "cell-sensor"

// AlertWait is how long the admins' message about an app that was cut off
// waits for the agent's verdict, and the case of data that may have got out
// with it: then both go without.
const AlertWait = 10 * time.Minute

// Allowance is what admins let one app do for good: the rules it may break.
// UID is the app's: one installed again under its name starts without.
type Allowance struct {
	UID   string   `json:"uid"`
	Rules []string `json:"rules"`
}

// Allowed are the allowances by app name.
type Allowed map[string]Allowance

// ReadAllowed reads them; none while the ConfigMap is not there.
func ReadAllowed(ctx context.Context, rd client.Reader) (Allowed, error) {
	var cm corev1.ConfigMap
	if err := rd.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: Sensor}, &cm); err != nil {
		return Allowed{}, client.IgnoreNotFound(err)
	}
	out := Allowed{}
	for app, raw := range cm.Data {
		var a Allowance
		if err := json.Unmarshal([]byte(raw), &a); err != nil {
			return nil, fmt.Errorf("ConfigMap %s, app %s: %w", Sensor, app, err)
		}
		out[app] = a
	}
	return out, nil
}

// Rules are the rules app may break.
func (al Allowed) Rules(app *cellv1.App) []string {
	if a, ok := al[app.Name]; ok && a.UID == string(app.UID) {
		return a.Rules
	}
	return nil
}

// Allows says whether app may break rule. A person's assistant has helpers
// that start by a shell (E-1615): the one rule that names a command line says
// nothing about it, the others still do.
func (al Allowed) Allows(app *cellv1.App, rule string) bool {
	return rule == "shell" && app.Spec.IsAssistant() || slices.Contains(al.Rules(app), rule)
}

// ForPrograms tells whether a pod with labels is there to run what an agent
// or a person types (E-1616): the one rule that names a command line says
// nothing about it, the others still do.
func ForPrograms(labels map[string]string) bool {
	return labels["app.kubernetes.io/component"] == Computer
}

// SensorRule is what a rule of the sensor means for a person.
type SensorRule struct {
	// Did says what the app did, Why why it matters; Short is Did as a
	// title.
	Short string `json:"short" said:"platform"`
	Did   string `json:"did" said:"platform"`
	Why   string `json:"why" said:"platform"`
}

var sensorRules = map[string]SensorRule{
	"miner": {
		Short: "mined a cryptocurrency",
		Did:   "It ran a program that mines a cryptocurrency.",
		Why:   "Mining burns the company's machines to earn money for someone else. No app does it for its work; it is what attackers do first with an app they took over.",
	},
	"reverse-shell": {
		Short: "handed a command line to a connection",
		Did:   "It started a command line whose input and output go over a network connection.",
		Why:   "Whoever is at the other end can run any command in the app, read what it holds and reach on from there. Software does not do this for its work; attackers do.",
	},
	"secrets": {
		Short: "read the system's password file",
		Did:   "It read the file that holds the system's passwords.",
		Why:   "An app never needs it. Programs that steal passwords look there first.",
	},
	"shell": {
		Short: "started a command line",
		Did:   "Its own program started a command line (a shell).",
		Why:   "Many apps do this for their work, such as to convert a file. Someone who found a hole in the app does it too, to run commands of their own.",
	},
	"fan-out": {
		Short: "reached very many servers on the internet",
		Did:   "In one minute it opened connections to more servers on the internet than the cell allows an app.",
		Why:   "An app talks to a few known services. Reaching thousands of addresses is what a taken-over app does when it scans the internet or joins a flood against someone else.",
	},
	"new-program": {
		Short: "ran a program it did not bring",
		Did:   "It ran a program that was not part of the app when it was installed.",
		Why:   "Apps run what they brought. A program added while the app runs is often one an attacker downloaded.",
	},
}

// RuleText is how a person reads rule.
func RuleText(rule string) SensorRule { return sensorRules[rule] }

// AlertSeen is what the sensor saw, in a few lines: the app's own words
// quoted, as they are the app's to choose.
func AlertSeen(a *cellv1.Alert) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Program: %q\n", a.Spec.Program)
	if a.Spec.Command != "" {
		fmt.Fprintf(&b, "Command line: %q\n", a.Spec.Command)
	}
	if a.Spec.Parent != "" {
		fmt.Fprintf(&b, "Started by: %q\n", a.Spec.Parent)
	}
	if a.Spec.File != "" {
		fmt.Fprintf(&b, "File: %q\n", a.Spec.File)
	}
	if a.Spec.Connection != "" {
		fmt.Fprintf(&b, "Connection to: %s\n", a.Spec.Connection)
	}
	where := "in the app's pod " + a.Spec.Pod
	if a.Spec.Sandboxed {
		where += ", in the sandbox of own apps"
	}
	fmt.Fprintf(&b, "Where: %s\n", where)
	return b.String()
}
