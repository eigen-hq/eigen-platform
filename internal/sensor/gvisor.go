package sensor

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"path"
	"strconv"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

// The sandbox of own apps reports what runs in it through gVisor's runtime
// monitoring: every sandbox connects to a socket at its start, says hello,
// and sends each trace point as a header and a protobuf message
// (pkg/sentry/seccheck/sinks/remote in gVisor). Only the fields the rules
// read are decoded, by their numbers in pkg/sentry/seccheck/points/*.proto
// of the release node.sh installs.

// Message types of gVisor's points.proto.
const (
	msgExec    = 3  // sentry/execve: ExecveInfo
	msgOpen    = 7  // syscall/openat: Open
	msgConnect = 10 // syscall/connect: Connect
)

// PodInitConfig is runsc's --pod-init-config: what every sandbox reports,
// and where. A sandbox that cannot reach the socket starts unwatched; Watch
// takes it up again when it starts (see Reattach).
func PodInitConfig(socket string) string {
	return fmt.Sprintf(`{"trace_session":{"name":"Default","ignore_missing":true,"points":[`+
		`{"name":"sentry/execve","optional_fields":["fd_info","binary_info"],"context_fields":["container_id","process_name","is_exec_session"]},`+
		`{"name":"syscall/openat/enter","optional_fields":["fd_path"],"context_fields":["container_id","group_id","process_name","cwd"]},`+
		`{"name":"syscall/open/enter","context_fields":["container_id","group_id","process_name","cwd"]},`+
		`{"name":"syscall/connect/enter","context_fields":["container_id","process_name"]}],`+
		`"sinks":[{"name":"remote","ignore_setup_error":true,"config":{"endpoint":%q}}]}}`, socket)
}

// Watch takes the sandboxes' reports on socket until ctx ends, and hands
// each hit to found.
func Watch(ctx context.Context, socket string, found func(Hit), log *slog.Logger) error {
	_ = os.Remove(socket)
	l, err := net.ListenUnix("unixpacket", &net.UnixAddr{Name: socket, Net: "unixpacket"})
	if err != nil {
		return err
	}
	go func() { <-ctx.Done(); _ = l.Close() }()
	for {
		c, err := l.AcceptUnix()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go func() {
			if err := sandbox(c, found); err != nil {
				log.Warn("a sandbox's report", "error", err)
			}
		}()
	}
}

// sandbox reads one sandbox's reports until it ends.
func sandbox(c *net.UnixConn, found func(Hit)) error {
	defer func() { _ = c.Close() }()
	buf := make([]byte, 1<<20)
	n, err := c.Read(buf)
	if err != nil {
		return err
	}
	if v := field(buf[:n], 1); v.n < 1 {
		return errors.New("no hello")
	}
	// Our hello: version 1 of the protocol.
	if _, err := c.Write(protowire.AppendVarint(protowire.AppendTag(nil, 1, protowire.VarintType), 1)); err != nil {
		return err
	}
	for {
		n, err := c.Read(buf)
		if err != nil {
			return nil // the sandbox ended
		}
		if n < 8 {
			continue
		}
		size, typ := int(binary.LittleEndian.Uint16(buf)), binary.LittleEndian.Uint16(buf[2:])
		if size > n {
			continue
		}
		if h, ok := report(typ, buf[size:n]); ok {
			found(h)
		}
	}
}

// report applies the rules to one report of a sandbox.
func report(typ uint16, m []byte) (Hit, bool) {
	ctx := field(m, 1).b
	h := Hit{Container: field(ctx, 6).s(), Sandboxed: true, At: time.Now().UTC()}
	switch typ {
	case msgExec:
		// The program as it was asked for (/bin/sh), and as it resolved
		// (/bin/busybox). A new process runs under its parent's name until
		// its own program starts, so the name of the report is the parent's.
		asked := cmp.Or(field(m, 17).s(), field(m, 2).s())
		h.Program, h.Parent = asked, field(ctx, 9).s()
		argv := repeated(m, 3)
		h.Command = Command(argv)
		in, out := socket(field(m, 12).b), socket(field(m, 13).b)
		shell := Shell(asked) || Shell(field(m, 2).s())
		switch {
		case Mines(asked, argv) || Mines(field(m, 2).s(), nil):
			h.Rule = RuleMiner
		case in != "" || out != "": // whatever its name (E-1500)
			h.Rule, h.Connection = RuleReverseShell, cmp.Or(in, out)
		case field(m, 9).n == 1 || field(m, 20).n == 1:
			h.Rule = RuleNewProgram
		case shell && h.Parent != "" && !Shell(h.Parent) && field(ctx, 11).n == 0:
			// Not what the platform runs in it (a probe, kubectl exec).
			h.Rule = RuleShell
		default:
			return h, false
		}
		return h, true
	case msgOpen:
		file := field(m, 6).s()
		if flags := field(m, 7).n; flags&3 == 1 { // O_WRONLY: nothing is read
			return h, false
		}
		if !path.IsAbs(file) {
			dir := field(m, 5).s()
			if dir == "" {
				dir = field(ctx, 8).s()
			}
			file = path.Join(dir, file)
		}
		h.Program = field(ctx, 9).s()
		if !Secret(file, h.Program) {
			return h, false
		}
		h.Rule, h.File = RuleSecrets, file
		return h, true
	case msgConnect:
		// Counted towards fan-out; the address is the program's sockaddr.
		h.Program, h.Connection = field(ctx, 9).s(), sockaddr(field(m, 6).b)
		h.Rule = RuleFanOut
		return h, h.Connection != ""
	}
	return h, false
}

// sockaddr is an internet socket address as Linux writes it (family in
// the machine's order, port and address in the network's), "" for any
// other.
func sockaddr(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	switch binary.LittleEndian.Uint16(b) {
	case 2: // AF_INET
		if len(b) >= 8 {
			return netip.AddrFrom4([4]byte(b[4:8])).String()
		}
	case 10: // AF_INET6
		if len(b) >= 24 {
			return netip.AddrFrom16([16]byte(b[8:24])).Unmap().String()
		}
	}
	return ""
}

// socket is where a FdInfo's internet socket goes, "" for anything else.
func socket(fd []byte) string {
	sock := field(fd, 4).b
	remote := field(sock, 3).b
	family := field(sock, 1).n
	if family != 2 && family != 10 || remote == nil { // AF_INET, AF_INET6
		return ""
	}
	ip := net.IP(field(remote, 2).b)
	// The port as the network carries it: big-endian.
	port := uint16(field(remote, 3).n)
	return net.JoinHostPort(ip.String(), strconv.Itoa(int(port>>8|port<<8)))
}

// value is a field of a protobuf message: its number or its bytes.
type value struct {
	n uint64
	b []byte
}

func (v value) s() string { return string(v.b) }

// field is the last field num of message m; zero when it has none.
func field(m []byte, num protowire.Number) (v value) {
	each(m, func(n protowire.Number, f value) {
		if n == num {
			v = f
		}
	})
	return v
}

// repeated are all values of field num, as strings.
func repeated(m []byte, num protowire.Number) (out []string) {
	each(m, func(n protowire.Number, f value) {
		if n == num {
			out = append(out, f.s())
		}
	})
	return out
}

// each calls fn for each field of m, until m does not read.
func each(m []byte, fn func(protowire.Number, value)) {
	for len(m) > 0 {
		num, typ, n := protowire.ConsumeTag(m)
		if n < 0 {
			return
		}
		m = m[n:]
		var v value
		switch typ {
		case protowire.VarintType:
			v.n, n = protowire.ConsumeVarint(m)
		case protowire.BytesType:
			v.b, n = protowire.ConsumeBytes(m)
		default:
			n = protowire.ConsumeFieldValue(num, typ, m)
		}
		if n < 0 {
			return
		}
		m = m[n:]
		fn(num, v)
	}
}
