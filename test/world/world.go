// Package world builds a whole cell on one computer in about a minute,
// without a server (E-1030). The real installer sets it up on a real
// Kubernetes API with its controllers; the operator, the API, the sign-in,
// the ingress, the databases and every right are real. Only the machine is
// played: it runs the containers the platform itself is made of, what copies
// and brings back an app's files, and the company's own products, and says of
// every other that it is up, unless a test wants that one for real (Real).
// How large it is and how full, a test decides.
//
// What it cannot show is what needs a real machine: images that do not
// start, network policies, a disk that fails.
// test/restore.sh and test/update.sh have one.
package world

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/cache"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/format"
	"github.com/eigen-hq/eigen-platform/internal/movefake"
	"github.com/eigen-hq/eigen-platform/internal/passon"
)

const (
	// Domain is the cell's: the company of every story (docs/stories.md) got
	// it with the cell. Its people have their mail elsewhere, at
	// mueller-bau.example.
	Domain = "mueller-bau.cell.example"
	// Address is the public address of the cell's machine.
	Address = "203.0.113.10"
	// ownImage is what the installer is told to run as the platform; each
	// Release adds its number.
	ownImage = "cell-operator:world"

	// The world's own places in the cell's network. The addresses of pods and
	// Services lie beside them, as in every cell.
	kubeIP, insideIP, providerIP, dnsIP = "10.42.255.2", "10.42.255.3", "10.42.255.4", "10.42.255.10"
	// internet is where the registries are (registries): the platform fetches
	// images from public addresses alone, and these pass for some.
	internet, internetNet, registryIP = label + "-internet", "198.51.100.0/24", "198.51.100.3"
)

// World is a cell that runs.
type World struct {
	// Outside and Inside are HTTP proxies on this computer: the internet as
	// somebody out there sees it, where only the cell's own addresses exist,
	// and the cell's network as one of its pods sees it.
	Outside, Inside string
	// Link opens the new cell for the first person (E-681).
	Link string
	// front leads to the cell's ingress, for a client that speaks no proxy.
	front string
	// control is where the levers are (serve).
	control string

	root string
	dir  string
	arch string
	kube client.Client
	// seen is what is known of the cluster without asking: for what is looked
	// at again and again.
	seen   cache.Cache
	ca     *authority
	probes *http.Client
	// onlyIPv4 is whether the computer's kernel has no IPv6 at all, as in some
	// sandboxes.
	onlyIPv4 bool
	// base is the image our programs run in, own what is mounted into it, and
	// links the binary that holds each program, by the program's name.
	base  string
	own   []string
	links map[string]string

	// stop ends everything the world does, doing is what has to end by itself
	// first, and place is its place on this computer: there is one.
	stop  context.CancelFunc
	doing sync.WaitGroup
	place *os.File
	// door is where the machine answers what Kubernetes asks it (kubelet.go).
	door net.Listener

	mu sync.Mutex
	// levers are what tests have broken or held, by "namespace/workload".
	levers map[string]string
	// real are the namespaces of the apps that run for real (Real).
	real map[string]bool
	// memory and disk are the machine's, and written is what a test wrote into
	// a claim's volume, by "namespace/claim" (storage.go).
	memory, disk int64
	written      map[string]int64
	// changed counts what tests made of either, and told is how much of it the
	// cell's metrics know, so that a test can wait for them (known).
	changed, told int
	// stores is whether the cell keeps its volumes in Longhorn by now.
	stores bool

	// runs is which build of each program runs, by its name.
	runs map[string]string
	// releases is how often the installer ran again.
	releases int
	renews   sync.Mutex
}

// Up builds a cell from this checkout and returns once the installer is done.
// It takes away what an earlier world left behind; one that is still up is
// waited for. Down ends it, also after an error.
func Up(ctx context.Context, root string) (*World, error) {
	w := &World{root: root, dir: filepath.Join(root, "bin", "world"), levers: map[string]string{}, real: map[string]bool{}, memory: usualMemory, disk: usualDisk, written: map[string]int64{}}
	ctx, w.stop = context.WithCancel(ctx)
	if err := w.alone(ctx); err != nil {
		return w, err
	}
	if err := dockerRuns(ctx); err != nil {
		return w, err
	}
	if err := clean(ctx); err != nil {
		return w, err
	}
	if err := os.MkdirAll(w.dir, 0o755); err != nil {
		return w, err
	}
	for _, old := range []string{"pods", "claims", "logs", "people", "archive"} {
		if err := w.remove(old); err != nil {
			return w, err
		}
	}
	if err := os.MkdirAll(filepath.Join(w.dir, "logs"), 0o755); err != nil {
		return w, err
	}
	var err error
	if w.arch, err = docker(ctx, "info", "-f", "{{.Architecture}}"); err != nil {
		return w, err
	}
	w.arch = strings.NewReplacer("x86_64", "amd64", "aarch64", "arm64").Replace(w.arch)
	if w.ca, err = newAuthority(); err != nil {
		return w, err
	}
	// The programs and Kubernetes come up side by side.
	built := make(chan error, 1)
	go func() { built <- w.build(ctx) }()
	kubeErr := w.kubernetes(ctx)
	if err := errors.Join(<-built, kubeErr); err != nil {
		return w, err
	}
	w.runs = w.sums()
	if err := errors.Join(w.network(ctx), w.provider(ctx)); err != nil {
		return w, err
	}
	m := &machine{w: w, kube: w.kube, seen: w.seen, pods: map[types.UID]*pod{}}
	if err := errors.Join(m.join(ctx), m.open(ctx, w.door)); err != nil {
		return w, fmt.Errorf("the machine: %w", err)
	}
	w.doing.Go(func() { m.run(ctx) })
	w.doing.Go(func() { (&around{w: w, kube: w.kube, seen: w.seen, ca: w.ca, cleared: map[types.UID]bool{}}).run(ctx) })
	if err := errors.Join(w.install(ctx), w.day(ctx)); err != nil {
		return w, err
	}
	if err := w.storage(ctx); err != nil {
		return w, err
	}
	var link corev1.Secret
	if err := w.kube.Get(ctx, client.ObjectKey{Namespace: "cell-system", Name: "cell-first-link"}, &link); err != nil {
		return w, err
	}
	w.Link = "https://console." + Domain + "/welcome#" + string(link.Data["token"])
	return w, w.serve(ctx)
}

// Tell writes down what every part of the cell said so far, in bin/world/logs:
// once the world is gone, it is all there is to see of what went wrong in it.
func (w *World) Tell(ctx context.Context) error {
	names, err := docker(ctx, "ps", "-a", "--filter", "label="+label, "--format", "{{.Names}}")
	for _, name := range strings.Fields(names) {
		w.keepLog(ctx, name, strings.TrimPrefix(name, label+"-"))
	}
	// And how everything stood: an app that waits says for what in its status.
	stood, _ := exec.CommandContext(ctx, "docker", "exec", label+"-k3s", "kubectl", "get", "-A", "-o", "yaml", //nolint:gosec // fixed words
		"apps.cell.internal,changerequests.cell.internal,deployments,clusters.postgresql.cnpg.io,pods,events").CombinedOutput()
	return errors.Join(err, os.WriteFile(filepath.Join(w.dir, "logs", "stood.yaml"), stood, 0o600))
}

// Down ends the world and takes everything of it away that Docker holds.
func (w *World) Down(ctx context.Context) error {
	w.stop()
	w.doing.Wait()
	err := clean(ctx)
	if w.place != nil {
		err = errors.Join(err, w.place.Close())
	}
	return err
}

// remove deletes something the world wrote below bin/world, by the names on
// the way there. It never reaches anything else on this computer: a name that
// is missing or means another folder is refused, and so is a link out of it.
func (w *World) remove(names ...string) error {
	at, err := below(names...)
	if err != nil {
		return err
	}
	own, err := os.OpenRoot(w.dir)
	if err != nil {
		return err
	}
	defer func() { _ = own.Close() }()
	err = own.RemoveAll(at)
	if !errors.Is(err, fs.ErrPermission) {
		return err
	}
	// An app writes as whoever its image says, which only root could delete.
	// A container that sees this folder alone hands it over; what deletes
	// stays the line above.
	if is, err := own.Lstat(at); err != nil || !is.IsDir() {
		return errors.Join(fmt.Errorf("%s is no folder of the world", at), err)
	}
	mine := fmt.Sprintf("%d:%d", os.Getuid(), os.Getgid())
	if _, err := docker(context.Background(), "run", "--rm", "--label", label, "--network", "none", "-v", filepath.Join(w.dir, at)+":/theirs",
		"busybox:"+w.version("BUSYBOX_VERSION"), "sh", "-c", `chown -hR "$1" /theirs && chmod -R u+rwX /theirs`, "sh", mine); err != nil {
		return err
	}
	return own.RemoveAll(at)
}

// below joins the names of folders in one another, each a single one.
func below(names ...string) (string, error) {
	if len(names) == 0 || slices.ContainsFunc(names, func(n string) bool { return n != filepath.Base(n) || n == "." || !filepath.IsLocal(n) }) {
		return "", fmt.Errorf("refusing to delete %q: it does not name something of the world's own", names)
	}
	return filepath.Join(names...), nil
}

// version is a pinned version of deploy/versions.env.
func (w *World) version(name string) string {
	data, _ := os.ReadFile(filepath.Join(w.root, "deploy", "versions.env"))
	m := regexp.MustCompile(`(?m)^` + name + `=(\S+)$`).FindSubmatch(data)
	if m == nil {
		return ""
	}
	return string(m[1])
}

// build makes the platform's programs and pages from this checkout, as the
// image's Dockerfile does, and the part of the world that runs inside.
func (w *World) build(ctx context.Context) error {
	image := filepath.Join(w.dir, "image")
	if err := os.MkdirAll(image, 0o755); err != nil {
		return err
	}
	file, err := os.ReadFile(filepath.Join(w.root, "Dockerfile"))
	if err != nil {
		return err
	}
	base := regexp.MustCompile(`(?m)^FROM (\S+) AS operator$`).FindSubmatch(file)
	start := regexp.MustCompile(`(?m)^ADD --checksum=sha256:([0-9a-f]{64}) (\S+/start\.tar\.gz) `).FindSubmatch(file)
	programs := regexp.MustCompile(` -o /out/ ((?:\./cmd/\w+ ?)+)`).FindSubmatch(file)
	links := regexp.MustCompile(`ln -s (\w+) (\w+)`).FindAllSubmatch(file, -1)
	if base == nil || start == nil || programs == nil || links == nil {
		return errors.New("the Dockerfile no longer names the platform image's base, its programs or the start page the way test/world reads it")
	}
	w.base = string(base[1])
	mains := strings.Fields(string(programs[1]))
	var wg sync.WaitGroup
	errs := make([]error, 3)
	wg.Go(func() {
		for _, args := range [][]string{append([]string{"-o", image + "/"}, mains...), {"-o", filepath.Join(w.dir, "inside"), "./test/world/inside"},
			// The command for the terminal, for this computer alone (E-1890).
			{"-o", filepath.Join(image, "commands", "linux-"+w.arch), "./cmd/cli"}} {
			// Without the commit in it, a program differs only when its code does (Renew).
			cmd := exec.CommandContext(ctx, "go", append([]string{"build", "-trimpath", "-buildvcs=false"}, args...)...)
			cmd.Dir, cmd.Env = w.root, append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+w.arch)
			if out, err := cmd.CombinedOutput(); err != nil {
				errs[0] = fmt.Errorf("go build: %w\n%s", err, out)
				return
			}
		}
	})
	wg.Go(func() { errs[1] = w.console(ctx) })
	wg.Go(func() { errs[2] = w.startPage(ctx, string(start[1]), string(start[2])) })
	wg.Wait()
	w.own = []string{"-v", filepath.Join(image, "console") + ":/console:ro", "-v", filepath.Join(image, "start") + ":/start:ro", "-v", filepath.Join(image, "commands") + ":/commands:ro"}
	for _, main := range mains {
		name := filepath.Base(main)
		w.own = append(w.own, "-v", filepath.Join(image, name)+":/"+name+":ro")
	}
	// Each program is a link to the binary that holds it (E-1111).
	w.links = map[string]string{}
	for _, l := range links {
		in, name := string(l[1]), string(l[2])
		w.links[name] = in
		w.own = append(w.own, "-v", filepath.Join(image, in)+":/"+name+":ro")
	}
	return errors.Join(errs...)
}

// Renew brings into a world that is up what changed in this checkout since:
// it builds the platform again and starts what runs another program now.
func (w *World) Renew(ctx context.Context) error {
	w.renews.Lock()
	defer w.renews.Unlock()
	was := w.runs
	if err := w.build(ctx); err != nil {
		return err
	}
	now := w.sums()
	if was["inside"] != now["inside"] {
		// It starts again by itself and has its mails; what it was told is gone.
		if _, err := docker(ctx, "exec", label+"-inside", "killall", "inside"); err != nil {
			return err
		}
		if err := w.insideAnswers(ctx); err != nil {
			return err
		}
	}
	w.runs = now
	if was[steps] != now[steps] {
		// Only the installer brings the data along, and until then the new API
		// would change nothing (E-1580).
		return w.release(ctx)
	}
	ids, err := docker(ctx, "ps", "-q", "--filter", "label="+label, "--filter", "ancestor="+w.base)
	if err != nil {
		return err
	}
	// What runs an old program, by its pod, and how often it had started.
	old := map[string]int32{}
	starts := func(pod string) (n int32, well bool) {
		var all corev1.PodList
		if w.seen.List(ctx, &all) != nil {
			return 0, false
		}
		for i := range all.Items {
			if p := &all.Items[i]; p.Name == pod && len(p.Status.ContainerStatuses) > 0 {
				return p.Status.ContainerStatuses[0].RestartCount, ready(p)
			}
		}
		return 0, true // it is gone, and nobody waits for it
	}
	for _, id := range strings.Fields(ids) {
		out, err := docker(ctx, "inspect", "-f", "{{.Path}} {{.Name}}", id)
		if err != nil {
			return err
		}
		program, name, _ := strings.Cut(out, " ")
		if program = strings.TrimPrefix(program, "/"); was[program] == now[program] {
			continue
		}
		pod := strings.TrimPrefix(name, "/"+label+"-")
		old[pod], _ = starts(pod)
		if _, err := docker(ctx, "kill", id); err != nil {
			return err
		}
	}
	back := len(old) == 0
	for end := time.Now().Add(time.Minute); !back; sleep(ctx, 200*time.Millisecond) {
		for pod, before := range old {
			if n, well := starts(pod); well && n != before {
				delete(old, pod)
			}
		}
		// The ingress hears a moment later that they are back.
		back = len(old) == 0 && w.answers(ctx, "https://console."+Domain+"/")
		if !back && (time.Now().After(end) || ctx.Err() != nil) {
			return fmt.Errorf("with the new program the console does not come up again; still missing: %v", slices.Collect(maps.Keys(old)))
		}
	}
	return nil
}

// Release gives a world that is up a release, as a cell takes one: the
// installer of this checkout runs over it again. Its data counts as the first
// release left it, so every step for it runs, and every program gets another
// image, so each is replaced while people work.
func (w *World) Release(ctx context.Context) error {
	w.renews.Lock()
	defer w.renews.Unlock()
	return w.release(ctx)
}

func (w *World) release(ctx context.Context) error {
	var data corev1.ConfigMap
	if err := w.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: "cell-format"}, &data); err != nil {
		return err
	}
	data.Data = map[string]string{"format": strconv.Itoa(format.First)}
	if err := w.kube.Update(ctx, &data); err != nil {
		return err
	}
	w.releases++
	return w.install(ctx)
}

// steps are what a release does to the cell's data (E-670).
const steps = "steps.go"

// sums tells the world's programs apart, by their names, and the steps.
func (w *World) sums() map[string]string {
	out := map[string]string{}
	files, _ := filepath.Glob(filepath.Join(w.dir, "image", "*"))
	for _, at := range append(files, filepath.Join(w.dir, "inside"), filepath.Join(w.root, "internal", "format", steps)) {
		f, err := os.Open(at)
		if err != nil {
			continue
		}
		h := sha256.New()
		if _, err := io.Copy(h, f); err == nil {
			out[filepath.Base(at)] = string(h.Sum(nil))
		}
		_ = f.Close()
	}
	for name, in := range w.links {
		out[name] = out[in]
	}
	return out
}

// console builds the console's pages and copies them to where the platform
// reads them: who builds them again beside a running world, as make check
// does, takes nothing away from it.
func (w *World) console(ctx context.Context) error {
	if err := w.buildConsole(ctx); err != nil {
		return err
	}
	from, to := filepath.Join(w.root, "console", "dist"), filepath.Join(w.dir, "image", "console")
	// The first page of each language names every other by what is in it.
	pages, err := filepath.Glob(filepath.Join(from, "index*.html"))
	if err != nil {
		return err
	}
	same := len(pages) > 0
	for _, p := range pages {
		made, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		have, err := os.ReadFile(filepath.Join(to, filepath.Base(p)))
		same = same && err == nil && bytes.Equal(have, made)
	}
	if same {
		return nil
	}
	// The directory itself stays: it is mounted.
	old, _ := os.ReadDir(to)
	for _, f := range old {
		if err := w.remove("image", "console", f.Name()); err != nil {
			return err
		}
	}
	return os.CopyFS(to, os.DirFS(from))
}

// buildConsole builds the console's pages, unless they are newer than
// everything they are made from.
func (w *World) buildConsole(ctx context.Context) error {
	dir := filepath.Join(w.root, "console")
	if made, err := os.Stat(filepath.Join(dir, "dist", "index.html")); err == nil {
		newer := errors.New("newer")
		look := func(_ string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if i, err := d.Info(); err != nil || i.ModTime().After(made.ModTime()) && d.Name() != "schema.d.ts" {
				return newer
			}
			return nil
		}
		fresh := true
		for _, from := range []string{"src", "i18n", "public", "index.html", "package-lock.json", "vite.config.ts", "../api/openapi.yaml"} {
			if errors.Is(filepath.WalkDir(filepath.Join(dir, from), look), newer) {
				fresh = false
			}
		}
		if fresh {
			return nil
		}
	}
	script := "[ -d node_modules ] && [ node_modules/.package-lock.json -nt package-lock.json ] || npm ci --no-audit --no-fund; npm run gen && node i18n/build.ts"
	cmd := exec.CommandContext(ctx, "bash", "-ec", script)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("build the console: %w\n%s", err, out)
	}
	return nil
}

// startPage fetches the start page of the release the Dockerfile pins.
func (w *World) startPage(ctx context.Context, sum, url string) error {
	to := filepath.Join(w.dir, "image", "start")
	if have, err := os.ReadFile(filepath.Join(to, ".sha256")); err == nil && string(have) == sum {
		return nil
	}
	// The directory itself stays: it is mounted.
	old, _ := os.ReadDir(to)
	for _, f := range old {
		if err := w.remove("image", "start", f.Name()); err != nil {
			return err
		}
	}
	script := `f=$(mktemp); curl -fsSL --retry 3 -o "$f" "$1"
[ "$( (sha256sum "$f" 2>/dev/null || shasum -a 256 "$f") | cut -d' ' -f1)" = "$2" ] || { echo "$1 is not the pinned file" >&2; exit 1; }
tar -xzf "$f"; rm -f "$f"; printf %s "$2" >start/.sha256`
	cmd := exec.CommandContext(ctx, "bash", "-ec", script, "start", url, sum)
	cmd.Dir = filepath.Join(w.dir, "image")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("fetch the start page: %w\n%s", err, out)
	}
	return nil
}

// kubernetes starts the cell's Kubernetes: k3s as on a real machine, but
// without the part that runs containers, which the machine plays.
func (w *World) kubernetes(ctx context.Context) error {
	if _, err := docker(ctx, "network", "create", "--label", label, "--subnet", "10.42.0.0/15", "--ip-range", "10.42.255.128/25", "--gateway", "10.42.255.1", label); err != nil {
		return err
	}
	var host string
	var err error
	if w.door, host, err = door(); err != nil {
		return err
	}
	k3s := "rancher/k3s:" + strings.ReplaceAll(w.version("K3S_VERSION"), "+", "-")
	if _, err := docker(ctx, "run", "-d", "--name", label+"-k3s", "--label", label, "--network", label, "--ip", kubeIP, "--tmpfs", "/run", "--tmpfs", "/var/run", "-p", "127.0.0.1::6443",
		"--add-host", machineName+":"+host,
		k3s, "server", "--disable-agent", "--disable=servicelb,metrics-server", "--disable-network-policy", "--disable-cloud-controller", "--flannel-backend=none",
		"--tls-san=127.0.0.1", "--tls-san="+kubeIP,
		// It asks the machine by its name, and straight.
		"--egress-selector-mode=disabled", "--kube-apiserver-arg=kubelet-preferred-address-types=Hostname", "--kube-apiserver-arg=kubelet-certificate-authority="); err != nil {
		return err
	}
	at, err := docker(ctx, "port", label+"-k3s", "6443/tcp")
	if err != nil {
		return err
	}
	var last error
	for end := time.Now().Add(90 * time.Second); time.Now().Before(end); sleep(ctx, 200*time.Millisecond) {
		if last = w.connect(ctx, strings.TrimSpace(at)); last == nil {
			go func() { _ = w.seen.Start(ctx) }()
			return nil
		}
	}
	return fmt.Errorf("k3s does not come up: %w\n%s", last, logs(ctx, label+"-k3s", 20))
}

// access is how this computer reaches the cell's Kubernetes, as its owner.
func (w *World) access() (*rest.Config, error) {
	return clientcmd.BuildConfigFromFlags("", filepath.Join(w.dir, "kubeconfig"))
}

// connect writes the two kubeconfigs, for this computer and for the network,
// and asks whether Kubernetes answers.
func (w *World) connect(ctx context.Context, at string) error {
	conf, err := docker(ctx, "exec", label+"-k3s", "cat", "/etc/rancher/k3s/k3s.yaml")
	if err != nil {
		return err
	}
	for name, server := range map[string]string{"kubeconfig": at, "kubeconfig.inside": kubeIP + ":6443"} {
		if err := os.WriteFile(filepath.Join(w.dir, name), []byte(strings.ReplaceAll(conf, "127.0.0.1:6443", server)), 0o600); err != nil {
			return err
		}
	}
	cfg, err := w.access()
	if err != nil {
		return err
	}
	cfg.QPS, cfg.Burst = 500, 1000
	if err := cellv1.AddToScheme(scheme.Scheme); err != nil {
		return err
	}
	if w.kube, err = client.New(cfg, client.Options{}); err != nil {
		return err
	}
	if w.seen, err = cache.New(cfg, cache.Options{}); err != nil {
		return err
	}
	return w.kube.Get(ctx, client.ObjectKey{Name: "kube-system"}, &corev1.Namespace{})
}

// network starts the part of the world inside the cell's network.
func (w *World) network(ctx context.Context) error {
	crt, key, err := w.ca.issue(slices.Concat([]string{"*.example", "*.provider.example", "*.your-objectstorage.com", "api.openai.com"}, movefake.Hosts, registries))
	if err != nil {
		return err
	}
	images, host, err := door()
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: passOn(), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = srv.Serve(images) }()
	go func() { <-ctx.Done(); _ = srv.Close() }()
	_, port, err := net.SplitHostPort(images.Addr().String())
	if err != nil {
		return err
	}
	for name, data := range map[string][]byte{"ca.crt": w.ca.pem, "outside.crt": crt, "outside.key": key, "resolv.conf": []byte(resolv("default"))} {
		if err := os.WriteFile(filepath.Join(w.dir, name), data, 0o644); err != nil { //nolint:gosec // throwaway, and containers read it as other users
			return err
		}
	}
	busybox := "busybox:" + w.version("BUSYBOX_VERSION")
	if _, err := docker(ctx, "run", "-d", "--name", label+"-inside", "--label", label, "--network", label, "--ip", insideIP, "--cap-add", "NET_ADMIN",
		"--add-host", machineName+":"+host, "-p", "127.0.0.1::7000", "-p", "127.0.0.1::7001", "-p", "127.0.0.1::7443", "-v", w.dir+":/world:ro", "-v", filepath.Join(w.dir, "resolv.conf")+":/etc/resolv.conf:ro",
		busybox, "sh", "-c", `while :; do /world/inside "$@"; sleep 0.2; done`, "sh", "-ip", insideIP, "-domain", Domain, "-kubeconfig", "/world/kubeconfig.inside",
		"-cert", "/world/outside.crt", "-key", "/world/outside.key", "-ca", "/world/ca.crt",
		"-registries", strings.Join(registries, ","), "-registry", registryIP, "-images", "http://"+net.JoinHostPort(machineName, port)); err != nil {
		return err
	}
	for port, to := range map[string]*string{"7000": &w.Inside, "7001": &w.Outside, "7443": &w.front} {
		at, err := docker(ctx, "port", label+"-inside", port+"/tcp")
		if err != nil {
			return err
		}
		*to = "http://" + strings.TrimSpace(at)
	}
	if _, err := docker(ctx, "network", "create", "--label", label, "--subnet", internetNet, internet); err != nil {
		return err
	}
	if _, err := docker(ctx, "network", "connect", "--ip", registryIP, internet, label+"-inside"); err != nil {
		return err
	}
	proxy, err := url.Parse(w.Inside)
	if err != nil {
		return err
	}
	// Any certificate will do, as for the kubelet.
	w.probes = &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(proxy), DisableKeepAlives: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} //nolint:gosec // see above
	if err := w.insideAnswers(ctx); err != nil {
		return err
	}
	_, err = docker(ctx, "exec", label+"-inside", "test", "-e", "/proc/net/if_inet6")
	w.onlyIPv4 = err != nil
	return nil
}

// registries are where images and open models come from. The cell finds them once a test lets
// an app run for real (Real).
var registries = []string{"registry-1.docker.io", "auth.docker.io", "index.docker.io", "ghcr.io", "quay.io", "huggingface.co"}

// passOn is this computer's way out to them, which may lead through a proxy
// of its own. It follows a registry to where that keeps what is in an image.
func passOn() http.Handler {
	proxy := &httputil.ReverseProxy{ErrorLog: slog.NewLogLogger(slog.DiscardHandler, slog.LevelError), Transport: follows{}, Rewrite: func(r *httputil.ProxyRequest) {
		r.Out.URL.Scheme, r.Out.URL.Host, r.Out.Host = "https", r.In.Host, r.In.Host
	}}
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if !slices.Contains(registries, r.Host) {
			http.NotFound(rw, r)
			return
		}
		passon.Whole(proxy, rw, r)
	})
}

type follows struct{}

func (follows) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.RequestURI = ""
	return http.DefaultClient.Do(r)
}

// insideAnswers waits until the part of the world in the cell's network is up.
func (w *World) insideAnswers(ctx context.Context) (err error) {
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); sleep(ctx, 100*time.Millisecond) {
		if err = w.ask(ctx, http.MethodGet, "/mails", nil); err == nil {
			return nil
		}
	}
	return fmt.Errorf("the cell's network does not come up: %w\n%s", err, logs(ctx, label+"-inside", 20))
}

// ask asks the part of the world in the cell's network.
func (w *World) ask(ctx context.Context, method, path string, into any) error {
	req, err := http.NewRequestWithContext(ctx, method, w.Inside+path, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		return fmt.Errorf("%s: %s", resp.Status, bytes.TrimSpace(data))
	}
	if into == nil {
		return nil
	}
	return json.Unmarshal(data, into)
}

// answers is whether an address in the cell's network answers a GET well.
func (w *World) answers(ctx context.Context, at string) bool {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, at, nil)
	if err != nil {
		return false
	}
	resp, err := w.probes.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode < 400
}

// roots is where a program looks whom to trust.
const roots = "/etc/ssl/certs/ca-certificates.crt"

// image is what runs for an image a manifest names, and what is mounted into
// it: our own programs come from this checkout, and the world's authority
// signs what in a real cell a public one does. An app that trusts already
// has its list from the operator, and that authority is on it.
func (w *World) image(name string, trusts bool) (string, []string) {
	var trust []string
	if !trusts {
		trust = []string{"-v", filepath.Join(w.dir, "ca.crt") + ":" + roots + ":ro"}
	}
	switch {
	case realImage(name):
		// Whoever builds one of the products runs their own build of it:
		// WORLD_IMAGES="ghcr.io/eigen-hq/eigen-hr=eigen-hr:dev".
		for _, own := range strings.Fields(os.Getenv("WORLD_IMAGES")) {
			if published, build, _ := strings.Cut(own, "="); strings.HasPrefix(name, published+":") || strings.HasPrefix(name, published+"@") {
				return build, trust
			}
		}
		return name, trust
	case strings.HasPrefix(name, ownImage):
		return w.base, append(trust, w.own...)
	case strings.Contains(name, "/keycloak:"):
		return name, []string{"-v", filepath.Join(w.dir, "ca.crt") + ":/opt/keycloak/conf/truststores/world.pem:ro"}
	case strings.Contains(name, "/cell-mail:"), strings.Contains(name, "/llama.cpp:"):
		return name, trust
	case strings.Contains(name, "/agentgateway:"):
		if w.onlyIPv4 {
			trust = append(trust, "-e", "IPV6_ENABLED=false")
		}
		return name, trust
	case strings.HasPrefix(name, "nextcloud:"):
		// Brings a list of its own and copies it from here at every version.
		return name, []string{"-v", filepath.Join(w.dir, "ca.crt") + ":/usr/src/nextcloud/resources/config/ca-bundle.crt:ro"}
	}
	return name, nil
}

// install runs the installer of this checkout, as on a server with a public
// address and Let's Encrypt.
func (w *World) install(ctx context.Context) error {
	shims := filepath.Join(w.dir, "shims")
	if err := os.MkdirAll(shims, 0o755); err != nil {
		return err
	}
	for name, script := range map[string]string{"curl": curlShim, "kubectl": kubectlShim, "sleep": sleepShim, "ip": "#!/bin/sh\n"} {
		if err := os.WriteFile(filepath.Join(shims, name), []byte(script), 0o755); err != nil { //nolint:gosec // a script to run
			return err
		}
	}
	real, err := exec.LookPath("curl")
	if err != nil {
		return err
	}
	log, image := "install.log", ownImage
	if w.releases > 0 {
		log, image = fmt.Sprintf("release-%d.log", w.releases), fmt.Sprintf("%s-%d", ownImage, w.releases)
	}
	out, err := os.Create(filepath.Join(w.dir, "logs", log))
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()
	cmd := exec.CommandContext(ctx, "bash", filepath.Join(w.root, "deploy", "bootstrap.sh"))
	cmd.Stdout, cmd.Stderr = out, out
	cmd.Env = append(os.Environ(),
		"PATH="+shims+":"+filepath.Join(w.root, "bin")+":"+os.Getenv("PATH"), "KUBECONFIG="+filepath.Join(w.dir, "kubeconfig"), "RETRY_DELAY=1",
		"CELL_DOMAIN="+Domain, "CELL_INGRESS_IP="+Address, "CELL_PUBLIC_IP="+Address, "CELL_TLS=acme", "CELL_ACME_EMAIL=it@"+Domain,
		"CELL_JOIN_SERVER=https://"+Address+":6443", "CELL_DNS01_RESOLVERS="+insideIP+":53", "OPERATOR_IMAGE="+image, "BRIDGE_IMAGE=cell-bridge:world", "CELL_RELEASE=v0.0.0", "CELL_LANGUAGE=de",
		"WORLD_CURL="+real, "WORLD_KUBECTL="+filepath.Join(w.root, "bin", "kubectl"), "WORLD_FRONT="+strings.TrimPrefix(w.front, "http://"), "WORLD_CA="+filepath.Join(w.dir, "ca.crt"), "WORLD_CACHE="+filepath.Join(w.dir, "cache"))
	if err := cmd.Run(); err != nil {
		text, _ := os.ReadFile(out.Name())
		if len(text) > 4000 {
			text = text[len(text)-4000:]
		}
		return fmt.Errorf("the installer: %w\n%s", err, text)
	}
	return nil
}

// day keeps the cell's night half a day away. Between one and five in the
// morning it would bring its apps new versions while a test is at them; a test
// that wants that says so (Update).
func (w *World) day(ctx context.Context) error {
	var night corev1.ConfigMap
	if err := w.kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Updates}, &night); err != nil {
		return err
	}
	if night.Data == nil {
		night.Data = map[string]string{}
	}
	night.Data["start"], night.Data["hours"] = strconv.Itoa(time.Now().UTC().Add(12*time.Hour).Hour()), "1"
	return w.kube.Update(ctx, &night)
}

// curlShim is the installer's curl: what it downloads stays for the next
// world, and the cell's own addresses are here.
const curlShim = `#!/usr/bin/env bash
set -euo pipefail
to="" url=""
for ((i = 1; i <= $#; i++)); do
  case ${!i} in
    -o) j=$((i + 1)) to=${!j} ;;
    https://github.com/*) url=${!i} ;;
  esac
done
if [ -n "$url" ] && [ -n "$to" ]; then
  kept=$WORLD_CACHE/$(printf %s "$url" | cksum | cut -d' ' -f1)
  mkdir -p "$WORLD_CACHE"
  [ -s "$kept" ] || { "$WORLD_CURL" "$@" && cp "$to" "$kept.new" && mv "$kept.new" "$kept"; }
  cp "$kept" "$to"
  exec true
fi
exec "$WORLD_CURL" --noproxy "$CELL_DOMAIN" --cacert "$WORLD_CA" --connect-to "auth.$CELL_DOMAIN:443:$WORLD_FRONT" --connect-to "console.$CELL_DOMAIN:443:$WORLD_FRONT" "$@"
`

// sleepShim shortens the installer's waits: a real cell takes minutes for
// what is up at once here.
const sleepShim = `#!/bin/sh
exec /bin/sleep 0.3
`

// kubectlShim is the installer's kubectl. Nobody can look into a container
// that is only played, so what the installer asks the mesh server in there
// is answered here.
const kubectlShim = `#!/usr/bin/env bash
case " $* " in
  *" headscale preauthkeys create "*) echo world ;;
  *" headscale nodes list-routes "*) echo "[{\"subnet_routes\": [\"$CELL_INGRESS_IP/32\"]}]" ;;
  *) exec "$WORLD_KUBECTL" "$@" ;;
esac
`

// warn says what went wrong around the cell, unless the world is ending.
func warn(ctx context.Context, what string, args ...any) {
	if ctx.Err() == nil {
		slog.Warn(what, args...)
	}
}

// keepLog writes what a container said to the world's logs.
func (w *World) keepLog(ctx context.Context, container, name string) {
	out, _ := exec.CommandContext(ctx, "docker", "logs", container).CombinedOutput()
	_ = os.WriteFile(filepath.Join(w.dir, "logs", name+".log"), out, 0o600)
}

// startTime is how long a pod takes to come up: an app a moment, so that a
// person sees it happen, everything else none.
func (w *World) startTime(ns string) time.Duration {
	if strings.HasPrefix(ns, "app-") {
		return time.Second
	}
	return 0
}
