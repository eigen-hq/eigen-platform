package cli

import (
	"archive/tar"
	"bufio"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"charm.land/huh/v2"
	"github.com/spf13/cobra"
)

type deployView struct {
	Name     string `json:"name"`
	Stage    string `json:"stage"`
	WaitsFor string `json:"waitsFor"`
	Summary  string `json:"summary"`
	Question string `json:"question"`
	Input    struct {
		Kind string `json:"kind"`
		URL  string `json:"url"`
		File string `json:"file"`
	} `json:"input"`
	Requester struct {
		Name string `json:"name"`
	} `json:"requester"`
	Asks []struct {
		Key  string `json:"key"`
		Text string `json:"text"`
	} `json:"asks"`
	Proposed string `json:"proposedName"`
	Title    string `json:"title"`
	Change   string `json:"change"`
	App      string `json:"app"`
	URL      string `json:"url"`
	Start    *struct {
		Mode string `json:"mode"`
	} `json:"start"`
	Credentials []struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Optional    bool   `json:"optional"`
		Set         bool   `json:"set"`
	} `json:"credentials"`
}

func (d *deployView) title() string { return safe(cmp.Or(d.Title, d.App, d.Proposed, d.Name)) }

func (d *deployView) now() string {
	switch d.Stage {
	case "Queued", "Reading":
		return say("Reading it")
	case "Build":
		return say("Building %s", d.title())
	case "Start":
		return say("Starting %s", d.title())
	case "Try", "Check":
		return say("Checking %s", d.title())
	}
	return say("Working on %s", d.title())
}

// deployAsk is all somebody may say beforehand, so a pipeline needs no one.
type deployAsk struct {
	what, app, name, who, ref, path, secrets string
	port                                     int
	groups                                   []string
}

// deployCmd brings any software in: this folder, a repository, an image.
func (a *app) deployCmd() *cobra.Command {
	var ask deployAsk
	c := a.waitFlag(&cobra.Command{Use: "deploy [folder|repository|image]", Short: say("Run this folder, a repository or an image as an app"), Args: takes(1),
		Long: say("Runs software as an app of your company, with sign-in, backups and updates.\nWithout an argument it takes the folder you are in. What Git ignores stays here, and so do .env files."),
		Example: Name + " deploy\n" + Name + " deploy github.com/acme/wiki --ref v2.1\n" + Name + " deploy ghcr.io/acme/wiki:2.1 --name wiki --for company\n" +
			Name + " deploy --app wiki",
		RunE: func(cmd *cobra.Command, args []string) error {
			ask.what = cmp.Or(strings.Join(args, ""), ".")
			if ask.who != "" && ask.who != "me" && ask.who != "company" {
				return &failure{code: exitUsage, Title: say("%s is no answer here", "--for "+ask.who), Detail: "me, company"}
			}
			return a.deploy(cmd, ask)
		}})
	f := c.Flags()
	f.StringVar(&ask.app, "app", "", say("Bring the new state to this app, which a deploy made"))
	f.StringVar(&ask.name, "name", "", say("What to call the app"))
	f.StringVar(&ask.who, "for", "", say("Who it is for: `me` or company"))
	f.StringSliceVar(&ask.groups, "group", nil, say("Open it only to this group; can be given more than once"))
	f.StringVar(&ask.ref, "ref", "", say("The branch, tag or commit of a repository"))
	f.StringVar(&ask.path, "path", "", say("The app's `folder` inside the repository"))
	f.IntVar(&ask.port, "port", 0, say("The port it answers on, when it is not found by itself"))
	f.StringVar(&ask.secrets, "secrets", "", say("A `file` with NAME=value lines for the keys the app asks for; - reads the input"))
	return ops(c, "createDeploy", "uploadDeploy", "getDeploy", "listDeploys", "againDeploy", "startDeploy", "setDeployCredentials", "allowDeploy", "approveChange", "getChange")
}

var (
	repo  = regexp.MustCompile(`^(https?://|git@|ssh://)|\.git$|^(github\.com|gitlab\.com|codeberg\.org)/`)
	image = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*(\.[a-z0-9.-]+)?(:[0-9]+)?(/[a-z0-9._-]+)*(:[A-Za-z0-9._-]+)?(@sha256:[a-f0-9]{64})?$`)
)

func (a *app) deploy(cmd *cobra.Command, ask deployAsk) error {
	ctx := cmd.Context()
	secrets, err := a.keyFile(ask.secrets)
	if err != nil {
		return err
	}
	c, err := a.connect(ctx)
	if err != nil {
		return err
	}
	st, statErr := os.Stat(ask.what)
	// again is the deploy that made the app: the new state goes the same way.
	var again *deployView
	if ask.app != "" {
		if again, err = a.madeBy(ctx, c, ask.app); err != nil {
			return err
		}
	}
	folder := statErr == nil && st.IsDir()
	if again != nil && (again.Input.Kind == "upload" && !folder || again.Input.Kind != "upload" && ask.what != ".") {
		return &failure{code: exitUsage, Title: say("%s came another way", ask.app), Detail: say("An app takes its new state from where it came: a folder for one that was sent as a folder, else leave the source out."), Next: []step{{Command: Name + " deploy --app " + ask.app}}}
	}
	if again != nil && len(ask.groups) > 0 {
		return &failure{code: exitUsage, Title: say("This does not go with --app"), Detail: say("A new state changes nothing about who may open the app."), Next: []step{{Command: Name + " apps access " + ask.app + " --add " + quote(ask.groups[0])}}}
	}
	if again != nil && (ask.path != "" || ask.name != "" || ask.port > 0 || ask.who != "" || ask.ref != "" && again.Input.Kind != "git") {
		return &failure{code: exitUsage, Title: say("This does not go with --app"), Detail: say("The app keeps its name, its folder, its port and who it is for; --ref is for one from a repository.")}
	}
	var anew any
	if ask.ref != "" {
		anew = map[string]string{"ref": ask.ref}
	}
	var d deployView
	var raw json.RawMessage
	switch {
	case again != nil && again.Input.Kind != "upload" && ask.what == ".":
		raw, err = c.do(ctx, http.MethodPost, at("/v0/deploys/{name}/again", again.Name), anew, &d)
	case folder:
		raw, err = a.upload(ctx, c, ask, again, &d)
	case statErr == nil:
		var b []byte
		if b, err = os.ReadFile(ask.what); err != nil {
			return err
		}
		kind := "compose"
		if regexp.MustCompile(`(?m)^kind:\s*App\s*$`).Match(b) {
			kind = "manifest"
		}
		raw, err = c.do(ctx, http.MethodPost, "/v0/deploys", map[string]any{"kind": kind, "text": string(b)}, &d)
	case repo.MatchString(ask.what):
		url := ask.what
		if !strings.Contains(url, "://") && !strings.HasPrefix(url, "git@") {
			url = "https://" + url
		}
		body := map[string]any{"kind": "git", "url": url}
		if ask.ref != "" {
			body["ref"] = ask.ref
		}
		if ask.path != "" {
			body["path"] = ask.path
		}
		raw, err = c.do(ctx, http.MethodPost, "/v0/deploys", body, &d)
	case image.MatchString(ask.what) && strings.ContainsAny(ask.what, "/:"):
		raw, err = c.do(ctx, http.MethodPost, "/v0/deploys", map[string]any{"kind": "image", "url": ask.what}, &d)
	default:
		return &failure{code: exitUsage, Title: say("%s is no folder, repository or image", quote(ask.what)), Next: []step{{Text: say("From the catalog:"), Command: Name + " apps install " + ask.what}, {Command: cmd.CommandPath() + " --help"}}}
	}
	if err != nil {
		return err
	}
	return a.seeThrough(cmd, c, ask, secrets, &d, raw)
}

// seeThrough follows a deploy to its end and answers what it asks: from the
// options, by the person, or it says what is missing.
func (a *app) seeThrough(cmd *cobra.Command, c *client, ask deployAsk, secrets map[string]string, d *deployView, raw json.RawMessage) error {
	ctx := cmd.Context()
	path := at("/v0/deploys/{name}", d.Name)
	page := strings.Replace(c.base, "://api.", "://console.", 1) + "/apps/deploy/" + d.Name
	spin := a.doing(d.now())
	defer func() { spin.end() }()
	read := func() error {
		next := deployView{}
		r, err := c.get(ctx, path, &next)
		if err == nil {
			*d, raw = next, r
			spin.say(d.now())
		}
		return err
	}
	underWay := func() error {
		spin.end()
		return a.answer(raw, func() error { a.done(say("%s, under way", d.now())); a.tell("  %s", page); return nil })
	}
	// Keys from a file are given once it asks for them, so until then it is
	// not left alone.
	started, allowed, given := false, false, len(secrets) == 0
	for wait := time.Second; ; wait = min(wait+wait/5, 5*time.Second) {
		// A new state of an app starts by itself, the way the app once did.
		started = started || d.Start != nil
		switch d.Stage {
		case "WaitingForYou", "WaitingForApproval", "Ready", "Failed", "Cancelled":
		default:
			if started && d.WaitsFor == "no-ai" {
				spin.end()
				return &failure{Result: raw, code: exitWaits, Title: say("%s waits for an AI", d.title()), Detail: say("It goes on by itself once an admin connects one."), Next: []step{{Link: page}}}
			}
			if started && a.noWait && given {
				return underWay()
			}
		}
		switch d.Stage {
		case "Understood":
			if started {
				break
			}
			spin.end()
			if err := a.startDeploy(cmd, c, ask, secrets, d); err != nil {
				return err
			}
			started, spin = true, a.doing(d.now())
			if a.noWait {
				if err := read(); err != nil {
					return err
				}
				return underWay()
			}
		case "WaitingForYou":
			spin.end()
			if err := a.answerDeploy(cmd, c, secrets, d, page, &allowed); err != nil {
				return err
			}
			given, spin = true, a.doing(d.now())
		case "WaitingForApproval":
			spin.end()
			// Who starts it and may decide has said yes with that.
			if d.Change != "" && ask.who != "me" {
				var ch change
				if _, err := c.get(ctx, at("/v0/changes/{name}", d.Change), &ch); err != nil {
					return err
				}
				if ch.Phase == "WaitingForApproval" {
					if !ch.MayDecide {
						return &failure{Result: raw, code: exitWaits, Title: say("%s waits for an admin's yes", d.title()), Detail: safe(cmp.Or(ch.WhyYou, ch.WaitsFor)), Next: []step{{Link: page}}}
					}
					if ch.WhyYou != "" {
						if err := a.sure(say("Install %s for the company?", d.title()), safe(ch.WhyYou)); err != nil {
							return err
						}
					}
					if _, err := c.call(ctx, http.MethodPost, at("/v0/changes/{name}/approve", d.Change), map[string]any{"revision": ch.Revision}); err != nil {
						return err
					}
				}
			}
			spin = a.doing(d.now())
		case "Ready":
			spin.end()
			return a.answer(raw, func() error {
				a.done(say("%s runs", d.title()))
				if d.URL != "" {
					a.tell("  %s", a.paint(hue, safe(d.URL)))
				}
				return nil
			})
		case "Failed", "Cancelled":
			spin.end()
			if d.Stage == "Cancelled" {
				return &failure{Result: raw, Title: say("The deploy was canceled")}
			}
			return &failure{Result: raw, Title: say("%s does not run yet", d.title()), Detail: safe(d.Summary), Next: []step{{Text: say("What happened, step by step:"), Link: page}}}
		}
		if err := sleep(ctx, wait); err != nil {
			spin.end()
			a.goesOn(page)
			return err
		}
		if err := read(); err != nil {
			return err
		}
	}
}

func (a *app) startDeploy(cmd *cobra.Command, c *client, ask deployAsk, secrets map[string]string, d *deployView) error {
	ctx := cmd.Context()
	name, who := cmp.Or(ask.name, d.Proposed), ask.who
	if who == "" && len(ask.groups) > 0 {
		who = "company"
	}
	if a.talks && (ask.name == "" || who == "") {
		a.tell("%s %s", a.paint(good, "✓"), wrap(safe(d.Summary), a.lineWidth()))
		if ask.name == "" {
			if err := a.ask(huh.NewInput().Title(say("What to call it?")).Value(&name)); err != nil {
				return err
			}
		}
		if who == "" {
			var err error
			if who, err = choose(a, say("Who is it for?"), []huh.Option[string]{huh.NewOption(say("Only me"), "me"), huh.NewOption(say("The company"), "company")}); err != nil {
				return err
			}
		}
	}
	// Alone it reaches nobody else: the careful one when nobody says.
	mode := map[string]string{"company": "company"}[who]
	body := map[string]any{"name": name, "mode": cmp.Or(mode, "personal")}
	if ask.port > 0 {
		body["port"] = ask.port
	}
	if len(ask.groups) > 0 {
		body["groups"] = ask.groups
	}
	if err := a.giveKeys(ctx, c, secrets, d); err != nil {
		return err
	}
	_, err := c.call(ctx, http.MethodPost, at("/v0/deploys/{name}/start", d.Name), body)
	return err
}

func (a *app) giveKeys(ctx context.Context, c *client, secrets map[string]string, d *deployView) error {
	values := map[string]string{}
	for _, k := range d.Credentials {
		if v := secrets[k.Name]; v != "" && !k.Set {
			values[k.Name] = v
		}
	}
	if len(values) == 0 {
		return nil
	}
	_, err := c.call(ctx, http.MethodPut, at("/v0/deploys/{name}/credentials", d.Name), map[string]any{"values": values})
	return err
}

// answerDeploy gives a deploy what it waits for: keys, a yes to what it wants
// to reach. Anything else is a conversation, and its page holds it.
func (a *app) answerDeploy(cmd *cobra.Command, c *client, secrets map[string]string, d *deployView, page string, allowed *bool) error {
	ctx := cmd.Context()
	var lacks []string
	for _, k := range d.Credentials {
		if k.Set || k.Optional || secrets[k.Name] != "" {
			continue
		}
		if !a.talks {
			lacks = append(lacks, k.Name)
			continue
		}
		value := ""
		if err := a.ask(huh.NewInput().Title(k.Name).Description(wrap(safe(k.Description), a.lineWidth())).EchoMode(huh.EchoModePassword).Value(&value)); err != nil {
			return err
		}
		if secrets == nil {
			secrets = map[string]string{}
		}
		secrets[k.Name] = value
	}
	if len(lacks) > 0 {
		return &failure{code: exitUsage, Title: say("Missing: %s", strings.Join(lacks, ", ")), Detail: say("Put them into a file as NAME=value and name it with --secrets."), Next: []step{{Link: page}}}
	}
	if err := a.giveKeys(ctx, c, secrets, d); err != nil {
		return err
	}
	if len(d.Asks) > 0 && !*allowed {
		var keys, wants []string
		for _, x := range d.Asks {
			keys, wants = append(keys, x.Key), append(wants, "• "+safe(x.Text))
		}
		if err := a.sure(say("May %s reach this?", d.title()), strings.Join(wants, "\n")); err != nil {
			return err
		}
		*allowed = true
		_, err := c.call(ctx, http.MethodPost, at("/v0/deploys/{name}/allow", d.Name), map[string]any{"allow": keys})
		return err
	}
	if d.Question != "" {
		return &failure{code: exitWaits, Title: say("%s has a question", d.title()), Detail: safe(d.Question), Next: []step{{Text: say("Answer it there:"), Link: page}}}
	}
	return nil
}

// madeBy is the last deploy of an app.
func (a *app) madeBy(ctx context.Context, c *client, app string) (*deployView, error) {
	var all []deployView
	if _, err := c.get(ctx, "/v0/deploys", &all); err != nil {
		return nil, err
	}
	var names []string
	for i, d := range all {
		if d.App == app && d.Stage != "Cancelled" {
			return &all[i], nil
		}
		if d.App != "" {
			names = append(names, d.App)
		}
	}
	return nil, noSuch(say("No deploy made an app called %s", quote(app)), app, names, Name+" apps list")
}

// keyFile reads NAME=value lines, as a .env file has them.
func (a *app) keyFile(path string) (map[string]string, error) {
	if path == "" {
		return nil, nil
	}
	b, err := a.read(path)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for s := bufio.NewScanner(bytes.NewReader(b)); s.Scan(); {
		l := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s.Text()), "export "))
		k, v, ok := strings.Cut(l, "=")
		if l == "" || l[0] == '#' || !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) > 1 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		}
		out[strings.TrimSpace(k)] = v
	}
	return out, nil
}

const mostUpload = 100 << 20

func (a *app) upload(ctx context.Context, c *client, ask deployAsk, again *deployView, d *deployView) (json.RawMessage, error) {
	dir, err := filepath.Abs(ask.what)
	if err != nil {
		return nil, err
	}
	spin := a.doing(say("Packing %s", filepath.Base(dir)))
	defer func() { spin.end() }()
	files, err := filesOf(ctx, dir)
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, &failure{code: exitUsage, Title: say("There is nothing in %s to run", dir)}
	}
	// Whoever is in their home folder by accident sends no private files.
	if home, _ := os.UserHomeDir(); dir == home || dir == filepath.Dir(dir) {
		return nil, &failure{code: exitUsage, Title: say("%s is no folder of an app", dir), Detail: say("Go to the app's folder first, or name it.")}
	}
	packed, err := pack(dir, files)
	if err != nil {
		return nil, err
	}
	spin.say(say("Sending %d files, %s", len(files), size(float64(packed.Len()))))
	q := []string{"file", filepath.Base(dir) + ".tar.gz", "path", ask.path}
	if again != nil && again.Input.Kind == "upload" {
		q = append(q, "again", again.Name)
	}
	resp, err := c.send(ctx, http.MethodPost, with("/v0/deploys/upload", q...), packed, "application/octet-stream")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, c.unreachable(err)
	}
	return raw, json.Unmarshal(raw, d)
}

// left stays on the person's computer, also where no Git says so: what is
// made again there, and what holds secrets.
var left = []string{".git", "node_modules", ".venv", "venv", "__pycache__", ".DS_Store", ".next", ".svelte-kit", ".terraform", ".idea", ".ssh", ".aws"}

func secretFile(name string) bool {
	return name == ".env" || strings.HasPrefix(name, ".env.") && !slices.Contains([]string{".env.example", ".env.sample", ".env.template"}, name) ||
		strings.HasSuffix(name, ".pem") || strings.HasPrefix(name, "id_rsa") || strings.HasPrefix(name, "id_ed25519")
}

// inGit says whether the folder lies in a repository.
func inGit(dir string) bool {
	if whole, err := filepath.Abs(dir); err == nil {
		dir = whole
	}
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return true
		}
		up := filepath.Dir(dir)
		if up == dir {
			return false
		}
		dir = up
	}
}

func filesOf(ctx context.Context, dir string) ([]string, error) {
	var all []string
	git := exec.CommandContext(ctx, "git", "-C", dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if b, err := git.Output(); err == nil {
		for _, f := range strings.Split(strings.TrimRight(string(b), "\x00"), "\x00") {
			if f != "" {
				all = append(all, f)
			}
		}
	} else if inGit(dir) {
		// What Git ignores must not go along only because Git cannot say.
		why := err.Error()
		if bad := (*exec.ExitError)(nil); errors.As(err, &bad) {
			why = strings.TrimSpace(string(bad.Stderr))
		}
		return nil, &failure{Title: say("Git does not say which files belong to the app"), Detail: say("Nothing was sent, since files Git ignores could be among them.") + "\n" + safe(why)}
	} else if err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() && p != dir && slices.Contains(left, e.Name()) {
			return filepath.SkipDir
		}
		if !e.IsDir() {
			rel, err := filepath.Rel(dir, p)
			if err != nil {
				return err
			}
			all = append(all, filepath.ToSlash(rel))
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(f string) bool {
		if secretFile(filepath.Base(f)) {
			return true
		}
		for _, part := range strings.Split(f, "/") {
			if slices.Contains(left, part) {
				return true
			}
		}
		return false
	}), nil
}

func pack(dir string, files []string) (*bytes.Buffer, error) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	t := tar.NewWriter(z)
	for _, f := range files {
		p := filepath.Join(dir, filepath.FromSlash(f))
		st, err := os.Lstat(p)
		if errors.Is(err, os.ErrNotExist) {
			continue // deleted, and Git does not know yet
		}
		if err != nil {
			return nil, err
		}
		link := ""
		switch {
		case st.Mode()&os.ModeSymlink != 0:
			// One that leads out of the folder would lead nowhere there.
			if link, err = os.Readlink(p); err != nil {
				return nil, err
			}
			if to := filepath.Join(filepath.Dir(p), link); filepath.IsAbs(link) || to != dir && !strings.HasPrefix(to, dir+string(filepath.Separator)) {
				continue
			}
		case !st.Mode().IsRegular():
			continue
		}
		h, err := tar.FileInfoHeader(st, link)
		if err != nil {
			return nil, err
		}
		// Nothing about this computer or who uses it goes along.
		h.Name, h.Uid, h.Gid, h.Uname, h.Gname = f, 0, 0, "", ""
		if err := t.WriteHeader(h); err != nil {
			return nil, err
		}
		if link != "" {
			continue
		}
		r, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		_, err = io.Copy(t, io.LimitReader(r, st.Size()))
		if err = errors.Join(err, r.Close()); err != nil {
			return nil, err
		}
		if b.Len() > mostUpload {
			return nil, &failure{code: exitUsage, Title: say("This folder is too big to send"), Detail: say("%s at most, packed. Mostly it holds something that is made again anyway: put it into .gitignore.", strconv.Itoa(mostUpload>>20)+" MB")}
		}
	}
	return &b, errors.Join(t.Close(), z.Close())
}
