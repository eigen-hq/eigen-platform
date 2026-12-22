// Package pack wraps the program for people's computers (internal/device)
// into the packages their systems install with a click: the cell makes them
// itself, so they know the cell and whose computer it will be.
package pack

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/rpmpack"

	"github.com/eigen-hq/eigen-platform/internal/device"
)

// Name is the package's name on the computer.
const Name = "cell-device"

const (
	summary = "Company computer"
	about   = "Tells your company whether this computer is encrypted, up to date and has room left, and sets up what the company set for it: apps, updates, screen lock and Wi-Fi. A computer reported lost is locked. It never reads files, websites or messages."
	unit    = `[Unit]
Description=Company computer
Wants=network-online.target
After=network-online.target

[Service]
ExecStart=/usr/bin/cell-device run
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
`
	remove = `systemctl disable --now cell-device >/dev/null 2>&1 || true
/usr/bin/cell-device leave || true
rm -f /etc/cell-device.json
`
)

// setup is what runs once the files are there. The configuration holds a
// code, so it is written here and only root reads it.
func setup(c device.Config) (string, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return "", err
	}
	if bytes.ContainsRune(b, '\'') {
		return "", errors.New("the configuration holds a quote")
	}
	return `umask 077
printf '%s\n' '` + string(b) + `' >/etc/cell-device.json
systemctl daemon-reload || true
systemctl enable cell-device >/dev/null 2>&1 || true
systemctl restart cell-device || true
`, nil
}

// version grows with time: a package made later installs over an older one,
// which is how a computer joins again.
func version(at time.Time) string { return fmt.Sprintf("1.%d", at.Unix()) }

type file struct {
	name string
	body []byte
	mode int64
}

func files(program []byte) []file {
	return []file{{"/usr/bin/cell-device", program, 0o755}, {"/usr/lib/systemd/system/cell-device.service", []byte(unit), 0o644}}
}

// Deb writes the package for Debian, Ubuntu and their relatives. arch is Go's.
func Deb(w io.Writer, program []byte, arch string, c device.Config, at time.Time) error {
	post, err := setup(c)
	if err != nil {
		return err
	}
	size := 0
	for _, f := range files(program) {
		size += len(f.body)
	}
	control, err := tarball(at, []file{
		{"control", fmt.Appendf(nil, "Package: %s\nVersion: %s\nArchitecture: %s\nMaintainer: %s <admin@%s>\nInstalled-Size: %d\nDepends: systemd\nSection: admin\nPriority: optional\nDescription: %s\n %s\n",
			Name, version(at), arch, "Your company", strings.TrimPrefix(c.Host, "api."), size/1024, summary, about), 0o644},
		{"postinst", []byte("#!/bin/sh\nset -e\n[ \"$1\" = configure ] || exit 0\n" + post), 0o755},
		{"prerm", []byte("#!/bin/sh\n[ \"$1\" = remove ] || exit 0\n" + remove), 0o755},
	})
	if err != nil {
		return err
	}
	data, err := tarball(at, files(program))
	if err != nil {
		return err
	}
	// An ar archive of three members.
	var out bytes.Buffer
	out.WriteString("!<arch>\n")
	for _, m := range []struct {
		name string
		body []byte
	}{{"debian-binary", []byte("2.0\n")}, {"control.tar.gz", control}, {"data.tar.gz", data}} {
		fmt.Fprintf(&out, "%-16s%-12d%-6d%-6d%-8s%-10d`\n", m.name, at.Unix(), 0, 0, "100644", len(m.body))
		out.Write(m.body)
		if len(m.body)%2 == 1 {
			out.WriteByte('\n')
		}
	}
	_, err = w.Write(out.Bytes())
	return err
}

func tarball(at time.Time, files []file) ([]byte, error) {
	var out bytes.Buffer
	z, err := gzip.NewWriterLevel(&out, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	t := tar.NewWriter(z)
	made := map[string]bool{}
	for _, f := range files {
		name := "./" + strings.TrimPrefix(f.name, "/")
		// dpkg wants each folder before what is in it.
		for i, c := range name {
			if dir := name[:i+1]; c == '/' && !made[dir] {
				made[dir] = true
				if err := t.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: dir, Mode: 0o755, ModTime: at, Uname: "root", Gname: "root"}); err != nil {
					return nil, err
				}
			}
		}
		if err := t.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: f.mode, Size: int64(len(f.body)), ModTime: at, Uname: "root", Gname: "root"}); err != nil {
			return nil, err
		}
		if _, err := t.Write(f.body); err != nil {
			return nil, err
		}
	}
	err = errors.Join(t.Close(), z.Close())
	return out.Bytes(), err
}

// RPM writes the package for Fedora and its relatives.
func RPM(w io.Writer, program []byte, arch string, c device.Config, at time.Time) error {
	post, err := setup(c)
	if err != nil {
		return err
	}
	name := map[string]string{"amd64": "x86_64", "arm64": "aarch64"}[arch]
	r, err := rpmpack.NewRPM(rpmpack.RPMMetaData{
		Name: Name, Version: version(at), Release: "1", Arch: name, OS: "linux", Summary: summary, Description: about,
		Vendor: "Your company", Licence: "AGPL-3.0-only", BuildTime: at, Compressor: "gzip:1",
	})
	if err != nil {
		return err
	}
	for _, f := range files(program) {
		r.AddFile(rpmpack.RPMFile{Name: f.name, Body: f.body, Mode: uint(f.mode), Owner: "root", Group: "root", MTime: uint32(at.Unix())}) //nolint:gosec // small and positive
	}
	r.AddPostin(post)
	r.AddPreun("[ \"$1\" = 0 ] || exit 0\n" + remove)
	return r.Write(w)
}
