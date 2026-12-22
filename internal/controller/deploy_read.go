package controller

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/room"
)

// read finds out what the input is, by rules alone, and proposes a name
// and the manifest; nothing runs yet.
func (r *DeployReconciler) read(ctx context.Context, d *cellv1.Deploy) (ctrl.Result, error) {
	in := d.Spec.Input
	var (
		spec    *cellv1.AppSpec
		name    string
		summary string
		det     = &cellv1.DeployDetected{Kind: in.Kind}
	)
	switch in.Kind {
	case "image":
		img, err := r.resolve(ctx, in.URL)
		if err != nil {
			return r.registryTrouble(d, err)
		}
		archs, why, err := cell.Architectures(ctx, r.Reader, img.Platforms)
		if err != nil {
			return ctrl.Result{}, err
		}
		if why != "" {
			return r.fail(d, why)
		}
		version := img.Tag
		if version == "" {
			version = "sha256-" + strings.TrimPrefix(img.Digest, "sha256:")[:12]
		}
		title := img.Repository[strings.LastIndex(img.Repository, "/")+1:]
		spec = &cellv1.AppSpec{
			Title: title, Version: version, Digests: map[string]cellv1.Digest{version: cellv1.Digest(img.Digest)},
			Source:        cellv1.Source{Image: &cellv1.ImageSource{Repository: img.Repository}},
			Access:        cellv1.Access{Auth: cellv1.Auth{Mode: "proxy"}},
			Architectures: archs,
		}
		if len(img.Ports) > 0 {
			spec.Access.Port = img.Ports[0]
		}
		det.Kind, det.Port, det.Platforms = "image", spec.Access.Port, img.Platforms
		name = title
		summary = fmt.Sprintf("Image %s, version %s.", img.Repository, version)
		if det.Port == 0 {
			if ok, err := r.agentRuns(ctx); err != nil {
				return ctrl.Result{}, err
			} else if ok {
				summary += " It names no port: the packer looks it up."
			} else {
				summary += " It names no port: say which one it listens on."
			}
		}
		summary += udpPorts(spec, img.UDPPorts)
	case "manifest", "catalog":
		s, metaName, err := parseManifest(in.Text)
		if err != nil {
			return r.fail(d, "The manifest does not read as an app manifest: "+err.Error()+".")
		}
		if why, res, err := r.pin(ctx, d, metaName, s); why != "" || err != nil || !res.IsZero() {
			return res, err
		}
		spec, name = s, metaName
		det.Port = s.Access.Port
		summary = fmt.Sprintf("An App manifest for %s, version %s.", cmp.Or(s.Title, metaName), s.Version)
		if in.Kind == "catalog" {
			summary = fmt.Sprintf("%s %s from the catalog.", cmp.Or(s.Title, in.Catalog), s.Version)
		}
	case "compose":
		services, project, err := composeServices(in.Text)
		if err != nil {
			return r.fail(d, "The Compose file does not read: "+err.Error())
		}
		det.Services = services
		name = project
		summary = "A Compose file with " + servicesText(services) + ": the packer turns it into an app once you start it."
	case "app":
		var app cellv1.App
		if err := r.Get(ctx, client.ObjectKey{Name: in.App}, &app); err != nil {
			if apierrors.IsNotFound(err) {
				return r.fail(d, "App "+in.App+" is gone.")
			}
			return ctrl.Result{}, err
		}
		if app.Spec.Owner == "" {
			return r.fail(d, "App "+in.App+" is a company app already.")
		}
		if in.AppUID != "" && string(app.UID) != in.AppUID {
			return r.fail(d, "App "+in.App+" is another app than the one shared: share it anew.")
		}
		s := app.Spec.DeepCopy()
		if img := unpinned(s); img != "" {
			return r.fail(d, "App "+in.App+" runs image "+img+" by tag, so what was tested is not known: update it from its image, then share it.")
		}
		// What it reaches stays what was tested (E-491).
		s.Needs.Internet = ptr(s.Internet())
		s.Owner, s.Access.Groups = "", nil
		spec = s
		det.Port = s.Access.Port
		name = strings.TrimSuffix(app.Name, "-"+app.Spec.Owner)
		if name == app.Name {
			name += "-team"
		}
		summary = fmt.Sprintf("Personal app %s of %s, as tested: a company app once an admin approves it.", app.Name, app.Spec.Owner)
	case "git", "upload":
		return r.fetch(ctx, d)
	default:
		return r.fail(d, "The platform does not deploy from "+in.Kind+".")
	}
	if spec != nil {
		raw, err := json.Marshal(spec)
		if err != nil {
			return ctrl.Result{}, err
		}
		d.Status.Manifest = &apiextensionsv1.JSON{Raw: raw}
		d.Status.Image = imageOf(spec)
	}
	d.Status.Name, d.Status.Detected = appNameFrom(name), det
	r.to(d, cellv1.DeployUnderstood, summary)
	return ctrl.Result{}, nil
}

// registryTrouble fails the deploy for an answer asking again does not
// change, and asks again for a while otherwise.
func (r *DeployReconciler) registryTrouble(d *cellv1.Deploy, err error) (ctrl.Result, error) {
	if r.awaitsImage(d, err) {
		r.to(d, cellv1.DeployReading, awaitsText(d))
		return ctrl.Result{RequeueAfter: imageWait}, nil
	}
	patience := registryPatience
	if d.Status.AwaitsImage != "" {
		patience = imagePatience
	}
	if errors.Is(err, oci.ErrPermanent) || r.now().Sub(d.CreationTimestamp.Time) > patience {
		if d.Status.AwaitsImage != "" {
			return r.fail(d, missesText(d))
		}
		return r.fail(d, "The image does not resolve: "+err.Error())
	}
	r.to(d, cellv1.DeployReading, "Asking the registry again: "+err.Error())
	return ctrl.Result{RequeueAfter: 20 * time.Second}, nil
}

// awaitsImage notes the image a run of what the app follows does not find
// in its registry, and says whether the run waits for it: a release's image
// is often built after its tag (E-637).
func (r *DeployReconciler) awaitsImage(d *cellv1.Deploy, err error) bool {
	var m *oci.Missing
	if !errors.As(err, &m) {
		if errors.Is(err, oci.ErrPermanent) {
			d.Status.AwaitsImage = ""
		}
		return false
	}
	if d.Spec.Updates == nil || d.Spec.Start == nil || d.Spec.Start.AppUID == "" {
		return false
	}
	d.Status.AwaitsImage = m.Repository + ":" + m.Tag
	return d.Spec.Updates.Follow == cellv1.FollowReleases && r.now().Sub(d.CreationTimestamp.Time) <= imagePatience
}

func awaitsText(d *cellv1.Deploy) string {
	return "Waits for the image " + d.Status.AwaitsImage + " to be built: its registry does not have it yet."
}

func missesText(d *cellv1.Deploy) string {
	return cell.Failure{What: "The image " + d.Status.AwaitsImage + " is not in its registry", State: "The app stays on the version it runs",
		Next: "Check in the repository that its build ran. The platform looks for the image again for a day; after that, update the app from its source once the image is there"}.String()
}

// digest pins the images of s by digest and places the app by them
// (E-194, E-360).
func (r *DeployReconciler) digest(ctx context.Context, name string, s *cellv1.AppSpec) error {
	return cell.PinImages(ctx, r.Reader, r.resolve, name, s)
}

// room says why the cell has no room for a new app of spec, or "" (E-360,
// E-601, E-791). Without a machine it may run on, placement says why
// elsewhere.
func (r *DeployReconciler) room(ctx context.Context, name string, spec *cellv1.AppSpec) (string, error) {
	f, err := roomFor(ctx, r.Reader, name, spec)
	if err != nil || f.Fits != room.No || f.Code == room.Placement {
		return "", err
	}
	next := "Add a machine, or pause an app nobody needs right now, then deploy it again"
	switch f.Code {
	case room.FirstMachine:
		next = "Pause an app nobody needs right now, then deploy it again"
	case room.Disk:
		next = "Add a machine or a bigger disk, or make room on the disks, then deploy it again"
	}
	return cell.Failure{What: "App " + name + " does not fit on the cell's machines", Why: f.Why, State: "Nothing was installed", Next: next}.String(), nil
}

// roomFor judges a new app by what the machines have left right now.
func roomFor(ctx context.Context, rd client.Reader, name string, spec *cellv1.AppSpec) (room.Fit, error) {
	m, err := roomNow(ctx, rd)
	if err != nil {
		return room.Fit{}, err
	}
	return m.Judge(room.Wish{Name: name, Title: spec.Title, Spec: spec})[0], nil
}

// roomNow is what the machines have left right now, by the pods on them.
func roomNow(ctx context.Context, rd client.Reader) (*room.Machines, error) {
	var nodes corev1.NodeList
	var pods corev1.PodList
	for _, l := range []client.ObjectList{&nodes, &pods} {
		if err := rd.List(ctx, l); err != nil {
			return nil, err
		}
	}
	return room.Read(ctx, rd, machineRoom(nodes.Items, pods.Items))
}

// imageNames renders the image names of s as app name runs them: the
// app's repository and tag, every further container's repository and tag.
func imageNames(name string, s *cellv1.AppSpec) ([]string, error) {
	img := s.Source.Image
	if img == nil {
		return nil, nil
	}
	names := []string{img.Repository, img.Tag}
	for _, c := range img.Containers {
		names = append(names, c.Repository, c.Tag)
	}
	data := cell.AppData(name, s)
	for i, v := range names {
		out, err := cell.Render(v, data)
		if err != nil {
			return nil, err
		}
		names[i] = out
	}
	return names, nil
}

// named is the read manifest as the start's name installs it. Read pinned
// its images under the name it found; an image name holding the app's
// name is another image under the start's, so the manifest is pinned
// again under it (E-194). A shared app's cannot be, as it would no longer
// run what was tested (E-193): that is why it fails.
func (r *DeployReconciler) named(ctx context.Context, d *cellv1.Deploy) (raw []byte, why string, err error) {
	in, name := d.Spec.Input, d.Spec.Start.Name
	s, was := &cellv1.AppSpec{}, in.App
	switch in.Kind {
	case "app":
		if err := json.Unmarshal(d.Status.Manifest.Raw, s); err != nil {
			return nil, "", err
		}
	case "manifest", "catalog", "git", "upload":
		if d.Status.Detected.Kind != "manifest" && (in.Kind == "git" || in.Kind == "upload") {
			return d.Status.Manifest.Raw, "", nil
		}
		text, err := r.detectedText(ctx, d)
		if err != nil {
			return nil, "", err
		}
		if s, was, err = parseManifest(text); err != nil {
			return nil, "The manifest does not read as an app manifest: " + err.Error() + ".", nil
		}
	default:
		return d.Status.Manifest.Raw, "", nil
	}
	before, err := imageNames(was, s)
	if err != nil {
		return nil, "An image name does not render: " + err.Error(), nil
	}
	after, err := imageNames(name, s)
	if err != nil {
		return nil, "An image name does not render: " + err.Error(), nil
	}
	if slices.Equal(before, after) {
		return d.Status.Manifest.Raw, "", nil
	}
	if in.Kind == "app" {
		return nil, "App " + in.App + " names its images by its own name, so as " + name + " it would run other images than were tested.", nil
	}
	if err := r.digest(ctx, name, s); err != nil {
		var p cell.PlaceError
		if errors.As(err, &p) {
			return nil, p.Why, nil
		}
		return nil, "", err
	}
	if raw, err = json.Marshal(s); err != nil {
		return nil, "", err
	}
	d.Status.Manifest, d.Status.Image = &apiextensionsv1.JSON{Raw: raw}, imageOf(s)
	return raw, "", nil
}

// unpinned names an image of s that runs by tag, not by digest, or "".
func unpinned(s *cellv1.AppSpec) string {
	img := s.Source.Image
	if img == nil || img.Repository == "" {
		return ""
	}
	if s.Digests[s.Version] == "" {
		return img.Repository + " " + s.Version
	}
	for _, c := range img.Containers {
		if c.Tag != "" && !cell.PinnedTag.MatchString(c.Tag) {
			return cmp.Or(c.Repository, img.Repository) + ":" + c.Tag
		}
	}
	return ""
}

// pin is digest while the deploy reads its input. It returns why the
// deploy failed, or a result to wait with.
func (r *DeployReconciler) pin(ctx context.Context, d *cellv1.Deploy, name string, s *cellv1.AppSpec) (string, ctrl.Result, error) {
	if err := r.digest(ctx, name, s); err != nil {
		var p cell.PlaceError
		if errors.As(err, &p) {
			res, _ := r.fail(d, p.Why)
			return p.Why, res, nil
		}
		res, _ := r.registryTrouble(d, err)
		return d.Status.Summary, res, nil
	}
	d.Status.AwaitsImage = ""
	return "", ctrl.Result{}, nil
}
