package source

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// fitted is where the merge of a copied source (git_adapt.sh) writes what it
// found; tests set it.
var fitted = "/work/fit"

// What a fit report holds at most: it goes into the deploy's status, and
// its words into the task a person hands to their coding tool.
const (
	maxFitFiles   = 50
	maxCollisions = 20
	maxPlaces     = 10
	maxSubject    = 120
)

// storeFit stores what the merge found under its deploy's tag; none for a
// source that is no copy.
func storeFit(ctx context.Context, r *oci.Registry, tag string) error {
	fit, err := readFit(fitted)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	b, err := json.Marshal(fit)
	if err != nil {
		return err
	}
	_, err = r.PushSource(ctx, cell.FitReports, tag, cell.FitReportType, "application/json", bytes.NewReader(b), 1<<20)
	return err
}

// readFit reads what git_adapt.sh wrote into dir. Names and commit subjects
// are strangers' words: one line each, cut, without control characters.
func readFit(dir string) (*cellv1.DeployFit, error) {
	state, err := os.ReadFile(filepath.Join(dir, "state"))
	if err != nil {
		return nil, err
	}
	fit := &cellv1.DeployFit{}
	for _, l := range lines(state) {
		k, v, _ := strings.Cut(l, " ")
		switch k {
		case "result":
			fit.Result = v
		case "copy":
			fit.Copy = v
		case "project":
			fit.Project = v
		case "version":
			fit.Version = v
		case "base":
			fit.Base = v
		case "baseVersion":
			fit.BaseVersion = v
		case "tree":
			fit.Tree = v
		case "steps":
			n, err := strconv.ParseInt(v, 10, 32)
			if err != nil {
				return nil, fmt.Errorf("the merge's steps: %w", err)
			}
			fit.Steps = int32(n)
		}
	}
	if fit.Result == "" || fit.Copy == "" {
		return nil, errors.New("the merge did not say how it ended")
	}
	read := func(name string) ([]string, error) {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return lines(b), err
	}
	commits, err := read("commits")
	if err != nil {
		return nil, err
	}
	for _, l := range commits {
		id, subject, _ := strings.Cut(l, "\t")
		fit.Commits = append(fit.Commits, cellv1.FitCommit{ID: id, Subject: plain(subject, maxSubject)})
	}
	count, err := read("commitCount")
	if err != nil {
		return nil, err
	}
	if len(count) == 1 {
		n, err := strconv.ParseInt(count[0], 10, 32)
		if err != nil {
			return nil, fmt.Errorf("the copy's commits: %w", err)
		}
		fit.CommitCount = int32(n)
	}
	files, err := read("files")
	if err != nil {
		return nil, err
	}
	fit.FileCount = int32(len(files))
	for _, f := range files[:min(len(files), maxFitFiles)] {
		fit.Files = append(fit.Files, plain(f, 300))
	}
	holes, err := read("security")
	if err != nil {
		return nil, err
	}
	for _, h := range holes {
		if h = strings.ToUpper(h); strings.HasPrefix(h, "GHSA-") {
			h = "GHSA-" + strings.ToLower(h[5:])
		}
		if !slices.Contains(fit.Security, h) && len(fit.Security) < 20 {
			fit.Security = append(fit.Security, h)
		}
	}
	if fit.Result != cellv1.FitCollides {
		return fit, nil
	}
	return fit, readCollisions(dir, fit, read)
}

// conflict is git merge-tree's line about a file, such as
// "CONFLICT (modify/delete): a.go deleted in x and modified in y.".
var conflict = regexp.MustCompile(`^CONFLICT \(([a-z/ -]+)\): (.*)$`)

func readCollisions(dir string, fit *cellv1.DeployFit, read func(string) ([]string, error)) error {
	paths, err := read("paths")
	if err != nil {
		return err
	}
	told, err := read("collisions")
	if err != nil {
		return err
	}
	history, err := read("history")
	if err != nil {
		return err
	}
	fit.CollisionCount = int32(len(paths))
	for i, p := range paths[:min(len(paths), maxCollisions)] {
		c := cellv1.FitCollision{Path: plain(p, 300)}
		for _, l := range told {
			if m := conflict.FindStringSubmatch(l); m != nil && (strings.HasSuffix(m[2], " "+p) || strings.HasPrefix(m[2], p+" ")) {
				c.Kind = m[1]
				break
			}
		}
		n := strconv.Itoa(i + 1)
		f, err := os.Open(filepath.Join(dir, "file"+n))
		if err == nil {
			c.Lines, err = places(f)
			err = errors.Join(err, f.Close())
		}
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		for _, l := range history {
			part := strings.SplitN(l, "\t", 4)
			if len(part) != 4 || part[0] != n {
				continue
			}
			k := cellv1.FitCommit{ID: part[2], Subject: plain(part[3], maxSubject)}
			if part[1] == "ours" {
				c.Ours = append(c.Ours, k)
			} else {
				c.Theirs = append(c.Theirs, k)
			}
		}
		fit.Collisions = append(fit.Collisions, c)
	}
	return nil
}

// places are the lines of the copy's own file that collide, read from a
// merged file with Git's conflict markers.
func places(r io.Reader) ([]string, error) {
	b, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	var out []string
	line, start, side := 0, 0, 0 // side: 1 the copy's, 2 what both had, 3 the project's
	for l := range bytes.Lines(b) {
		switch {
		case side == 0 && bytes.HasPrefix(l, []byte("<<<<<<< ")):
			side, start = 1, line+1
		case side == 1 && bytes.HasPrefix(l, []byte("||||||| ")):
			side = 2
		case (side == 1 || side == 2) && bytes.Equal(bytes.TrimRight(l, "\r\n"), []byte("=======")):
			side = 3
		case side == 3 && bytes.HasPrefix(l, []byte(">>>>>>> ")):
			side = 0
			at := strconv.Itoa(start)
			if line > start {
				at += "-" + strconv.Itoa(line)
			}
			if len(out) < maxPlaces {
				out = append(out, at)
			}
		case side < 2:
			line++
		}
	}
	return out, nil
}

func lines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
}

// plain makes one short line of a stranger's words.
func plain(s string, most int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || !unicode.IsPrint(r) && r != ' ' {
			return -1
		}
		return r
	}, strings.ToValidUTF8(s, ""))
	if r := []rune(s); len(r) > most {
		s = string(r[:most]) + "..."
	}
	return s
}
