package api

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/mod/semver"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/oci"
	"github.com/eigen-hq/eigen-platform/internal/store"
)

// gitClient asks repositories for their commits: at public addresses, and
// at the cell's own ingress for one in an app of the cell.
var gitClient = func() *http.Client {
	c := oci.SafeClient()
	c.Transport.(*http.Transport).DialContext = gitDialer().DialContext
	return c
}()

// ingress is the cell's entrance. Inside the cell its own addresses lead
// there (bootstrap.sh, Cluster DNS), so a repository in an app of the cell,
// such as the Forgejo of the catalog, is reached there as from outside: it
// serves the cell's public routes and nothing else (E-499).
const ingress = "traefik.kube-system.svc.cluster.local"

// ingressAddrs are the ingress's addresses, none outside a cell; tests
// replace it.
var ingressAddrs = func() []netip.Addr {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	ips, _ := net.DefaultResolver.LookupNetIP(ctx, "ip", ingress)
	return ips
}

// gitDialer connects to public addresses, and to the cell's ingress over
// https: nothing else inside the cell.
func gitDialer() *net.Dialer {
	d := oci.PublicDialer()
	public := d.Control
	d.Control = func(network, address string, c syscall.RawConn) error {
		err := public(network, address, c)
		host, port, _ := net.SplitHostPort(address)
		ip, perr := netip.ParseAddr(host)
		if err != nil && perr == nil && port == "443" && slices.ContainsFunc(ingressAddrs(), func(a netip.Addr) bool { return a.Unmap() == ip.Unmap() }) {
			return nil
		}
		return err
	}
	return d
}

// commitID is a full commit: a ref that is one never moves.
var commitID = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

// WatchCommits runs a Git deploy again when what it follows (E-363) is
// new, every interval until ctx ends: a new commit of its branch, or a new
// release, which it then builds by its tag. A personal app updates
// itself; a company app's waits for an admin unless the app or the cell
// lets a new build apply itself (E-195, E-385). A deploy
// that follows nothing holds its version, and an app that is gone stays
// gone.
// The starter's account and right are checked again: a locked account or
// one that may no longer start the deploy updates nothing.
// ponytail: asks every repository each round; a webhook when there are
// many.
func (s *Server) WatchCommits(ctx context.Context, every time.Duration) {
	for {
		if err := s.watchCommits(ctx); err != nil && ctx.Err() == nil {
			s.log().Error("watching repositories for new commits", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

func (s *Server) watchCommits(ctx context.Context) error {
	var list cellv1.DeployList
	if err := s.Kube.List(ctx, &list); err != nil {
		return err
	}
	byName, followed := map[string]*cellv1.Deploy{}, map[string]bool{}
	for i := range list.Items {
		d := &list.Items[i]
		byName[d.Name] = d
		if d.Spec.Start != nil && d.Spec.Start.Follows != "" {
			followed[d.Spec.Start.Follows] = true
		}
	}
	var errs []error
	var people map[string]keycloak.User
	for i := range list.Items {
		d := &list.Items[i]
		in, st := d.Spec.Input, d.Status.Stage
		updates := d.Spec.Updates.DeepCopy()
		if in.Kind != "git" || updates == nil && d.Spec.Adapts == nil || d.Spec.Start == nil || followed[d.Name] || d.Spec.Cancelled ||
			st != cellv1.DeployReady && st != cellv1.DeployFailed {
			continue
		}
		// A switch of the app's source that did not go through, as one an
		// admin refused, is asked for again by a person alone (E-641).
		if d.Spec.Start.Switch == cellv1.SwitchNow && st != cellv1.DeployReady {
			continue
		}
		commit, what, adapts := "", "", d.Spec.Adapts
		var err error
		if adapts == nil {
			commit, what, err = s.followed(ctx, d, byName, &in, updates)
		} else if adapts.Off {
			err = s.stillAdapted(ctx, d)
		} else if err = s.lookAdapted(ctx, d, byName); err == nil {
			adapts, what = adaptedDue(d, byName, s.now())
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("deploy %s: %w", d.Name, err))
			continue
		}
		if what == "" {
			continue
		}
		if people == nil {
			all, err := s.Identity.ListUsers(ctx)
			if err != nil {
				return errors.Join(append(errs, err)...)
			}
			people = map[string]keycloak.User{}
			for _, u := range all {
				people[u.UID] = u
			}
		}
		if u, ok := people[d.Spec.Start.ByID]; !ok || !u.Active ||
			s.mayStartPersonal(ctx, &Caller{Username: u.Username, Role: RoleOf(u.Groups)}, d.Spec.Start.Mode) != nil {
			continue
		}
		start, err := s.followUp(ctx, d, people[d.Spec.Start.ByID].Username, d.Spec.Start.ByID)
		var refused *Error
		switch {
		case errors.As(err, &refused) && refused.Status < 500:
			continue
		case err != nil:
			errs = append(errs, fmt.Errorf("deploy %s: %w", d.Name, err))
			continue
		case start.AppUID == "":
			continue
		}
		next := &cellv1.Deploy{ObjectMeta: metav1.ObjectMeta{Name: followName(d)}, Spec: cellv1.DeploySpec{
			Input: in, Start: start, Updates: updates, Adapts: adapts, Requester: cellv1.Requester{Kind: "Operator", Name: "commit watch"}}}
		// The run is on the record before it starts, also one that fails
		// before its change; the record ends with whether it started.
		var id int64
		if s.Actions != nil {
			if id, err = s.Actions.StartAction(ctx, store.Action{ActorKind: store.ByOperator, Actor: operator, Action: "redeploy",
				Targets: []string{"app/" + start.Name, "deploy/" + next.Name}, StartedAt: s.now().UTC()}); err != nil {
				errs = append(errs, fmt.Errorf("deploy %s again: %w", d.Name, err))
				continue
			}
		}
		err = s.Kube.Create(ctx, next)
		if s.Actions != nil {
			outcome, detail := store.Succeeded, what+commit
			if err != nil {
				outcome, detail = store.Failed, what+commit+": not started"
			}
			if err := s.Actions.EndAction(ctx, id, s.now().UTC(), outcome, detail, nil); err != nil {
				errs = append(errs, fmt.Errorf("deploy %s again: %w", d.Name, err))
			}
		}
		if apierrors.IsAlreadyExists(err) {
			// Someone ran it again since: that one follows it.
			continue
		} else if err != nil {
			errs = append(errs, fmt.Errorf("deploy %s again: %w", d.Name, err))
			continue
		}
		s.log().Info("a new commit runs a deploy again", "deploy", next.Name, "follows", d.Name, "takes", what+commit)
	}
	if err := s.tellKeepers(ctx, list.Items); err != nil {
		errs = append(errs, fmt.Errorf("telling who looks after changes: %w", err))
	}
	return errors.Join(errs...)
}

// followed is the commit deploy d takes next from the repository it follows
// and what it is, "" for nothing new; a release also becomes in's ref.
func (s *Server) followed(ctx context.Context, d *cellv1.Deploy, byName map[string]*cellv1.Deploy, in *cellv1.DeployInput, updates *cellv1.DeployUpdates) (commit, what string, err error) {
	known := lastCommit(d, byName)
	// A run that failed before it read its commit, as when the
	// repository did not answer, tries again an hour after it began.
	if known == "" || (d.Status.Source == nil || d.Status.Source.Commit == "") && s.now().Sub(d.CreationTimestamp.Time) < time.Hour {
		return "", "", nil
	}
	refs, err := s.refs(ctx, in.URL)
	if err != nil {
		return "", "", err
	}
	again := s.imageMissed(d, byName)
	switch updates.Follow {
	case cellv1.FollowCommits:
		if commitID.MatchString(in.Ref) {
			return "", "", nil
		}
		commit, what = resolveRef(refs, in.Ref), "commit "
	case cellv1.FollowReleases:
		tag, c := newestRelease(refs)
		if newer := semver.Compare(release(tag), release(updates.Since)); tag == "" || newer < 0 || newer == 0 && !again {
			return "", "", nil
		}
		commit, what, in.Ref, updates.Since = c, "release "+tag+", commit ", tag, tag
	}
	if commit == "" || commit == known && !again {
		return "", "", nil
	}
	return commit, what, nil
}

// imagePersistence is how long the watch takes a version again whose image
// is not in its registry: one missing a day later does not come by itself.
const imagePersistence = 24 * time.Hour

// imageMissed says whether d failed because the image of its version was
// not in its registry, so the version is not taken yet (E-634): the watch
// tries it again an hour after d began, for a day from its first try.
func (s *Server) imageMissed(d *cellv1.Deploy, byName map[string]*cellv1.Deploy) bool {
	missed := func(d *cellv1.Deploy) bool {
		return d != nil && d.Spec.Start != nil && d.Status.Stage == cellv1.DeployFailed && d.Status.AwaitsImage != ""
	}
	if !missed(d) || s.now().Sub(d.CreationTimestamp.Time) < time.Hour {
		return false
	}
	first := d
	for range len(byName) {
		p := byName[first.Spec.Start.Follows]
		if !missed(p) || p.Status.AwaitsImage != d.Status.AwaitsImage {
			break
		}
		first = p
	}
	return s.now().Sub(first.CreationTimestamp.Time) < imagePersistence
}

// lastCommit is the commit d read, else that of the deploy it follows,
// back to one that read a commit; "" when none did.
func lastCommit(d *cellv1.Deploy, byName map[string]*cellv1.Deploy) string {
	for range len(byName) {
		if d.Status.Source != nil && d.Status.Source.Commit != "" {
			return d.Status.Source.Commit
		}
		if d = byName[d.Spec.Start.Follows]; d == nil || d.Spec.Start == nil {
			return ""
		}
	}
	return ""
}

// maxRefs is the most of a repository's ref list read.
const maxRefs = 8 << 20

// remoteRefs is the ref list of the repository at url, read over smart HTTP
// with the cell's token for it, if any: name to commit.
func remoteRefs(ctx context.Context, url string, c gitCred) (map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(url, "/")+"/info/refs?service=git-upload-pack", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "git/2 (cell)")
	if c.Token != "" {
		req.SetBasicAuth(cmp.Or(c.User, "git"), c.Token)
	}
	res, err := gitClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	switch res.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return nil, fmt.Errorf("%s: %w", url, errPrivate)
	default:
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	refs, err := readRefs(bufio.NewReader(io.LimitReader(res.Body, maxRefs)), true)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", url, err)
	}
	return refs, nil
}

// refNames are the names ref may stand for, as git fetch resolves it;
// empty is HEAD.
func refNames(ref string) []string {
	if ref == "" {
		return []string{"HEAD"}
	}
	return []string{ref, "refs/" + ref, "refs/tags/" + ref, "refs/heads/" + ref}
}

// resolveRef is the commit ref names in refs, a tag the commit it points
// to; "" when it names none.
func resolveRef(refs map[string]string, ref string) string {
	for _, n := range refNames(ref) {
		if c := refs[n+"^{}"]; c != "" {
			return c
		}
		if c := refs[n]; c != "" {
			return c
		}
	}
	return ""
}

// isBranch says whether ref names a branch in refs: the default branch
// for an empty one.
func isBranch(refs map[string]string, ref string) bool {
	for _, n := range refNames(ref) {
		if refs[n] != "" {
			return n == "HEAD" || strings.HasPrefix(n, "refs/heads/")
		}
	}
	return false
}

// release is the version a release tag names, as semver with a v: v1.2.3,
// 1.2 or v2, also with build data; "" for a pre-release (1.2.0-rc.1) and
// any other tag, which no release follows (E-363).
func release(tag string) string {
	v := "v" + strings.TrimPrefix(tag, "v")
	if !semver.IsValid(v) || semver.Prerelease(v) != "" {
		return ""
	}
	return v
}

// newestRelease is the release tag with the highest version in refs and
// the commit it points to; "" when there is none.
func newestRelease(refs map[string]string) (tag, commit string) {
	for n := range refs {
		t, ok := strings.CutPrefix(n, "refs/tags/")
		if !ok || strings.HasSuffix(t, "^{}") || release(t) == "" {
			continue
		}
		if c := semver.Compare(release(t), release(tag)); c > 0 || c == 0 && t < tag {
			tag = t
		}
	}
	if tag == "" {
		return "", ""
	}
	return tag, resolveRef(refs, "refs/tags/"+tag)
}

// readRefs reads a ref advertisement, name to commit: over smart HTTP after
// the line that names the service, over ssh without it and up to its end
// mark, as the server then waits.
func readRefs(r *bufio.Reader, http bool) (map[string]string, error) {
	refs := map[string]string{}
	first := http
	for {
		var size [4]byte
		if _, err := io.ReadFull(r, size[:]); err != nil {
			if errors.Is(err, io.EOF) && !first {
				return refs, nil
			}
			return nil, fmt.Errorf("not a Git ref list: %w", err)
		}
		n, err := strconv.ParseUint(string(size[:]), 16, 16)
		if err != nil || n != 0 && n < 4 {
			return nil, fmt.Errorf("not a Git ref list")
		}
		if n == 0 && !http {
			return refs, nil
		}
		if n == 0 {
			continue
		}
		line := make([]byte, n-4)
		if _, err := io.ReadFull(r, line); err != nil {
			return nil, fmt.Errorf("not a Git ref list: %w", err)
		}
		text := strings.TrimSuffix(string(line), "\n")
		if first {
			first = false
			if text != "# service=git-upload-pack" {
				return nil, fmt.Errorf("not a Git ref list")
			}
			continue
		}
		text, _, _ = strings.Cut(text, "\x00")
		id, name, ok := strings.Cut(text, " ")
		if ok && commitID.MatchString(id) {
			refs[name] = id
		}
	}
}

// forgeLink reads the link of a forge's page as the repository, the ref
// and the folder the page shows (E-363): a branch or folder
// (GitHub /tree/<ref>/<folder>, GitLab /-/tree/<ref>/<folder>, Forgejo
// and Gitea /src/branch|tag|commit/<ref>/<folder>), a release or tag
// (/releases/tag/<tag>, GitLab /-/tags/<tag> and /-/releases/<tag>) or a
// commit (/commit/<id>). Any other link is the repository itself. A ref
// with a slash reads as its first part and a folder, unless the person
// typed it (typed): then the folder is what follows it.
func forgeLink(u *url.URL, typed string) (repo *url.URL, ref, folder string) {
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	at := func(i, n int) (*url.URL, string, string) {
		if len(parts) <= n {
			return u, "", ""
		}
		r := *u
		r.Path, r.RawPath = "/"+strings.Join(parts[:i], "/"), ""
		if rest := strings.Join(parts[n:], "/"); typed != "" && strings.HasPrefix(rest+"/", typed+"/") {
			return &r, typed, strings.TrimPrefix(strings.TrimPrefix(rest, typed), "/")
		}
		return &r, parts[n], strings.Join(parts[n+1:], "/")
	}
	for i, p := range parts {
		next := ""
		if i+1 < len(parts) {
			next = parts[i+1]
		}
		switch {
		case i >= 2 && p == "-" && slices.Contains([]string{"tree", "tags", "releases", "commit"}, next):
			return at(i, i+2)
		case i == 2 && (p == "tree" || p == "commit"):
			return at(i, i+1)
		case i == 2 && p == "releases" && next == "tag",
			i == 2 && p == "src" && slices.Contains([]string{"branch", "tag", "commit"}, next):
			return at(i, i+2)
		}
	}
	return u, "", ""
}
