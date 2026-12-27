package sensor

import (
	"testing"

	"google.golang.org/protobuf/encoding/protowire"
)

// msg builds a protobuf message from (number, value) pairs: a string or
// []byte as bytes, a uint64 as varint.
func msg(fields ...any) []byte {
	var b []byte
	for i := 0; i < len(fields); i += 2 {
		n := protowire.Number(fields[i].(int))
		switch v := fields[i+1].(type) {
		case string:
			b = protowire.AppendBytes(protowire.AppendTag(b, n, protowire.BytesType), []byte(v))
		case []byte:
			b = protowire.AppendBytes(protowire.AppendTag(b, n, protowire.BytesType), v)
		case uint64:
			b = protowire.AppendVarint(protowire.AppendTag(b, n, protowire.VarintType), v)
		}
	}
	return b
}

// What gVisor reports from inside a sandbox, read by the rules (E-516).
func TestReport(t *testing.T) {
	ctx := func(parent string, exec uint64) []byte {
		return msg(6, "c0ffee", 9, parent, 8, "/app", 11, exec)
	}
	// stdin as a socket to 10.0.0.9:4444; gVisor sends the port as the
	// network carries it.
	sock := msg(4, msg(1, uint64(2), 3, msg(2, []byte{10, 0, 0, 9}, 3, uint64(4444>>8|(4444&0xff)<<8))))
	for name, c := range map[string]struct {
		typ   uint16
		m     []byte
		rule  string
		extra string
	}{
		"miner by name":        {msgExec, msg(1, ctx("bash", 0), 2, "/tmp/xmrig", 3, "xmrig"), RuleMiner, ""},
		"miner by pool":        {msgExec, msg(1, ctx("bash", 0), 2, "/usr/bin/x", 3, "x", 3, "-o", 3, "stratum+tcp://pool:3333"), RuleMiner, ""},
		"reverse shell":        {msgExec, msg(1, ctx("python3", 0), 17, "/bin/sh", 2, "/bin/busybox", 3, "sh", 12, sock), RuleReverseShell, "10.0.0.9:4444"},
		"no shell by its name": {msgExec, msg(1, ctx("httpd", 0), 17, "/tmp/web", 2, "/bin/busybox", 3, "web", 12, sock), RuleReverseShell, "10.0.0.9:4444"},
		"program it wrote":     {msgExec, msg(1, ctx("sh", 0), 2, "/tmp/.x/kworkerd", 9, uint64(1)), RuleNewProgram, ""},
		"program from memory":  {msgExec, msg(1, ctx("node", 0), 2, "/memfd:x", 20, uint64(1)), RuleNewProgram, ""},
		"shell by the app":     {msgExec, msg(1, ctx("node", 0), 17, "/bin/sh", 2, "/bin/busybox", 3, "sh", 3, "-c", 3, "ls"), RuleShell, ""},
		"shell by a shell":     {msgExec, msg(1, ctx("sh", 0), 2, "/bin/sh"), "", ""},
		"kubectl exec":         {msgExec, msg(1, ctx("node", 1), 2, "/bin/sh"), "", ""},
		"an ordinary program":  {msgExec, msg(1, ctx("node", 0), 2, "/usr/bin/convert"), "", ""},
		"password file":        {msgOpen, msg(1, ctx("cat", 0), 6, "/etc/shadow"), RuleSecrets, "/etc/shadow"},
		"password file nearby": {msgOpen, msg(1, ctx("cat", 0), 5, "/etc", 6, "shadow"), RuleSecrets, "/etc/shadow"},
		"from the working dir": {msgOpen, msg(1, msg(6, "c0ffee", 9, "cat", 8, "/etc"), 6, "./shadow"), RuleSecrets, "/etc/shadow"},
		"written, not read":    {msgOpen, msg(1, ctx("cat", 0), 6, "/etc/shadow", 7, uint64(1)), "", ""},
		"by a login tool":      {msgOpen, msg(1, ctx("passwd", 0), 6, "/etc/shadow"), "", ""},
		"another file":         {msgOpen, msg(1, ctx("cat", 0), 6, "/etc/passwd"), "", ""},
	} {
		h, ok := report(c.typ, c.m)
		if ok != (c.rule != "") || ok && (h.Rule != c.rule || h.Container != "c0ffee" || !h.Sandboxed) {
			t.Errorf("%s: %v %+v", name, ok, h)
			continue
		}
		if c.extra != "" && h.Connection != c.extra && h.File != c.extra {
			t.Errorf("%s: %+v, want %s", name, h, c.extra)
		}
	}
}

// Falco's alerts read as hits, by the tag of their rule.
func TestFromFalco(t *testing.T) {
	e := falcoEvent{Tags: []string{"T1059", "cell.reverse-shell"}, Fields: map[string]any{
		"container.id": "abc", "k8s.ns.name": "app-shop", "k8s.pod.name": "shop-1", "proc.exepath": "/usr/bin/python3",
		"proc.cmdline": "python3 x.py", "proc.pname": "<NA>", "fd.name": "10.42.0.5:40000->203.0.113.7:4444",
	}}
	h, ok := FromFalco(e)
	if !ok || h.Rule != RuleReverseShell || h.Namespace != "app-shop" || h.Pod != "shop-1" || h.Program != "/usr/bin/python3" || h.Parent != "" || h.Connection != "203.0.113.7:4444" {
		t.Errorf("%v %+v", ok, h)
	}
	// Who may be a server at its work: a program of the image that runs
	// nothing it is told, by any of its names (E-1500).
	for _, c := range []struct {
		name, exe, called, args string
		added, want             bool
	}{
		{"httpd", "/bin/httpd", "httpd", "-f -p 8080 -h /www", false, true},
		{"httpd", "/bin/busybox", "httpd", "-f", false, true},
		{"busybox", "/bin/busybox", "busybox", "httpd -f", false, true},
		{"nginx", "/usr/sbin/nginx", "nginx: worker process", "", false, true},
		{"httpd", "/tmp/httpd", "httpd", "-f", true, false},
		{"busybox", "/bin/busybox", "busybox", "nc -lp 8080 -e x", false, false},
		{"nc", "/bin/busybox", "nc", "-lp 8080", false, false},
		{"httpd", "/usr/bin/python3.13", "httpd", "", false, false},
		{"bash", "/bin/bash", "-bash", "", false, false},
		{"busybox x", "/bin/busybox", "/tmp/busybox x", "sh", false, false},
		{"x", "/bin/busybox", "sh", "", false, false},
		{"x", "/lib64/ld-linux-x86-64.so.2", "x", "--argv0 x /bin/bash", false, false},
	} {
		e.Fields = map[string]any{"container.id": "abc", "proc.name": c.name, "proc.exepath": c.exe, "proc.exe": c.called, "proc.args": c.args,
			"proc.cmdline": c.name + " " + c.args, "proc.is_exe_upper_layer": c.added, "proc.is_exe_from_memfd": false, "fd.name": "10.42.0.1:40000->10.42.0.5:8080"}
		if h, _ := FromFalco(e); h.Answers != c.want || h.Connection != "10.42.0.5:8080" {
			t.Errorf("%s %s: %+v", c.name, c.args, h)
		}
	}
	e.Fields["proc.name"], e.Fields["proc.exepath"], e.Fields["proc.exe"], e.Fields["proc.args"] = "httpd", "/bin/httpd", "httpd", "-f"
	for _, k := range []string{"proc.is_exe_upper_layer", "proc.exe"} {
		was := e.Fields[k]
		delete(e.Fields, k)
		if h, _ := FromFalco(e); h.Answers {
			t.Errorf("answers, though %s is not known", k)
		}
		e.Fields[k] = was
	}
	if _, ok := FromFalco(falcoEvent{Tags: []string{"other"}, Fields: e.Fields}); ok {
		t.Error("an alert without a rule of ours")
	}
}

// The relay counts what repeats instead of sending it again.
func TestRelayFound(t *testing.T) {
	var r Relay
	h := Hit{Rule: RuleShell, Container: "c", Program: "/bin/sh"}
	r.Found(h)
	r.Found(h)
	h.Program = "/bin/bash"
	r.Found(h)
	// A server's visitor does not swallow where else it hands itself to.
	var web Relay
	visit := Hit{Rule: RuleReverseShell, Container: "c", Program: "/bin/httpd", Connection: "10.42.0.5:8080", Answers: true}
	web.Found(visit)
	visit.Connection = "203.0.113.7:4444"
	web.Found(visit)
	if len(web.pending) != 2 {
		t.Errorf("one connection hides the other: %v", web.pending)
	}
	if len(r.pending) != 2 || r.pending[RuleShell+"\x00c\x00/bin/sh\x00"].Count != 2 {
		t.Errorf("%+v", r.pending)
	}
}
