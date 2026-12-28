package filescan

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// bad is the mark the fake clamd looks for, not a signature of anything.
const bad = "BAD-CONTENT"

type fake struct {
	mu       sync.Mutex
	finds    []cell.ScanFind
	kept     []string
	verdict  verdict
	apiDown  bool
	scanner  *Server
	commands []string
	state    string
}

func (f *fake) arm(t *testing.T, on bool) {
	t.Helper()
	raw, _ := json.Marshal(cell.ScanState{Armed: on})
	if err := os.WriteFile(f.state, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func start(t *testing.T) *fake {
	t.Helper()
	dir := t.TempDir()
	fk := &fake{verdict: verdict{Kept: true}, state: filepath.Join(dir, "status.json")}
	fk.arm(t, true)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			r := bufio.NewReader(c)
			command, _ := r.ReadString(0)
			command = strings.Trim(command, "z\x00")
			fk.mu.Lock()
			fk.commands = append(fk.commands, command)
			fk.mu.Unlock()
			if command == "INSTREAM" {
				var data []byte
				for n := uint32(1); n > 0; {
					_ = binary.Read(r, binary.BigEndian, &n)
					piece := make([]byte, n)
					_, _ = io.ReadFull(r, piece)
					data = append(data, piece...)
				}
				answer := "OK"
				// In a mail, base64 hides the mark as it does from a plain search.
				if bytes.Contains(data, []byte(bad)) || bytes.Contains(data, []byte(base64.StdEncoding.EncodeToString([]byte(bad)))) {
					answer = "Test.Bad FOUND"
				}
				_, _ = fmt.Fprintf(c, "stream: %s\x00", answer)
			} else {
				_, _ = io.WriteString(c, "ClamAV 1.5.5/28208/Thu Dec 10 09:26:44 2026\x00")
			}
			_ = c.Close()
		}
	}()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fk.mu.Lock()
		defer fk.mu.Unlock()
		if fk.apiDown || r.URL.Path != "/v0/quarantine" || r.Header.Get("Authorization") != "Bearer key" {
			http.Error(w, "no", http.StatusServiceUnavailable)
			return
		}
		var find cell.ScanFind
		if err := json.Unmarshal([]byte(r.FormValue("find")), &find); err != nil {
			t.Error(err)
		}
		f, _, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			return
		}
		data, _ := io.ReadAll(f)
		fk.finds, fk.kept = append(fk.finds, find), append(fk.kept, string(data))
		_ = json.NewEncoder(w).Encode(fk.verdict)
	}))
	t.Cleanup(api.Close)
	fk.scanner = New(&Server{Clamd: l.Addr().String(), Spool: dir, State: fk.state, API: api.URL, Key: "key", HTTP: api.Client(), Log: slog.New(slog.DiscardHandler)})
	return fk
}

// talk sends all of in to serve and returns what it answers.
func talk(t *testing.T, serve func(context.Context, net.Conn) error, in string) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	go func() {
		c, err := l.Accept()
		if err == nil {
			_ = serve(t.Context(), c)
			_ = c.Close()
		}
	}()
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	_, _ = io.WriteString(c, in)
	_ = c.(*net.TCPConn).CloseWrite()
	out, _ := io.ReadAll(c)
	return string(out)
}

func reqmod(content string) string {
	header := "PUT /anna/files/Offers%202026/offer.pdf HTTP/1.0\r\nHost: files\r\n\r\n"
	return fmt.Sprintf("REQMOD icap://scan/files ICAP/1.0\r\nHost: scan\r\nAllow: 204\r\nEncapsulated: req-hdr=0, req-body=%d\r\n\r\n%s%x\r\n%s\r\n0\r\n\r\n",
		len(header), header, len(content), content)
}

func TestICAP(t *testing.T) {
	fk := start(t)
	s := fk.scanner
	if out := talk(t, s.ICAP, "OPTIONS icap://scan/files ICAP/1.0\r\nHost: scan\r\n\r\n"); !strings.HasPrefix(out, "ICAP/1.0 200 OK\r\n") || !strings.Contains(out, "Methods: REQMOD, RESPMOD\r\n") || !strings.Contains(out, "Allow: 204\r\n") {
		t.Errorf("options: %q", out)
	}
	// Two requests on one connection.
	if out := talk(t, s.ICAP, reqmod("fine")+reqmod("also fine")); strings.Count(out, "ICAP/1.0 204 No Content\r\n") != 2 {
		t.Errorf("clean: %q", out)
	}
	out := talk(t, s.ICAP, reqmod("x"+bad))
	if !strings.HasPrefix(out, "ICAP/1.0 200 OK\r\n") || !strings.Contains(out, "X-Virus-ID: Test.Bad\r\n") || !strings.Contains(out, "HTTP/1.1 403 Forbidden\r\n") {
		t.Errorf("infected: %q", out)
	}
	if len(fk.finds) != 1 || fk.finds[0].Path != "anna/files/Offers 2026/offer.pdf" || fk.finds[0].Source != "127.0.0.1" || fk.kept[0] != "x"+bad || len(fk.finds[0].Files[0].SHA256) != 64 {
		t.Errorf("the find: %+v %q", fk.finds, fk.kept)
	}
	// A preview: the rest comes after "100 Continue".
	header := "GET /a HTTP/1.0\r\n\r\n"
	reply := "HTTP/1.1 200 OK\r\n\r\n"
	if out := talk(t, s.ICAP, fmt.Sprintf("RESPMOD icap://scan/files ICAP/1.0\r\nPreview: 4\r\nEncapsulated: req-hdr=0, res-hdr=%d, res-body=%d\r\n\r\n%s%s4\r\nBAD-\r\n0\r\n\r\n7\r\nCONTENT\r\n0\r\n\r\n",
		len(header), len(header)+len(reply), header, reply)); !strings.HasPrefix(out, "ICAP/1.0 100 Continue\r\n\r\nICAP/1.0 200 OK\r\n") {
		t.Errorf("preview: %q", out)
	}
	fk.verdict = verdict{Released: true}
	if out := talk(t, s.ICAP, reqmod(bad)); !strings.HasPrefix(out, "ICAP/1.0 204 ") {
		t.Errorf("released: %q", out)
	}
	// No quarantine, no verdict: the app takes it as not checked.
	fk.apiDown = true
	if out := talk(t, s.ICAP, reqmod(bad)); !strings.HasPrefix(out, "ICAP/1.0 500 ") {
		t.Errorf("without the API: %q", out)
	}
	if left, _ := filepath.Glob(s.Spool + "/in-*"); len(left) > 0 {
		t.Errorf("files stay in the spool: %v", left)
	}
}

func TestStream(t *testing.T) {
	fk := start(t)
	s := fk.scanner
	stream := func(start, content string) string {
		b := binary.BigEndian.AppendUint32([]byte(start), uint32(len(content)))
		return string(append(append(b, content...), 0, 0, 0, 0))
	}
	for in, want := range map[string]string{
		"zPING\x00":                     "PONG\x00",
		"nPING\n":                       "PONG\n",
		"PING\n":                        "PONG\n",
		"nVERSION\n":                    "ClamAV 1.5.5/28208/Thu Dec 10 09:26:44 2026\n",
		stream("zINSTREAM\x00", "fine"): "stream: OK\x00",
		stream("nINSTREAM\n", bad):      "stream: Test.Bad FOUND\n",
		// What would stop the scanner or read its disk.
		"zSHUTDOWN\x00":               "UNKNOWN COMMAND\x00",
		"nRELOAD\n":                   "UNKNOWN COMMAND\n",
		"zSCAN /etc/passwd\x00":       "UNKNOWN COMMAND\x00",
		"nCONTSCAN /\n":               "UNKNOWN COMMAND\n",
		"nMULTISCAN /\n":              "UNKNOWN COMMAND\n",
		"zALLMATCHSCAN /etc\x00":      "UNKNOWN COMMAND\x00",
		"zFILDES\x00":                 "UNKNOWN COMMAND\x00",
		"nINSTREAM /etc/passwd\n":     "UNKNOWN COMMAND\n",
		"zVERSION\nSHUTDOWN\x00":      "UNKNOWN COMMAND\x00",
		"zIDSESSION\x00zSHUTDOWN\x00": "UNKNOWN COMMAND\x00",
	} {
		if out := talk(t, s.Stream, in); out != want {
			t.Errorf("%q: %q, want %q", in, out, want)
		}
	}
	for _, c := range fk.commands {
		if c != "VERSION" && c != "INSTREAM" {
			t.Errorf("clamd got %q", c)
		}
	}
	// An app stops at malware even while the quarantine is away.
	fk.apiDown = true
	if out := talk(t, s.Stream, stream("zINSTREAM\x00", bad)); out != "stream: Test.Bad FOUND\x00" {
		t.Errorf("without the API: %q", out)
	}
}

func milterFrames(frames ...string) string {
	var out []byte
	for _, f := range frames {
		out = append(binary.BigEndian.AppendUint32(out, uint32(len(f))), f...)
	}
	return string(out)
}

func mailWith(login, attachment string) string {
	enc := base64.StdEncoding.EncodeToString([]byte(attachment))
	in := []string{"O\x00\x00\x00\x06\x00\x00\x01\xff\x00\x0f\xff\xff", "DC{client_addr}\x00192.0.2.1\x00", "Cmx.test\x004\x00\x19192.0.2.1\x00"}
	if login != "" {
		in = append(in, "DM{mail_addr}\x00eve@out.test\x00{auth_authen}\x00"+login+"\x00")
	}
	return milterFrames(append(in, "M<eve@out.test>\x00", "R<anna@corp.test>\x00", "R<ben@corp.test>\x00",
		"LSubject\x00=?utf-8?q?Angebot_f=C3=BCr_Sie?=\x00", "LContent-Type\x00multipart/mixed; boundary=b\x00",
		"B--b\r\nContent-Type: text/plain\r\n\r\nhello\r\n--b\r\nContent-Type: application/pdf; name=\"offer.pdf\"\r\nContent-Transfer-Encoding: base64\r\n"+
			"Content-Disposition: attachment; filename=\"offer.pdf\"\r\n\r\n", "B"+enc+"\r\n--b--\r\n", "E", "Q")...)
}

func TestMilter(t *testing.T) {
	fk := start(t)
	s := fk.scanner
	accept := milterFrames("a")
	if out := talk(t, s.Milter, mailWith("", "fine")); !strings.HasSuffix(out, accept) || strings.Contains(out, "held") {
		t.Errorf("clean: %q", out)
	}
	out := talk(t, s.Milter, mailWith("", bad))
	if !strings.HasSuffix(out, accept) || !strings.Contains(out, "a virus in the attachment offer.pdf") || !strings.Contains(out, "Content-Type\x00text/plain; charset=utf-8\x00") {
		t.Errorf("from outside: %q", out)
	}
	f := fk.finds[0]
	if f.Kind != cell.ScanMail || f.From != "eve@out.test" || strings.Join(f.To, " ") != "anna@corp.test ben@corp.test" || f.Subject != "Angebot für Sie" || f.Sent || len(f.Files) != 1 || f.Files[0].Name != "offer.pdf" {
		t.Errorf("the find: %+v", f)
	}
	// The copy is the mail as it came, without what we put before it.
	if !strings.HasPrefix(fk.kept[0], "Subject: =?utf-8?q?") || !strings.HasSuffix(fk.kept[0], "--b--\r\n") || !strings.Contains(fk.kept[0], "boundary=b\r\n\r\n--b\r\n") {
		t.Errorf("the copy: %q", fk.kept[0])
	}
	if out := talk(t, s.Milter, mailWith("anna@corp.test", bad)); !strings.Contains(out, "y550 5.7.1 Not sent: The attachment offer.pdf contains malware") || !fk.finds[1].Sent {
		t.Errorf("sent by a person: %q", out)
	}
	fk.verdict = verdict{}
	if out := talk(t, s.Milter, mailWith("", bad)); !strings.Contains(out, "y550 5.7.1 ") {
		t.Errorf("without a copy: %q", out)
	}
	fk.verdict = verdict{Released: true}
	if out := talk(t, s.Milter, mailWith("", bad)); !strings.HasSuffix(out, accept) || strings.Contains(out, "malware") {
		t.Errorf("released: %q", out)
	}
	fk.apiDown = true
	if out := talk(t, s.Milter, mailWith("", bad)); !strings.Contains(out, "y451 4.7.1 ") {
		t.Errorf("without the API: %q", out)
	}
}

// TestAttachments: a find names the attachment alone only when it accounts
// for all of the mail, as a release covers what the find names.
func TestAttachments(t *testing.T) {
	s := start(t).scanner
	part := "--b\r\nContent-Type: application/pdf; name=\"offer.pdf\"\r\n\r\n" + bad + "\r\n"
	for rest, want := range map[string]int{
		"--b--\r\n": 1,
		"--b\r\nContent-Transfer-Encoding: base64\r\n\r\nnot=base64!\r\n--b--\r\n": 2, // a part that does not decode
		"--b\r\nbroken": 2,
		"--b\r\nContent-Transfer-Encoding: x-uuencode\r\n\r\nx\r\n--b--\r\n":                 2,
		"--b\r\nContent-Type: multipart/mixed; boundary=c; boundary=d\r\n\r\nx\r\n--b--\r\n": 2,
		"--b\r\nContent-Type: message/rfc822\r\n\r\nSubject: x\r\n\r\nx\r\n--b--\r\n":        2,
	} {
		f, err := s.open("")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(f, "Content-Type: multipart/mixed; boundary=b\r\n\r\n"+part+rest)
		files, err := s.attachments(t.Context(), f, "Test.Bad")
		if err != nil || len(files) != want || files[0].Name != "offer.pdf" || want > 1 && files[1].SHA256 != f.hash() {
			t.Errorf("%q: %+v, %v", rest, files, err)
		}
		f.drop()
	}
	if got := line("Invoice\r\nFrom:\tboss \u202egnp.exe" + strings.Repeat("x", 300)); !strings.HasPrefix(got, "Invoice  From: boss gnp.exe") || len(got) > 210 {
		t.Errorf("a line: %q", got)
	}
}

// TestNotArmed: until the operator armed the checks, everything passes, and
// nothing asks clamd, which may not run.
func TestNotArmed(t *testing.T) {
	fk := start(t)
	fk.arm(t, false)
	if out := talk(t, fk.scanner.ICAP, reqmod(bad)); !strings.HasPrefix(out, "ICAP/1.0 204 ") {
		t.Errorf("a file: %q", out)
	}
	if out := talk(t, fk.scanner.Milter, mailWith("", bad)); !strings.HasSuffix(out, milterFrames("a")) {
		t.Errorf("a mail: %q", out)
	}
	if len(fk.finds) > 0 || slices.Contains(fk.commands, "INSTREAM") {
		t.Errorf("finds %v, clamd got %v", fk.finds, fk.commands)
	}
}

// clamd calls a file clean that it did not finish within MaxScanTime, so the
// front has to give up before that (E-1473).
func TestNothingPassesHalfChecked(t *testing.T) {
	settings, err := os.ReadFile("../../deploy/base/scan.yaml")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^\s+MaxScanTime (\d+)$`).FindSubmatch(settings)
	if m == nil {
		t.Fatal("clamd gives a file its own two minutes and calls it clean then")
	}
	if ms, _ := strconv.Atoi(string(m[1])); time.Duration(ms)*time.Millisecond <= scanTime {
		t.Errorf("clamd ends a check after %d ms, the front waits %s: a file it did not finish passes as clean", ms, scanTime)
	}
	if !regexp.MustCompile(`(?m)^\s+DisableCache yes$`).Match(settings) {
		t.Error("clamd remembers the parts of a file it did not finish as clean: the second try passes")
	}
}
