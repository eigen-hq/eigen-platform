package controller

import (
	"archive/tar"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/health"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/room"
)

// Builder fetches and builds sources in Jobs of the build namespace
// (E-188): images it runs, and the registry it reads sources from.
type Builder struct {
	// BuildKit also clones repositories: it carries git.
	BuildKit string
	// Railpack plans builds of apps without a Dockerfile; its image is
	// also BuildKit's frontend for them.
	Railpack string
	// Source is the platform image: /source moves sources and images.
	Source string
	// Scanner (OSV-Scanner) lists the packages of a source or an image for
	// the malware check (E-463).
	Scanner string
	// Trivy makes an image's SBOM and scans it for known vulnerabilities
	// (E-606).
	Trivy    string
	Registry *oci.Registry
}

const (
	buildNamespace = "cell-build"
	// registrySecret holds the builder's registry password in the build
	// namespace.
	registrySecret = "registry-builder"
	// appRegistry is where nodes pull built images (the k3s mirror).
	appRegistry = cell.AppRegistry
	// builtPort is where an app built without a Dockerfile listens: the
	// build sets PORT to it.
	builtPort = 8080
	// maxDetectText is the largest file detection reads; a larger one
	// fails the deploy rather than be read in part.
	maxDetectText = 1 << 20
	// maxPackerInput is the most a packer task quotes: its brief and the
	// file it works on.
	maxPackerInput = 256 << 10
	// maxPackerText is the largest Compose file of a fetched source: the
	// packer reads it only in its task, with room left for the brief.
	maxPackerText = maxPackerInput - 4<<10
)

// The files detection looks for in the app's folder, by priority.
var (
	composeFiles = []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}
	// languageFiles mark an app Railpack builds, as its providers detect
	// them (Railpack's docs, v0.45); a .csproj too.
	languageFiles = []string{"package.json", "package.json5", "requirements.txt", "pyproject.toml", "Pipfile", "go.mod", "go.work",
		"Gemfile", "composer.json", "index.php", "pom.xml", "gradlew", "Cargo.toml", "mix.exs", "deno.json", "deno.jsonc", "gleam.toml",
		"CMakeLists.txt", "meson.build", "build.zig", "main.go", "main.py", "app.py", "server.py", "Staticfile", "index.html"}
	expose = regexp.MustCompile(`(?im)^\s*EXPOSE\s+(\d+)`)
	from   = regexp.MustCompile(`(?im)^\s*FROM\s`)
)

// manifestFile is an App manifest in a repository: deployed as it is.
const manifestFile = "cell.yaml"

// detect says what a folder holds by the names of its files: an App
// manifest, a Compose file, a Dockerfile, or an app Railpack knows, in
// that order; "unknown" for none of them.
func detect(files map[string]string) (kind, file string) {
	if has(files, manifestFile) {
		return "manifest", manifestFile
	}
	for _, f := range composeFiles {
		if has(files, f) {
			return "compose", f
		}
	}
	return detectBuild(files)
}

// detectBuild says what the platform builds of a folder: its Dockerfile,
// or an app Railpack knows.
func detectBuild(files map[string]string) (kind, file string) {
	if has(files, "Dockerfile") {
		return "dockerfile", "Dockerfile"
	}
	for _, f := range languageFiles {
		if has(files, f) {
			return "language", f
		}
	}
	for _, f := range slices.Sorted(maps.Keys(files)) {
		if strings.HasSuffix(f, ".csproj") {
			return "language", f
		}
	}
	return "unknown", ""
}

func has(files map[string]string, name string) bool { _, ok := files[name]; return ok }

// readsText is whether detection needs the text of a file.
func readsText(name string) bool {
	return name == manifestFile || name == "Dockerfile" || strings.Contains(name, "compose.y")
}

// sourceFiles lists the files of folder dir in a source artifact, with the
// text of those want names (at most maxDetectText each). A wanted name
// that is a link reads as the file it leads to in the tree, and a folder
// that is a link lists as the folder it leads to.
func sourceFiles(ctx context.Context, reg *oci.Registry, artifact, dir string, want func(string) bool) (map[string]string, error) {
	dir = path.Clean("/" + dir)
	files, linked, links, err := listDir(ctx, reg, artifact, dir, want)
	if err != nil {
		return nil, err
	}
	// The fetch kept only links that end inside the tree (internal/program/source).
	if at, err := oci.Resolve(links, dir); err != nil {
		return nil, err
	} else if at != dir {
		if files, linked, _, err = listDir(ctx, reg, artifact, at, want); err != nil {
			return nil, err
		}
	}
	if len(linked) == 0 {
		return files, nil
	}
	real := map[string][]string{}
	for base, name := range linked {
		p, err := oci.Resolve(links, name)
		if err != nil {
			return nil, err
		}
		real[p] = append(real[p], base)
	}
	found := map[string]bool{}
	err = reg.Walk(ctx, artifact, func(name string, h *tar.Header, r io.Reader) error {
		bases := real[name]
		if bases == nil || h.Typeflag != tar.TypeReg {
			return nil
		}
		found[name] = true
		text, err := readText(name, r)
		for _, b := range bases {
			files[b] = text
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	for p, bases := range real {
		if !found[p] {
			return nil, fmt.Errorf("%w: %s leads to %s, which is no file", oci.ErrPermanent, linked[bases[0]][1:], p[1:])
		}
	}
	return files, nil
}

// listDir is one pass of sourceFiles over the artifact: the files of
// folder dir, the wanted ones of them that are links, and every link of
// the tree.
func listDir(ctx context.Context, reg *oci.Registry, artifact, dir string, want func(string) bool) (files, linked, links map[string]string, err error) {
	files, linked, links = map[string]string{}, map[string]string{}, map[string]string{}
	err = reg.Walk(ctx, artifact, func(name string, h *tar.Header, r io.Reader) error {
		if h.Typeflag == tar.TypeSymlink {
			links[name] = h.Linkname
		}
		if path.Dir(name) != dir || (h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeSymlink) {
			return nil
		}
		base := path.Base(name)
		files[base] = ""
		switch {
		case !want(base):
		case h.Typeflag == tar.TypeSymlink:
			linked[base] = name
		default:
			var err error
			files[base], err = readText(name, r)
			return err
		}
		return nil
	})
	return files, linked, links, err
}

// readText reads a file detection needs in full, or fails for one past
// maxDetectText.
func readText(name string, r io.Reader) (string, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxDetectText+1))
	if err != nil {
		return "", err
	}
	if len(b) > maxDetectText {
		return "", fmt.Errorf("%w: %s is larger than %d MiB", oci.ErrPermanent, name[1:], maxDetectText>>20)
	}
	return string(b), nil
}

// proposedName proposes an app name from where the source came from.
func proposedName(in cellv1.DeployInput) string {
	if in.Path != "" {
		return path.Base(in.Path)
	}
	if in.Kind == "upload" {
		name, _, _ := strings.Cut(path.Base(in.File), ".")
		return cmp.Or(name, "app")
	}
	return strings.TrimSuffix(path.Base(strings.TrimSuffix(in.URL, "/")), ".git")
}

// servicesText names a Compose file's services.
func servicesText(s []string) string {
	if len(s) == 1 {
		return "one service (" + s[0] + ")"
	}
	return fmt.Sprintf("%d services (%s)", len(s), strings.Join(s, ", "))
}

func fetchJobName(d *cellv1.Deploy) string { return d.Name + "-fetch" }
func buildJobName(d *cellv1.Deploy) string { return d.Name + "-build" }

// job is a Job of the build namespace, of deploy if that is not "": in the
// sandbox (E-490), as it works on what strangers wrote, with no account
// token, no service links, non-root, and a work folder its containers
// share.
func (b *Builder) job(deploy, name string, deadline int64, init []corev1.Container, main corev1.Container) *batchv1.Job {
	l := map[string]string{"app.kubernetes.io/name": "cell-build-job"}
	if deploy != "" {
		l[cellv1.LabelDeploy] = deploy
	}
	work := []corev1.VolumeMount{{Name: "work", MountPath: "/work"}}
	restricted := &corev1.SecurityContext{
		AllowPrivilegeEscalation: ptr(false),
		Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
		SeccompProfile:           &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
	}
	containers := append(init, main)
	for i := range containers {
		c := &containers[i]
		c.VolumeMounts = append(work, c.VolumeMounts...)
		c.TerminationMessagePolicy = corev1.TerminationMessageFallbackToLogsOnError
		if c.SecurityContext == nil {
			c.SecurityContext = restricted
		}
		// Every container has a limit, so the pod has one (E-613): the
		// kernel cannot stop a sandbox that runs short, so a pod without a
		// limit fills the machine and something else is killed.
		if _, ok := c.Resources.Limits[corev1.ResourceMemory]; !ok {
			c.Resources = memory(helperAsks, helperTakes)
		}
	}
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: buildNamespace, Labels: l},
		Spec: batchv1.JobSpec{
			BackoffLimit: ptr(int32(0)),
			// One that made room did not fail (E-1245).
			PodFailurePolicy:        &batchv1.PodFailurePolicy{Rules: []batchv1.PodFailurePolicyRule{madeRoom}},
			ActiveDeadlineSeconds:   ptr(deadline),
			TTLSecondsAfterFinished: ptr(int32(3600)),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: l},
				Spec: corev1.PodSpec{
					RuntimeClassName:             ptr(cell.Sandbox),
					PriorityClassName:            cell.PriorityBackground,
					RestartPolicy:                corev1.RestartPolicyNever,
					AutomountServiceAccountToken: ptr(false),
					EnableServiceLinks:           ptr(false),
					// The platform image runs on the first machine only (E-61).
					NodeSelector: map[string]string{"node-role.kubernetes.io/control-plane": "true"},
					SecurityContext: &corev1.PodSecurityContext{
						RunAsNonRoot: ptr(true), RunAsUser: ptr(int64(1000)), RunAsGroup: ptr(int64(1000)),
					},
					InitContainers: containers[:len(containers)-1],
					Containers:     containers[len(containers)-1:],
					Volumes: []corev1.Volume{
						{Name: "work", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: ptr(resource.MustParse("4Gi"))}}},
						{Name: "buildkit", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: ptr(resource.MustParse("8Gi"))}}},
					},
				},
			},
		},
	}
}

// What a Job's container without a size of its own asks for and may take:
// the copies, the clone and the build's client use up to 126 MiB (the test
// cell, 2026-12-21).
const (
	helperAsks  = 128 << 20
	helperTakes = 512 << 20
)

// What BuildKit takes at least while it builds an app, and what it may take: as
// much as really lies idle when it begins, so that nothing else has to go for
// it, and in any case enough for a website (E-1259).
const (
	buildTakes = 512 << 20
	buildLeast = 1 << 30
	buildMost  = 4 << 30
)

// buildPatience is how long a build that ran out of memory waits for more. What
// passes, a backup or another build, is over by then; the rest of the machine
// is taken for good.
const buildPatience = time.Hour

// sandboxOverhead is what the sandbox takes beside a pod's containers, as the
// cell adds it to each (deploy/base/sandbox.yaml).
const sandboxOverhead = 32 << 20

// memory asks for asks bytes and lets the container take takes at most.
func memory(asks, takes int64) corev1.ResourceRequirements {
	return corev1.ResourceRequirements{
		Requests: corev1.ResourceList{corev1.ResourceMemory: *resource.NewQuantity(asks, resource.BinarySI)},
		Limits:   corev1.ResourceList{corev1.ResourceMemory: *resource.NewQuantity(takes, resource.BinarySI)},
	}
}

// source runs /source with the builder's registry password.
func (b *Builder) source(name string, args ...string) corev1.Container {
	return corev1.Container{
		Name: name, Image: b.Source, Command: append([]string{"/source"}, args...),
		Env: []corev1.EnvVar{{Name: "REGISTRY_PASSWORD", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: registrySecret}, Key: "password"}}}},
	}
}

// fetchJob brings the deploy's source into the registry as the canonical
// source artifact: a repository's commit or the upload's files.
func (b *Builder) fetchJob(d *cellv1.Deploy) *batchv1.Job {
	in := d.Spec.Input
	var get corev1.Container
	if in.Kind == "git" {
		get = b.clone(d)
	} else {
		get = b.source("unpack", "pull", in.Source, "/work/src")
	}
	j := b.job(d.Name, fetchJobName(d), 900, []corev1.Container{get, b.scanSource()}, b.pack(d))
	// It alone may reach the cell's ingress, for a repository in an app of
	// the cell (deploy/base/build.yaml): a build runs the source's code.
	j.Spec.Template.Labels[fetchLabel] = "true"
	return j
}

// fetchLabel marks the pods of fetch Jobs.
const fetchLabel = "cell.internal/fetch"

func (b *Builder) pack(d *cellv1.Deploy) corev1.Container {
	return b.source("pack", "pack", "/work/src", "sources/"+d.Name+":"+d.Name, d.Spec.Input.Path)
}

// daemonPort is where a build's BuildKit answers its Job.
const daemonPort = 1234

// daemons is the headless Service whose names lead a build's Job to its
// BuildKit (deploy/base/build.yaml).
const daemons = "cell-build-daemons"

// The label of each build's BuildKit.
const buildDaemonLabel, buildDaemonApp = "app.kubernetes.io/name", "cell-build-daemon"

func buildDaemonName(d *cellv1.Deploy) string { return d.Name + "-buildkitd" }

// daemonHost is the name a build's BuildKit has under daemons: a DNS
// label, whatever the deploy's name.
func daemonHost(d *cellv1.Deploy) string {
	return fmt.Sprintf("b-%x", sha256.Sum256([]byte(d.Name)))[:14]
}

// buildDaemon is the BuildKit of one build, in a pod of its own (E-500).
// It runs the steps the source names and reaches the internet for them,
// never the cell's registry: anyone there reads the images of apps/, which
// hold the company's code, so no build bases an image on another app's.
// Its Job, which alone reaches the registry, runs nothing of the source:
// it sends the source over the connection and takes the image back. most is the
// memory it may take.
func (b *Builder) buildDaemon(d *cellv1.Deploy, most int64) *corev1.Pod {
	l := map[string]string{buildDaemonLabel: buildDaemonApp, cellv1.LabelDeploy: d.Name}
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: buildDaemonName(d), Namespace: buildNamespace, Labels: l},
		Spec: corev1.PodSpec{
			Hostname: daemonHost(d), Subdomain: daemons,
			RuntimeClassName: ptr(cell.Sandbox),
			// Builds wait for room and go first when a machine runs short
			// (E-601): two at once filled the test cell on 2026-12-16.
			PriorityClassName:            cell.PriorityBackground,
			RestartPolicy:                corev1.RestartPolicyNever,
			ActiveDeadlineSeconds:        ptr(int64(buildDeadline + 300)),
			AutomountServiceAccountToken: ptr(false),
			EnableServiceLinks:           ptr(false),
			// Built on the machine the platform's own builds run on (E-61).
			NodeSelector: map[string]string{"node-role.kubernetes.io/control-plane": "true"},
			SecurityContext: &corev1.PodSecurityContext{
				RunAsNonRoot: ptr(true), RunAsUser: ptr(int64(1000)), RunAsGroup: ptr(int64(1000)),
			},
			Containers: []corev1.Container{{
				Name: "buildkit", Image: b.BuildKit, Command: []string{"rootlesskit", "buildkitd"},
				Args:         []string{"--addr", fmt.Sprintf("tcp://0.0.0.0:%d", daemonPort), "--oci-worker-no-process-sandbox"},
				Ports:        []corev1.ContainerPort{{Name: "buildkit", ContainerPort: daemonPort}},
				VolumeMounts: []corev1.VolumeMount{{Name: "buildkit", MountPath: "/home/user/.local/share/buildkit"}},
				// Rootless BuildKit makes its own namespaces, inside the
				// sandbox's kernel (E-490): newuidmap needs its setuid bit,
				// and gVisor applies a container's seccomp profile to the
				// calls inside, where the default one refuses namespaces. So
				// this container alone names none; what reaches the machine
				// is gVisor's own short list.
				SecurityContext: &corev1.SecurityContext{},
				// It asks for little, so it finds a place on a server whose
				// memory is all promised and not all used; buildRoom sees
				// that what it takes is really there (E-1249).
				Resources:                memory(helperAsks, most),
				TerminationMessagePolicy: corev1.TerminationMessageFallbackToLogsOnError,
			}},
			Volumes: []corev1.Volume{{Name: "buildkit", VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: ptr(resource.MustParse("8Gi"))}}}},
		},
	}
}

// buildDeadline is how long a build may take, in seconds.
const buildDeadline = 1800

// noAnswer is what a build says whose BuildKit did not come up: no fault of
// the source.
const noAnswer = "the build's BuildKit did not answer within 3 minutes"

// buildClient waits for the build's BuildKit to answer, then has it build:
// buildctl sends the folders it names and writes the image it gets back.
// With PLATFORMS set it first builds one image for each of them; a source
// that needs to run code of another machine's kind fails there, since the
// cell emulates none, and is built for the building machine alone (E-572).
const buildClient = `addr=$1; shift; i=0
until buildctl --addr "$addr" debug workers >/dev/null 2>&1; do
  i=$((i+1)); [ "$i" -lt 180 ] || { echo "` + noAnswer + `" >&2; exit 1; }
  sleep 1
done
if [ -n "$PLATFORMS" ]; then
  buildctl --addr "$addr" "$@" --opt platform="$PLATFORMS" && exit 0
  echo "it does not build for $PLATFORMS: building for this machine alone" >&2
  rm -rf /work/out
fi
exec buildctl --addr "$addr" "$@"`

// buildJob builds the source's folder into an image of the started app:
// the source comes in, the build's BuildKit builds it without any
// credential (buildDaemon), and the image goes to the registry under a tag
// of this deploy. platforms are the cell's machines' kinds, as os/arch: with
// more than one, a Dockerfile is built for each of them, so the app runs on
// every machine (E-572).
func (b *Builder) buildJob(d *cellv1.Deploy, platforms []string) *batchv1.Job {
	// The folder of what detection found: the app's, or one below it.
	dir := path.Join("/work/src", path.Dir(d.Status.Detected.Path))
	init := []corev1.Container{b.source("pull", "pull", d.Status.Source.Artifact, "/work/src")}
	args := []string{"build", "--progress", "plain", "--local", "context=" + dir, "--output", "type=oci,dest=/work/out,tar=false"}
	if d.Status.Detected.Kind == "language" {
		init = append(init, corev1.Container{
			Name: "plan", Image: b.Railpack, Command: []string{"/railpack"},
			Args: []string{"prepare", dir, "--plan-out", "/work/plan/railpack-plan.json", "--info-out", "/work/plan/info.json", "--error-missing-start"},
			Env:  []corev1.EnvVar{{Name: "HOME", Value: "/work"}},
		})
		args = append(args, "--frontend", "gateway.v0", "--opt", "source="+b.Railpack, "--local", "dockerfile=/work/plan")
	} else {
		args = append(args, "--frontend", "dockerfile.v0", "--local", "dockerfile="+dir)
	}
	addr := fmt.Sprintf("tcp://%s.%s.%s.svc.cluster.local:%d", daemonHost(d), daemons, buildNamespace, daemonPort)
	build := corev1.Container{Name: "build", Image: b.BuildKit, Command: []string{"sh", "-c", buildClient, "build", addr}, Args: args}
	// Railpack's plans run their steps in the image, which another
	// machine's kind cannot without emulation.
	if len(platforms) > 1 && d.Status.Detected.Kind != "language" {
		build.Env = []corev1.EnvVar{{Name: "PLATFORMS", Value: strings.Join(platforms, ",")}}
	}
	init = append(init, build)
	push := b.source("push", "push", "/work/out", "apps/"+d.Spec.Start.Name+":"+d.Name)
	return b.job(d.Name, buildJobName(d), buildDeadline, init, push)
}

// runJob runs job for d once and reports how it ended, as jobResult does.
func (r *DeployReconciler) runJob(ctx context.Context, d *cellv1.Deploy, job *batchv1.Job) (done bool, message string, err error) {
	var have batchv1.Job
	err = r.Get(ctx, client.ObjectKeyFromObject(job), &have)
	if apierrors.IsNotFound(err) {
		// Blocking the deploy's deletion would need update on
		// deploys/finalizers where OwnerReferencesPermissionEnforcement runs.
		if err := controllerutil.SetControllerReference(d, job, r.Scheme(), controllerutil.WithBlockOwnerDeletion(false)); err != nil {
			return false, "", err
		}
		if err := r.Create(ctx, job); err != nil && !apierrors.IsAlreadyExists(err) {
			return false, "", err
		}
		d.Status.Job = job.Name
		return false, "", nil
	}
	if err != nil {
		return false, "", err
	}
	if !metav1.IsControlledBy(&have, d) {
		return true, "", fmt.Errorf("job %s belongs to another deploy", job.Name)
	}
	d.Status.Job = job.Name
	pods, err := jobPods(ctx, r, &have)
	if err != nil {
		return false, "", err
	}
	if done, message, err = jobResult(ctx, r, &have); done || err != nil {
		if err != nil && slices.ContainsFunc(pods, stoppedFromOutside) {
			return false, "", r.anew(ctx, d, &have)
		}
		return done, message, err
	}
	if why, _ := unplaced(pods); strings.Contains(why, noMemory) {
		d.Status.NeedsMemory = cell.PodMemory(&pods[0])
		// The time a Job may take runs while it waits, too: it starts anew
		// before that is over, so what waits for room does not fail for it.
		if most := have.Spec.ActiveDeadlineSeconds; most != nil && r.now().Sub(have.CreationTimestamp.Time) > time.Duration(*most)*time.Second/2 {
			return false, "", r.stopJobs(ctx, d)
		}
	}
	return false, "", nil
}

// madeRoom is the rule of a Job whose pod may be stopped for room, or because
// its machine goes: that is no failure of the Job, which goes on with a new
// pod until its time is over (E-1245).
var madeRoom = batchv1.PodFailurePolicyRule{
	Action:          batchv1.PodFailurePolicyActionIgnore,
	OnPodConditions: []batchv1.PodFailurePolicyOnPodConditionsPattern{{Type: corev1.DisruptionTarget, Status: corev1.ConditionTrue}},
}

// stoppedFromOutside is whether p was stopped for room or because its machine
// went, and not by what ran in it. After a power cut containerd knows of a
// container only that it is gone.
func stoppedFromOutside(p corev1.Pod) bool {
	return slices.ContainsFunc(p.Status.Conditions, func(c corev1.PodCondition) bool {
		return c.Type == corev1.DisruptionTarget && c.Status == corev1.ConditionTrue
	}) || slices.ContainsFunc(slices.Concat(p.Status.InitContainerStatuses, p.Status.ContainerStatuses), func(s corev1.ContainerStatus) bool {
		t := s.State.Terminated
		return t != nil && (t.Reason == "Unknown" || t.Reason == "ContainerStatusUnknown")
	})
}

// maxCutOff is how often one deploy begins a step anew that something outside
// stopped, before it says so.
const maxCutOff = 3

// errCutOff ends a deploy whose steps were stopped from outside too often.
var errCutOff = errors.New("it was stopped from outside again and again")

// anew takes back job, which something outside stopped, so the next pass
// begins its step again once there is room.
func (r *DeployReconciler) anew(ctx context.Context, d *cellv1.Deploy, job *batchv1.Job) error {
	// Asked past the cache: one that is gone was counted already.
	if err := r.Reader.Get(ctx, client.ObjectKeyFromObject(job), &batchv1.Job{}); err != nil {
		return client.IgnoreNotFound(err)
	}
	if err := r.stopJobs(ctx, d); err != nil {
		return err
	}
	if d.Status.CutOff >= maxCutOff {
		return errCutOff
	}
	d.Status.CutOff++
	return nil
}

// noMemory is the scheduler's word for too little memory.
const noMemory = "Insufficient memory"

// waits says in d's summary that the step at work waits for memory (E-912),
// and has the deploy looked at again while a Job of it runs: no event tells
// that no machine took its pod.
func (r *DeployReconciler) waits(d *cellv1.Deploy, res ctrl.Result) ctrl.Result {
	need := d.Status.NeedsMemory
	if need > 0 {
		d.Status.Summary = "It waits for memory: this step needs " + health.Size(float64(need)) + " for a while on the first machine, which has less than that free. It goes on by itself as soon as there is room; pausing an app nobody needs right now makes some."
	}
	if s := d.Status.Stage; (need > 0 || s == cellv1.DeployReading || s == cellv1.DeployBuild) && res.RequeueAfter == 0 {
		res.RequeueAfter = 20 * time.Second
	}
	return res
}

// fetch reads a repository or an upload: a Job brings it into the
// registry, then rules alone say what it holds.
func (r *DeployReconciler) fetch(ctx context.Context, d *cellv1.Deploy) (ctrl.Result, error) {
	in := d.Spec.Input
	if r.Builder == nil {
		return r.fail(d, "This cell has no builder: deploy an image instead.")
	}
	if in.Kind == "upload" && !strings.HasPrefix(in.Source, "sources/"+cmp.Or(in.From, d.Name)+"@") {
		return r.fail(d, "The upload "+in.Source+" is not this deploy's.")
	}
	if d.Status.Source == nil {
		done, msg, err := r.runJob(ctx, d, r.Builder.fetchJob(d))
		switch {
		case err != nil && done:
			if in.Kind == "upload" {
				return r.fail(d, "The upload does not unpack: "+lastLines(msg, 6))
			}
			return r.fail(d, fetchFailed(msg))
		case err != nil:
			return ctrl.Result{}, err
		case !done:
			r.to(d, cellv1.DeployReading, "Fetching "+cmp.Or(in.URL, in.File)+".")
			return ctrl.Result{}, nil
		}
		var src cellv1.DeploySource
		if err := json.Unmarshal([]byte(msg), &src); err != nil || src.Artifact == "" {
			return r.fail(d, "The fetch reported "+firstLine(msg))
		}
		d.Status.Source = &src
	}
	// Whether a copy's changes fit the project's version comes before
	// anything of it is looked at (E-497).
	if d.Spec.Adapts != nil && d.Status.Fit == nil {
		if err := r.readFit(ctx, d); err != nil {
			r.to(d, cellv1.DeployReading, "Reading again how the changes fit: "+err.Error())
			return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
		}
		if why := misfit(d); why != "" {
			return r.fail(d, why)
		}
	}
	// What it brings along, before anything of it is built (E-463).
	if d.Status.Malware == nil {
		if _, err := r.checkPackages(ctx, d, 0, nil); err != nil {
			r.to(d, cellv1.DeployReading, "Checking the packages again: "+err.Error())
			return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
		}
	}
	files, err := sourceFiles(ctx, r.Builder.Registry, d.Status.Source.Artifact, in.Path, readsText)
	if err != nil {
		if errors.Is(err, oci.ErrPermanent) {
			return r.fail(d, "The source does not read: "+err.Error())
		}
		r.to(d, cellv1.DeployReading, "Reading the source again: "+err.Error())
		return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
	}
	scan, err := scanSource(func(fn func(string, *tar.Header, io.Reader) error) error {
		return r.Builder.Registry.Walk(ctx, d.Status.Source.Artifact, fn)
	}, in.Path)
	if err != nil {
		if errors.Is(err, oci.ErrPermanent) {
			return r.fail(d, "The source does not read: "+err.Error())
		}
		r.to(d, cellv1.DeployReading, "Reading the source again: "+err.Error())
		return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
	}
	kind, file := detect(files)
	dir := in.Path
	switch {
	// A changed copy runs what the cell builds of it: the published images
	// its Compose file names lack the changes.
	case d.Spec.Adapts != nil && kind == "compose":
		if k, f := detectBuild(files); k != "unknown" {
			kind, file = k, f
		}
	// A Compose file that builds the folder's Dockerfile: the platform
	// builds it, and the packer reads the Compose file from the scan.
	case kind == "compose" && has(files, "Dockerfile") && slices.ContainsFunc(scan.Services, func(s cellv1.ScanService) bool {
		return s.File == file && s.Build == "."
	}):
		kind, file = "dockerfile", "Dockerfile"
	// A Compose file of only what the cell gives (a database to develop
	// with): the app is the folder's build.
	case kind == "compose" && !slices.ContainsFunc(scan.Services, func(s cellv1.ScanService) bool {
		return s.File == file && (s.Build != "" || !provided(s.Image))
	}):
		if k, f := detectBuild(files); k != "unknown" {
			kind, file = k, f
		}
	// Nothing in the folder: the shallowest Compose file below it, else
	// the shallowest Dockerfile, built in its own folder.
	case kind == "unknown":
		for _, want := range []string{"compose", "dockerfile"} {
			i := slices.IndexFunc(scan.Files, func(f cellv1.ScanFile) bool {
				return f.Kind == want && (slices.Contains(composeFiles, path.Base(f.Path)) || path.Base(f.Path) == "Dockerfile")
			})
			if i < 0 {
				continue
			}
			p := path.Join(in.Path, scan.Files[i].Path)
			dir, file, kind = path.Dir(p), path.Base(p), want
			if files, err = sourceFiles(ctx, r.Builder.Registry, d.Status.Source.Artifact, dir, readsText); err != nil {
				if errors.Is(err, oci.ErrPermanent) {
					return r.fail(d, "The source does not read: "+err.Error())
				}
				r.to(d, cellv1.DeployReading, "Reading the source again: "+err.Error())
				return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
			}
			break
		}
	}
	det := &cellv1.DeployDetected{Kind: kind, Path: path.Join(dir, file), Scan: scan}
	where := cmp.Or(in.Path, "the top folder")
	var spec *cellv1.AppSpec
	name, summary := proposedName(in), ""
	switch kind {
	case "manifest":
		s, metaName, err := parseManifest(files[file])
		if err != nil {
			return r.fail(d, unreadFile(det.Path, err))
		}
		if why, res := r.pin(ctx, d, metaName, s); why != "" || !res.IsZero() {
			return res, nil
		}
		spec, name, det.Port = s, metaName, s.Access.Port
		summary = fmt.Sprintf("An App manifest (%s) for %s, version %s.", det.Path, cmp.Or(s.Title, metaName), s.Version)
	case "compose":
		services, project, err := composeServices(files[file])
		if err != nil {
			return r.fail(d, unreadFile(det.Path, err))
		}
		if len(files[file]) > maxPackerText {
			return r.fail(d, fmt.Sprintf("%s is larger than %d KB, more than the packer reads: deploy its app with a %s instead.", det.Path, maxPackerText>>10, manifestFile))
		}
		det.Services = services
		if strings.Contains(files[file], "name:") {
			name = project
		}
		summary = fmt.Sprintf("A Compose file (%s) with %s: the packer turns it into an app once you start it.", det.Path, servicesText(services))
	case "dockerfile":
		// The last stage is the image that runs.
		last := files[file]
		if l := from.FindAllStringIndex(last, -1); len(l) > 0 {
			last = last[l[len(l)-1][0]:]
		}
		if m := expose.FindStringSubmatch(last); m != nil {
			p, _ := strconv.ParseInt(m[1], 10, 32)
			det.Port = int32(p)
		}
		summary = "A Dockerfile: the platform builds the image once you start it."
		if det.Port == 0 {
			summary += " It exposes no port: say which one the app listens on."
		}
	case "language":
		det.Port = builtPort
		summary = fmt.Sprintf("An app with %s and no Dockerfile: the platform builds it with Railpack once you start it, listening on PORT %d.", file, builtPort)
	default:
		// What rules cannot place the packer reads once it starts (E-316).
		summary = "Found no " + manifestFile + ", Compose file, Dockerfile or app the builder knows in " + where + " or below it: the agent reads the source once you start it."
	}
	if spec != nil {
		raw, err := json.Marshal(spec)
		if err != nil {
			return ctrl.Result{}, err
		}
		d.Status.Manifest, d.Status.Image = &apiextensionsv1.JSON{Raw: raw}, imageOf(spec)
	}
	if c := d.Status.Source.Commit; c != "" {
		summary = "Commit " + c[:min(12, len(c))] + ". " + summary
	}
	d.Status.Name, d.Status.Detected = appNameFrom(name), det
	r.to(d, cellv1.DeployUnderstood, summary)
	return ctrl.Result{}, nil
}

// builds is whether d's app is built from its source.
func builds(d *cellv1.Deploy) bool {
	return d.Status.Detected != nil && (d.Status.Detected.Kind == "dockerfile" || d.Status.Detected.Kind == "language")
}

// detectedText reads again the file detection found in the fetched
// source; the input's text for a deploy of a file.
func (r *DeployReconciler) detectedText(ctx context.Context, d *cellv1.Deploy) (string, error) {
	if d.Status.Source == nil {
		return d.Spec.Input.Text, nil
	}
	if r.Builder == nil {
		return "", errors.New("this cell has no builder")
	}
	p := d.Status.Detected.Path
	files, err := sourceFiles(ctx, r.Builder.Registry, d.Status.Source.Artifact, path.Dir(p), func(n string) bool { return n == path.Base(p) })
	return files[path.Base(p)], err
}

// unbuilt goes on after a build that failed with msg.
func (r *DeployReconciler) unbuilt(ctx context.Context, d *cellv1.Deploy, msg string) (ctrl.Result, error) {
	if d.Spec.Adapts != nil {
		// A published image would lack the changes (E-497).
		return r.buildMisfit(d, msg)
	}
	// The packer looks for a published image of the app (E-316).
	if ok, err := r.agentRuns(ctx); err != nil || !ok {
		if err != nil {
			return ctrl.Result{}, err
		}
		return r.fail(d, "The build failed: "+lastLines(msg, 12))
	}
	brief, err := packerBrief(d, fmt.Sprintf("its source, which the platform could not build from %s:\n\n%s\n\nFind a published image of the app (its README, its registry) and write the manifest with it, or answer why it cannot run", d.Status.Detected.Path, lastLines(msg, 12)))
	if err != nil {
		return ctrl.Result{}, err
	}
	if err := r.openPacker(ctx, d, brief, ""); err != nil {
		return ctrl.Result{}, err
	}
	r.to(d, cellv1.DeployBuild, "The build failed: the packer looks for a published image of the app.")
	return ctrl.Result{RequeueAfter: packerWait}, nil
}

// outOfMemory is whether a container of p ended at its memory limit.
func outOfMemory(p corev1.Pod) bool {
	return slices.ContainsFunc(p.Status.ContainerStatuses, func(s corev1.ContainerStatus) bool {
		return s.State.Terminated != nil && s.State.Terminated.Reason == "OOMKilled"
	})
}

// ranOut is what a build says that ran out of memory without being ended for
// it: Node, Java and .NET take only a part of what a machine has and give up
// at that, and Linux tells 137 of a program that was killed.
var ranOut = regexp.MustCompile(`(?i)heap out of memory|OutOfMemory(Error|Exception)|cannot allocate memory|exit code: 137\b`)

// build builds the started app's image and records its install: the
// image by digest from the cell's registry, on the machines it was
// built for.
func (r *DeployReconciler) build(ctx context.Context, d *cellv1.Deploy) (ctrl.Result, error) {
	if r.Builder == nil {
		return r.fail(d, "This cell has no builder.")
	}
	// The build's BuildKit, unless its Job ended already.
	daemon := r.Builder.buildDaemon(d, buildLeast)
	var job batchv1.Job
	err := r.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: buildJobName(d)}, &job)
	if client.IgnoreNotFound(err) != nil {
		return ctrl.Result{}, err
	}
	began := err == nil
	is := func(t batchv1.JobConditionType) bool {
		return slices.ContainsFunc(job.Status.Conditions, func(c batchv1.JobCondition) bool { return c.Type == t && c.Status == corev1.ConditionTrue })
	}
	ended := is(batchv1.JobComplete) || is(batchv1.JobFailed)
	platforms, err := cell.MachinePlatforms(ctx, r.Reader)
	if err != nil {
		return ctrl.Result{}, err
	}
	work := r.Builder.buildJob(d, platforms)
	// Both parts run at once, each in a sandbox, so nothing starts before
	// there is room for both: the first would hold its memory and wait for
	// the second, which waits for that memory (E-1240).
	beside := cell.PodMemory(&corev1.Pod{Spec: work.Spec.Template.Spec}) + 2*sandboxOverhead
	needs := max(buildTakes, d.Status.BuildMemory) + beside
	building := func() { r.to(d, cellv1.DeployBuild, "The platform builds the image of "+d.Spec.Start.Name+".") }
	var runs corev1.Pod
	err = r.Get(ctx, client.ObjectKeyFromObject(daemon), &runs)
	if client.IgnoreNotFound(err) != nil {
		return ctrl.Result{}, err
	}
	gone := err != nil
	// more has the build begin again once there is twice the memory: there was
	// no more at the time, and it would run into the same end. That is noted
	// before its parts go.
	more := func() (ctrl.Result, error) {
		building()
		if had := buildMay(&runs); d.Status.BuildMemory <= had {
			d.Status.BuildMemory = min(2*had, buildMost)
			return ctrl.Result{RequeueAfter: time.Second}, nil
		}
		return ctrl.Result{RequeueAfter: 5 * time.Second}, r.stopJobs(ctx, d)
	}
	ranShort := func() string {
		return "The build ran out of memory: it may take " + health.Size(float64(buildMay(&runs))) + "."
	}
	switch {
	case began && !ended && outOfMemory(runs):
		// Its Job does not notice: nobody closes the connection of a sandbox
		// that was killed.
		if buildMay(&runs) < buildMost {
			return more()
		}
		res, err := r.unbuilt(ctx, d, ranShort())
		if err != nil {
			return res, err
		}
		return res, r.stopJobs(ctx, d)
	case began && !is(batchv1.JobComplete) && (gone || runs.DeletionTimestamp != nil || stoppedFromOutside(runs) || !ended && !buildsNow(&runs)):
		// Its BuildKit made room for an app, or went with the machine's
		// power: what its Job says of that is no failure of the source. Next
		// time all it may take has to be there.
		building()
		if !gone {
			d.Status.BuildMemory = max(d.Status.BuildMemory, buildMay(&runs))
		}
		return ctrl.Result{RequeueAfter: 5 * time.Second}, r.anew(ctx, d, &job)
	case !began && runs.DeletionTimestamp != nil:
		// The one before still ends, under the same name.
		building()
		return ctrl.Result{RequeueAfter: 5 * time.Second}, nil
	case gone:
		if !ended {
			if d.Status.BuildWaits == nil {
				d.Status.BuildWaits = ptr(metav1.NewTime(r.now()))
			}
			waited := r.now().Sub(d.Status.BuildWaits.Time)
			if busy, err := r.backupRuns(ctx); err != nil {
				return ctrl.Result{}, err
			} else if busy && waited < turnFor {
				r.to(d, cellv1.DeployBuild, "Waiting for a running backup to finish.")
				return ctrl.Result{}, nil
			}
			free, other, ok, err := r.buildRoom(ctx, d, beside)
			switch {
			case err != nil:
				return ctrl.Result{}, err
			case ok && free < needs && other != "":
				r.to(d, cellv1.DeployBuild, "Waiting for the build of "+other+" to finish.")
				return ctrl.Result{}, nil
			case ok && free < needs && d.Status.BuildMemory > 0 && waited > buildPatience:
				return r.unbuilt(ctx, d, "The build needs "+health.Size(float64(needs))+" of memory, and the first machine has less free. Pause an app and deploy it again.")
			case ok && free < needs:
				building()
				d.Status.NeedsMemory = needs
				return ctrl.Result{}, nil
			}
			d.Status.BuildWaits = nil
			daemon = r.Builder.buildDaemon(d, min(max(free-beside, buildLeast, d.Status.BuildMemory), buildMost))
			if err := controllerutil.SetControllerReference(d, daemon, r.Scheme(), controllerutil.WithBlockOwnerDeletion(false)); err != nil {
				return ctrl.Result{}, err
			}
			if err := r.Create(ctx, daemon); err != nil && !apierrors.IsAlreadyExists(err) {
				return ctrl.Result{}, err
			}
			runs = *daemon
		}
	}
	// Its Job starts once it has a machine: it would give up on a BuildKit
	// without one (E-912).
	if why, _ := unplaced([]corev1.Pod{runs}); !ended && runs.Spec.NodeName == "" && (why == "" || strings.Contains(why, noMemory)) {
		building()
		if why == "" { // the scheduler has not looked at it yet
			return ctrl.Result{RequeueAfter: 2 * time.Second}, nil
		}
		// Another build would wait for this one meanwhile.
		d.Status.NeedsMemory = needs
		return ctrl.Result{}, r.stopJobs(ctx, d)
	}
	done, msg, err := r.runJob(ctx, d, work)
	if !done && err == nil && d.Status.NeedsMemory > 0 {
		// Something else took the room meanwhile: it gives its own back, and
		// waits for both again.
		building()
		d.Status.NeedsMemory = needs
		return ctrl.Result{}, r.stopJobs(ctx, d)
	}
	switch {
	case err != nil && done && strings.Contains(msg, noAnswer):
		// A new one mostly does (E-1450).
		building()
		if err := r.anew(ctx, d, &job); !errors.Is(err, errCutOff) {
			return ctrl.Result{RequeueAfter: 5 * time.Second}, err
		}
		return r.fail(d, "The part of the platform that builds apps did not start, three times in a row. Your app is not the cause, and nothing is lost. Deploy it again in a while.")
	case err != nil && done:
		if outOfMemory(runs) || ranOut.MatchString(msg) {
			if buildMay(&runs) < buildMost {
				return more()
			}
			msg += "\n" + ranShort()
		}
		res, err := r.unbuilt(ctx, d, msg)
		if err != nil {
			return res, err
		}
		// Last: a failed Job without its BuildKit reads as one that made room.
		return res, client.IgnoreNotFound(r.Delete(ctx, daemon))
	case err != nil:
		return ctrl.Result{}, err
	case !done:
		building()
		return ctrl.Result{}, nil
	}
	// The build's BuildKit has nothing left to do.
	if err := r.Delete(ctx, daemon); client.IgnoreNotFound(err) != nil {
		return ctrl.Result{}, err
	}
	var out struct {
		Digest    string   `json:"digest"`
		Platforms []string `json:"platforms"`
		Ports     []int32  `json:"ports"`
	}
	if err := json.Unmarshal([]byte(msg), &out); err != nil || out.Digest == "" {
		return r.fail(d, "The build reported "+firstLine(msg))
	}
	archs, why, err := cell.Architectures(ctx, r.Reader, out.Platforms)
	if err != nil {
		return ctrl.Result{}, err
	}
	if why != "" {
		return r.fail(d, why)
	}
	version := builtVersion(d, out.Digest)
	img := &cellv1.ImageSource{Repository: appRegistry + "/apps/" + d.Spec.Start.Name, Tag: d.Name}
	port := d.Status.Detected.Port
	if d.Status.Detected.Kind == "language" {
		img.Env = []corev1.EnvVar{{Name: "PORT", Value: strconv.Itoa(builtPort)}}
	} else if len(out.Ports) > 0 && !slices.Contains(out.Ports, port) {
		// The built image's ports win over a guess from the Dockerfile; a
		// port the person gave wins over both when the install is recorded.
		port = out.Ports[0]
	}
	spec := &cellv1.AppSpec{
		Title: cmp.Or(d.Status.Name, d.Spec.Start.Name), Version: version,
		Digests:       map[string]cellv1.Digest{version: cellv1.Digest(out.Digest)},
		Source:        cellv1.Source{Image: img},
		Access:        cellv1.Access{Auth: cellv1.Auth{Mode: "proxy"}, Port: port},
		Architectures: archs,
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return ctrl.Result{}, err
	}
	d.Status.Manifest, d.Status.Image, d.Status.Detected.Platforms = &apiextensionsv1.JSON{Raw: raw}, imageOf(spec), out.Platforms
	// A run again keeps what its app's last deploy put in place and takes
	// the new image: rules alone; the packer only if it fails (E-316).
	if takesImage(d) {
		return r.record(ctx, d, 0, raw)
	}
	if d.Spec.Start.AppUID != "" {
		base, err := r.base(ctx, d)
		if err != nil {
			return ctrl.Result{}, err
		}
		var was cellv1.AppSpec
		if base != nil && json.Unmarshal(base, &was) == nil && was.Source.Image != nil && was.Source.Image.Repository == img.Repository {
			was.Version, was.Digests, was.Architectures, was.Source.Image.Tag = spec.Version, spec.Digests, spec.Architectures, img.Tag
			if raw, err = json.Marshal(was); err != nil {
				return ctrl.Result{}, err
			}
			return r.record(ctx, d, 0, raw)
		}
	}
	// The packer writes the manifest from the build and the scan (E-316);
	// a cell without a model installs what the rules made.
	if ok, err := r.agentRuns(ctx); err != nil || !ok {
		if err != nil {
			return ctrl.Result{}, err
		}
		return r.record(ctx, d, 0, raw)
	}
	brief, err := packerBrief(d, fmt.Sprintf("image %s, which the platform built from %s. The app's own container runs it: start from the manifest below, keep its source.image repository and tag, and add what the app needs to run", d.Status.Image, d.Status.Detected.Path))
	if err != nil {
		return ctrl.Result{}, err
	}
	if err := r.openPacker(ctx, d, brief, string(raw)); err != nil {
		return ctrl.Result{}, err
	}
	r.to(d, cellv1.DeployBuild, "The app is built: the packer works out how to set it up.")
	return ctrl.Result{RequeueAfter: packerWait}, nil
}

// agentRuns is whether the cell has a model provider: without one, no
// packer takes a task.
func (r *DeployReconciler) agentRuns(ctx context.Context) (bool, error) {
	var cm corev1.ConfigMap
	if err := r.Reader.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.ModelsStatus}, &cm); err != nil {
		return false, client.IgnoreNotFound(err)
	}
	var v cell.ModelsView
	if err := json.Unmarshal([]byte(cm.Data[cell.ModelsStatusKey]), &v); err != nil {
		return false, fmt.Errorf("ConfigMap %s: %w", cell.ModelsStatus, err)
	}
	return len(v.Providers) > 0, nil
}

// builtImage pins the app's own image of a packer's manifest to the one
// the build made, as Settle holds its name: the packer names the image,
// the platform holds what it is.
func (r *DeployReconciler) builtImage(ctx context.Context, d *cellv1.Deploy, spec *cellv1.AppSpec) (string, error) {
	img := spec.Source.Image
	repo, tag := appRegistry+"/apps/"+d.Spec.Start.Name, d.Name
	if !builds(d) || img == nil || img.Repository != repo {
		return "", nil
	}
	_, dg, _ := strings.Cut(d.Status.Image, "@")
	if dg == "" {
		return "Manifest " + fmt.Sprint(d.Spec.Revision) + " runs the app's built image, and the build made none.", nil
	}
	spec.Version = cmp.Or(spec.Version, builtVersion(d, dg))
	img.Tag, spec.Digests = tag, map[string]cellv1.Digest{spec.Version: cellv1.Digest(dg)}
	archs, why, err := cell.Architectures(ctx, r.Reader, d.Status.Detected.Platforms)
	spec.Architectures = archs
	return why, err
}

// builtVersion names a built image: its commit, else its digest.
func builtVersion(d *cellv1.Deploy, digest string) string {
	if v := adaptedVersion(d); v != "" {
		return v
	}
	if c := d.Status.Source.Commit; c != "" {
		return c[:min(12, len(c))]
	}
	return "sha256-" + strings.TrimPrefix(digest, "sha256:")[:12]
}

// buildMay is the memory a build's BuildKit may take.
func buildMay(p *corev1.Pod) int64 {
	return p.Spec.Containers[0].Resources.Limits.Memory().Value()
}

// buildsNow tells whether p is the BuildKit of a build that has not ended.
func buildsNow(p *corev1.Pod) bool {
	return p.Labels[buildDaemonLabel] == buildDaemonApp && p.Status.Phase != corev1.PodSucceeded && p.Status.Phase != corev1.PodFailed
}

// backupRuns tells whether a backup of an app runs, which begins when no build
// does either (backup_turn.go): on a small machine the two together leave
// Kubernetes itself without memory (E-1259).
func (r *DeployReconciler) backupRuns(ctx context.Context) (bool, error) {
	var all cellv1.BackupList
	if err := r.List(ctx, &all); err != nil {
		return false, err
	}
	return slices.ContainsFunc(all.Items, func(b cellv1.Backup) bool {
		return b.Status.Phase == cellv1.RunRunning && b.Status.StartedAt != nil && r.now().Sub(b.Status.StartedAt.Time) < turnFor
	}), nil
}

// buildRoom is how much memory a build of d finds on the machine builds run
// on; not ok when none takes pods, which the scheduler says itself. Another
// build counts with all it may take, beside its own Job's beside, and other is
// what it builds: two that began together took what was there for one (E-1259).
func (r *DeployReconciler) buildRoom(ctx context.Context, d *cellv1.Deploy, beside int64) (free int64, other string, ok bool, err error) {
	var nodes corev1.NodeList
	if err := r.Reader.List(ctx, &nodes); err != nil {
		return 0, "", false, err
	}
	first := slices.IndexFunc(nodes.Items, func(n corev1.Node) bool { _, is := n.Labels[serverLabel]; return is })
	var pods corev1.PodList
	if err := r.Reader.List(ctx, &pods); err != nil || first < 0 {
		return 0, "", false, err
	}
	var others int64
	for i := range pods.Items {
		p := &pods.Items[i]
		if p.Namespace != buildNamespace {
			continue
		}
		if p.Spec.NodeName == "" {
			p.Spec.NodeName = nodes.Items[first].Name
		}
		if p.Name != buildDaemonName(d) && buildsNow(p) {
			others += buildMay(p) + beside
			var of cellv1.Deploy
			if err := r.Get(ctx, client.ObjectKey{Name: p.Labels[cellv1.LabelDeploy]}, &of); client.IgnoreNotFound(err) != nil {
				return 0, "", false, err
			}
			other = "another app"
			if of.Spec.Start != nil {
				other = of.Spec.Start.Name
			}
		}
	}
	m, err := room.Read(ctx, r.Reader, machineRoom(nodes.Items, pods.Items))
	if err != nil {
		return 0, "", false, err
	}
	free, ok = m.ForStep(others)
	return free, other, ok, nil
}

// stopJobs ends a cancelled deploy's fetch, build and checks.
func (r *DeployReconciler) stopJobs(ctx context.Context, d *cellv1.Deploy) error {
	var jobs batchv1.JobList
	if err := r.List(ctx, &jobs, client.InNamespace(buildNamespace), client.MatchingLabels{cellv1.LabelDeploy: d.Name}); err != nil {
		return err
	}
	for i := range jobs.Items {
		if err := r.Delete(ctx, &jobs.Items[i], client.PropagationPolicy(metav1.DeletePropagationBackground)); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	// Its build's BuildKit would keep its memory until its deadline.
	daemon := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: buildNamespace, Name: buildDaemonName(d)}}
	return client.IgnoreNotFound(r.Delete(ctx, daemon))
}

// lastLines is the end of a Job's log: where a build says why it failed.
func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	out := strings.Join(lines, "\n")
	if len(out) > 1500 {
		out = "..." + strings.ToValidUTF8(out[len(out)-1500:], "")
	}
	return out
}
