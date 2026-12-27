// Package sensor notices an app that was taken over while it runs (part C
// of E-451, E-515): it mines, it hands a shell to someone outside, it reads
// the files that hold the system's passwords, or it does what software does
// rarely and attackers often. Falco sees what apps do on the machine; the
// sandbox of own apps (gVisor) reports what runs inside it to this package
// over its own channel. Both end as the same hit, which the platform API
// takes.
package sensor

import (
	"path"
	"slices"
	"strings"
	"time"
)

// The rules. Those that act (cellv1.Acts) cut the app off at once, as no
// app does it for a good reason; the agent sorts the others first (E-516).
const (
	RuleMiner        = "miner"
	RuleReverseShell = "reverse-shell"
	RuleSecrets      = "secrets"
	RuleShell        = "shell"
	RuleNewProgram   = "new-program"
)

// Rules are all rules, the ones that act first.
var Rules = []string{RuleMiner, RuleReverseShell, RuleSecrets, RuleFanOut, RuleShell, RuleNewProgram}

// Hit is what a rule saw an app do.
type Hit struct {
	Rule string `json:"rule"`
	// Container is the container runtime's ID of the container it ran in;
	// Namespace and Pod are its pod's, when the sensor knows them.
	Container string `json:"container"`
	Namespace string `json:"namespace,omitempty"`
	Pod       string `json:"pod,omitempty"`
	// Sandboxed: seen inside gVisor.
	Sandboxed bool   `json:"sandboxed,omitempty"`
	Program   string `json:"program"`
	Command   string `json:"command,omitempty"`
	Parent    string `json:"parent,omitempty"`
	File      string `json:"file,omitempty"`
	// Connection is where its input or output goes, for a reverse shell.
	Connection string `json:"connection,omitempty"`
	// Answers: the program came with the app's image and runs nothing that a
	// connection tells it. If the connection is a visitor on the app's own
	// port, that is a server at its work and no reverse shell (E-1500).
	Answers bool      `json:"answers,omitempty"`
	At      time.Time `json:"at"`
	// Count is how often the sensor saw it since its last post.
	Count int `json:"count,omitempty"`
}

// These lists are also in the Falco rules of deploy/base/sensor.yaml; a test
// keeps both the same.
var (
	shells = []string{"ash", "bash", "csh", "ksh", "sh", "tcsh", "zsh", "dash", "mksh", "fish"}
	// interpreters run what comes in as a shell does.
	interpreters = []string{"python", "python2", "python3", "perl", "ruby", "irb", "node", "nodejs", "deno", "bun", "php", "lua", "luajit",
		"tclsh", "expect", "gawk", "awk", "mawk", "java", "jshell", "pwsh", "gdb"}
	// handlers pass a connection on to any program.
	handlers = []string{"nc", "ncat", "netcat", "socat", "telnet", "telnetd", "openssl", "inetd", "xinetd", "tcpsvd", "udpsvd", "tcpserver", "script"}
	miners   = []string{"xmrig", "xmr-stak", "minerd", "cpuminer", "cpuminer-multi", "ccminer", "cgminer", "bfgminer",
		"ethminer", "nbminer", "t-rex", "lolminer", "gminer", "nanominer", "srbminer", "srbminer-multi", "teamredminer",
		"phoenixminer", "kdevtmpfsi", "kinsing"}
	// stratum is how miners name their pool.
	stratum     = []string{"stratum+tcp", "stratum+ssl", "stratum2+tcp", "stratum2+ssl"}
	secretFiles = []string{"/etc/shadow", "/etc/shadow-", "/etc/gshadow", "/etc/gshadow-", "/etc/master.passwd"}
	// loginTools read the password files because that is their job.
	loginTools = []string{"login", "su", "sudo", "passwd", "chpasswd", "chage", "useradd", "usermod", "userdel",
		"groupadd", "groupmod", "groupdel", "adduser", "addgroup", "deluser", "delgroup", "unix_chkpwd", "sshd",
		"pwck", "grpck", "vipw", "vigr", "newusers", "chgpasswd", "gpasswd", "shadowconfig", "pwconv", "grpconv",
		"newgrp", "runuser", "dpkg", "apt", "apt-get", "rpm", "apk", "yum", "dnf", "microdnf"}
)

// Lists are the lists by their name in the Falco rules.
var Lists = map[string][]string{"cell_shells": shells, "cell_miners": miners, "cell_secret_files": secretFiles, "cell_login_tools": loginTools}

// Socket is where the sandboxes report: node.sh points runsc there.
const Socket = "/run/cell-sensor/gvisor.sock"

// Mines says whether a program with argv mines.
func Mines(program string, argv []string) bool {
	if slices.Contains(miners, path.Base(program)) {
		return true
	}
	for _, a := range argv {
		for _, s := range stratum {
			if strings.Contains(a, s) {
				return true
			}
		}
	}
	return false
}

// Shell says whether program is a shell.
func Shell(program string) bool { return slices.Contains(shells, path.Base(program)) }

// takesCommands says whether a program under one of names runs what a
// connection tells it, or hands it to one that does: python3.13 is python.
func takesCommands(names ...string) bool {
	return slices.ContainsFunc(names, func(n string) bool {
		n = strings.TrimPrefix(path.Base(n), "-") // a login shell
		plain := strings.TrimRight(n, "0123456789.")
		if strings.HasPrefix(n, "ld-") || strings.HasPrefix(n, "ld.") {
			return true // the loader runs any program
		}
		for _, l := range [][]string{shells, interpreters, handlers} {
			if slices.Contains(l, n) || slices.Contains(l, plain) {
				return true
			}
		}
		return false
	})
}

// Secret says whether reading file by program is a read of the system's
// passwords.
func Secret(file, program string) bool {
	return slices.Contains(secretFiles, path.Clean(file)) && !slices.Contains(loginTools, path.Base(program))
}

// Command is argv as one line, cut to what anyone reads.
func Command(argv []string) string {
	c := strings.Join(argv, " ")
	if len(c) > 400 {
		c = c[:400]
	}
	return c
}
