package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strings"
)

// clamd is the port of the engine that looks for malware.
const clamd = 3310

// scanner plays that engine: it knows the one harmless file every scanner
// takes for malware (EICAR's), and nothing else.
func scanner(c net.Conn) {
	defer func() { _ = c.Close() }()
	r := bufio.NewReader(c)
	command, err := r.ReadString(0)
	if err != nil {
		return
	}
	answer := "UNKNOWN COMMAND"
	switch strings.Trim(command, "z\x00") {
	case "PING":
		answer = "PONG"
	case "VERSION":
		answer = "ClamAV 1.5.0/27900/Fri Dec 25 06:00:00 2026"
	case "INSTREAM":
		var file bytes.Buffer
		for {
			var length uint32
			if err := binary.Read(r, binary.BigEndian, &length); err != nil {
				return
			}
			if length == 0 {
				break
			}
			if _, err := io.CopyN(&file, r, int64(length)); err != nil {
				return
			}
		}
		answer = "stream: OK"
		if bytes.Contains(file.Bytes(), []byte("EICAR-STANDARD-ANTIVIRUS-TEST-FILE")) {
			answer = "stream: Eicar-Test-Signature FOUND"
		}
	}
	_, _ = fmt.Fprint(c, answer+"\x00")
}
