package api

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// Private Git repositories (E-499): the cell signs in with a token over
// https or with a key of its own over ssh. Both are for one repository, and
// the cell only ever reads. They live in one Secret of the build namespace,
// where the fetch Jobs take theirs; nobody reads a token or a key back.

type gitCred struct {
	User, Token, Key, Hosts string
}

func (c gitCred) some() bool { return c.Token != "" || c.Key != "" }

// gitCredOf is how the cell signs in at the repository at url.
func (s *Server) gitCredOf(ctx context.Context, url string) (gitCred, error) {
	var sec corev1.Secret
	if err := s.Kube.Get(ctx, client.ObjectKey{Namespace: buildNamespace, Name: cell.GitAccess}, &sec); err != nil {
		return gitCred{}, client.IgnoreNotFound(err)
	}
	get := func(k string) string { return string(sec.Data[cell.GitRepo(url)+k]) }
	return gitCred{User: get(cell.GitUser), Token: get(cell.GitToken), Key: get(cell.GitKey), Hosts: get(cell.GitHosts)}, nil
}

// buildNamespace is where the fetch Jobs run (internal/controller).
const buildNamespace = "cell-build"

// saveGitCred replaces how the cell signs in at url; an empty one forgets it.
func (s *Server) saveGitCred(ctx context.Context, url string, c gitCred) error {
	id, data := cell.GitRepo(url), map[string]any{}
	for k, v := range map[string]string{cell.GitUser: c.User, cell.GitToken: c.Token, cell.GitKey: c.Key, cell.GitHosts: c.Hosts} {
		data[id+k] = nil
		if v != "" {
			data[id+k] = []byte(v)
		}
	}
	patch, err := json.Marshal(map[string]any{"data": data})
	if err != nil {
		return err
	}
	err = s.Kube.Patch(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: buildNamespace, Name: cell.GitAccess}}, client.RawPatch(types.MergePatchType, patch))
	if apierrors.IsNotFound(err) {
		return errorf(http.StatusServiceUnavailable, "This cell cannot build apps yet | The part that does it is missing. | Whoever set up this cell runs its installer once more: it adds what is missing.")
	}
	return err
}

// scpLink is Git's short form of an ssh address, git@host:owner/name.git.
var scpLink = regexp.MustCompile(`^([A-Za-z0-9._-]+)@([A-Za-z0-9.-]+):([^/].*)$`)

// errOtherHost is a host that is not the one the cell met under its name.
var errOtherHost = errors.New("the host shows another key than when the cell first met it")

var (
	gitHost = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]+)?$`)
	gitPath = regexp.MustCompile(`^/[\p{L}\p{N}._~/+@,:-]+$`)
	gitName = regexp.MustCompile(`^[A-Za-z0-9._-]*$`)
)

// gitURL reads the link of a Git repository: https without a user, or ssh
// with one, also in Git's short form.
func gitURL(raw, field string) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if m := scpLink.FindStringSubmatch(raw); m != nil {
		raw = "ssh://" + m[1] + "@" + m[2] + "/" + m[3]
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || strings.Trim(u.Path, "/") == "" {
		return nil, errorf(http.StatusBadRequest, "This is no link to a repository | It starts with https://, or looks like git@host:team/app.git. | Copy it from the page of the repository. | raw: %s", field)
	}
	_, password := u.User.Password()
	switch {
	case u.Scheme == "https" && u.User == nil:
	case u.Scheme == "https":
		return nil, errorf(http.StatusBadRequest, "There is a password in this link | It would be readable for everyone who sees the link. | Take it out, and give the cell its own access to the repository instead. | raw: %s", field)
	case u.Scheme != "ssh" || password:
		return nil, errorf(http.StatusBadRequest, "This is no link to a repository | It starts with https://, or looks like git@host:team/app.git. | Copy it from the page of the repository. | raw: %s", field)
	case u.Port() != "" && u.Port() != "22":
		return nil, errorf(http.StatusBadRequest, "The cell does not get to this repository | Its link leads through a door the cell does not use. | Take the link that starts with https://, and add a token. | raw: %s, only ssh on port 22", field)
	}
	// The link goes to Git over ssh and into a person's shell (fitTask).
	if !gitHost.MatchString(u.Host) || !gitPath.MatchString(u.Path) || u.User != nil && !gitName.MatchString(u.User.Username()) {
		return nil, errorf(http.StatusBadRequest, "Something in this link is wrong | It has characters no repository has. | Copy it again from the page of the repository. | raw: %s", field)
	}
	if u.Scheme == "ssh" {
		u.User, u.Host = url.User(cmp.Or(u.User.Username(), "git")), u.Hostname()
	}
	// A page's view in the query is not the repository's (E-363).
	u.RawQuery, u.ForceQuery, u.Fragment, u.RawFragment = "", false, "", ""
	return u, nil
}

// errPrivate is a repository that does not answer the cell: it is private,
// or there is none, which a host does not tell apart.
var errPrivate = errors.New("the repository is private, or there is none at this link")

// refs is the ref list of the repository at url, as the cell may read it.
func (s *Server) refs(ctx context.Context, url string) (map[string]string, error) {
	c, err := s.gitCredOf(ctx, url)
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(url, "ssh://") {
		return sshRefs(ctx, url, c)
	}
	return remoteRefs(ctx, url, c)
}

// dialSSH opens a connection to a repository's host, at a public address
// only; tests replace it.
var dialSSH = func(ctx context.Context, host string) (net.Conn, error) {
	return oci.PublicDialer().DialContext(ctx, "tcp", net.JoinHostPort(host, "22"))
}

// sshRefs reads the ref list over ssh: the same advertisement git's own
// client gets from git-upload-pack.
func sshRefs(ctx context.Context, raw string, c gitCred) (map[string]string, error) {
	if c.Key == "" {
		return nil, errPrivate
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	signer, err := ssh.ParsePrivateKey([]byte(c.Key))
	if err != nil {
		return nil, err
	}
	conn, err := dialSSH(ctx, u.Hostname())
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(time.Now().Add(time.Minute)); err != nil {
		return nil, err
	}
	known, algorithms := knownHost(c.Hosts)
	cc, chans, reqs, err := ssh.NewClientConn(conn, net.JoinHostPort(u.Hostname(), "22"), &ssh.ClientConfig{
		User: u.User.Username(), Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)}, HostKeyCallback: known, HostKeyAlgorithms: algorithms,
	})
	if err != nil {
		if strings.Contains(err.Error(), "unable to authenticate") {
			return nil, errPrivate
		}
		return nil, fmt.Errorf("%s: %w", u.Hostname(), err)
	}
	cl := ssh.NewClient(cc, chans, reqs)
	defer func() { _ = cl.Close() }()
	session, err := cl.NewSession()
	if err != nil {
		return nil, err
	}
	defer func() { _ = session.Close() }()
	in, err := session.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := session.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var said bytes.Buffer
	session.Stderr = &capWriter{&said, 2000}
	if err := session.Start("git-upload-pack '" + u.Path + "'"); err != nil {
		return nil, err
	}
	refs, err := readRefs(bufio.NewReader(io.LimitReader(out, maxRefs)), false)
	if err != nil {
		// A host says on its own line that the key reaches no such repository.
		if session.Wait() != nil || said.Len() > 0 {
			return nil, errPrivate
		}
		return nil, fmt.Errorf("%s: %w", u.Hostname(), err)
	}
	_, _ = io.WriteString(in, "0000") // nothing more is wanted
	return refs, nil
}

// capWriter keeps the first bytes written to it.
type capWriter struct {
	b    *bytes.Buffer
	left int
}

func (w *capWriter) Write(p []byte) (int, error) {
	n := min(len(p), w.left)
	w.left -= n
	w.b.Write(p[:n])
	return len(p), nil
}

// knownHost accepts the host keys of hosts, lines as ssh keeps them, and
// asks for those kinds first.
func knownHost(hosts string) (ssh.HostKeyCallback, []string) {
	var keys []ssh.PublicKey
	var algorithms []string
	for rest := []byte(hosts); len(rest) > 0; {
		_, _, key, _, next, err := ssh.ParseKnownHosts(rest)
		if err != nil {
			break
		}
		keys, rest = append(keys, key), next
		if key.Type() == ssh.KeyAlgoRSA {
			algorithms = append(algorithms, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256)
		} else {
			algorithms = append(algorithms, key.Type())
		}
	}
	return func(_ string, _ net.Addr, key ssh.PublicKey) error {
		for _, k := range keys {
			if bytes.Equal(k.Marshal(), key.Marshal()) {
				return nil
			}
		}
		return errOtherHost
	}, algorithms
}

// meetHost is the host key the cell takes for a repository's host from now
// on, seen at the first contact.
func meetHost(ctx context.Context, host string) (ssh.PublicKey, error) {
	conn, err := dialSSH(ctx, host)
	if err != nil {
		return nil, err
	}
	defer func() { _ = conn.Close() }()
	if err := conn.SetDeadline(time.Now().Add(20 * time.Second)); err != nil {
		return nil, err
	}
	var seen ssh.PublicKey
	_, _, _, err = ssh.NewClientConn(conn, net.JoinHostPort(host, "22"), &ssh.ClientConfig{User: "git",
		HostKeyAlgorithms: []string{ssh.KeyAlgoED25519, ssh.KeyAlgoECDSA256, ssh.KeyAlgoRSASHA512, ssh.KeyAlgoRSASHA256},
		HostKeyCallback:   func(_ string, _ net.Addr, key ssh.PublicKey) error { seen = key; return nil }})
	if seen == nil {
		return nil, cmp.Or(err, errors.New("it showed no key"))
	}
	return seen, nil
}

type gitAccessView struct {
	URL string `json:"url"`
	// Way is how the cell signs in there: token (https) or key (ssh).
	Way string `json:"way"`
	// Read says whether the cell can read it now: yes, private or away.
	Read string `json:"read"`
	Why  string `json:"why,omitempty" said:"platform"`
	// Access: the cell has a token or a key for it.
	Access bool `json:"access"`
	// PublicKey goes to the repository as a key that only reads; HostKey is
	// the fingerprint of the host the cell met.
	PublicKey string `json:"publicKey,omitempty"`
	HostKey   string `json:"hostKey,omitempty"`
	// Project is the repository this one is a copy of, when its host says so.
	Project string `json:"project,omitempty"`
}

func (s *Server) viewGitAccess(ctx context.Context, u *url.URL) (gitAccessView, error) {
	raw := u.String()
	c, err := s.gitCredOf(ctx, raw)
	if err != nil {
		return gitAccessView{}, err
	}
	v := gitAccessView{URL: raw, Way: "token", Access: c.some()}
	if u.Scheme == "ssh" {
		v.Way = "key"
	}
	if c.Key != "" {
		signer, err := ssh.ParsePrivateKey([]byte(c.Key))
		if err != nil {
			return v, err
		}
		v.PublicKey = strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))) + " cell"
		if _, _, key, _, _, err := ssh.ParseKnownHosts([]byte(c.Hosts)); err == nil {
			v.HostKey = ssh.FingerprintSHA256(key)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	switch _, err := s.refs(ctx, raw); {
	case err == nil:
		v.Read, v.Project = "yes", s.projectOf(ctx, raw)
	case errors.Is(err, errPrivate):
		v.Read = "private"
	case errors.Is(err, errOtherHost):
		v.Read, v.Why = "private", "The host shows another key than when the cell first met it. If its operator changed it, make a new key for this repository."
	default:
		v.Read, v.Why = "away", err.Error()
	}
	return v, nil
}

// accessURL is the repository whose access a link is about: also the link of
// one of its pages.
func accessURL(raw string) (*url.URL, error) {
	u, err := gitURL(raw, "url")
	if err == nil && u.Scheme == "https" {
		u, _, _ = forgeLink(u, "")
	}
	return u, err
}

// getGitAccess says whether the cell can read a repository, and where it
// comes from.
func (s *Server) getGitAccess(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	u, err := accessURL(r.URL.Query().Get("url"))
	if err != nil {
		return err
	}
	// Reading it asks its host: an agent makes up no address (E-862).
	short := strings.TrimSuffix(u.Host+u.Path, ".git")
	if ok, err := s.cameUp(r.Context(), u.String(), r.URL.Query().Get("url"), short, short+".git"); err != nil {
		return err
	} else if !ok {
		if ok, err = s.repoKnown(r.Context(), u.String()); err != nil {
			return err
		} else if !ok {
			return notNamed("a repository at " + u.Host)
		}
	}
	v, err := s.viewGitAccess(r.Context(), u)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

type gitAccessRequest struct {
	URL   string `json:"url"`
	User  string `json:"user"`
	Token string `json:"token"`
}

// setGitAccess gives the cell read access to one repository: a token a
// person made there, or, for an ssh link, a key the cell makes, whose public
// half the person adds there.
func (s *Server) setGitAccess(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	var req gitAccessRequest
	if err := readJSON(r, &req); err != nil {
		return err
	}
	u, err := accessURL(req.URL)
	if err != nil {
		return err
	}
	var c gitCred
	if u.Scheme == "ssh" {
		if req.Token != "" || req.User != "" {
			return errorf(http.StatusBadRequest, "This link needs no token | The cell makes a key for it. | Leave the token empty.")
		}
		host, err := meetHost(r.Context(), u.Hostname())
		if err != nil {
			return upstream(http.StatusBadGateway, err, "%s does not answer over ssh", u.Hostname())
		}
		_, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		block, err := ssh.MarshalPrivateKey(private, "cell")
		if err != nil {
			return err
		}
		c = gitCred{Key: string(pem.EncodeToMemory(block)), Hosts: u.Hostname() + " " + strings.TrimSpace(string(ssh.MarshalAuthorizedKey(host)))}
	} else {
		c = gitCred{User: strings.TrimSpace(req.User), Token: strings.TrimSpace(req.Token)}
		if c.Token == "" || len(c.Token) > maxCredential || len(c.User) > 200 || strings.ContainsFunc(c.User+c.Token, func(r rune) bool { return r <= ' ' || r == 0x7f }) {
			return errorf(http.StatusBadRequest, "The token is missing | The cell needs one to read this repository. | Make one where the repository lives, with the right to read.")
		}
	}
	if err := s.saveGitCred(r.Context(), u.String(), c); err != nil {
		return err
	}
	affects(r.Context(), "git/"+u.Host+u.Path)
	v, err := s.viewGitAccess(r.Context(), u)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// removeGitAccess forgets how the cell signs in at a repository.
func (s *Server) removeGitAccess(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	u, err := accessURL(r.URL.Query().Get("url"))
	if err != nil {
		return err
	}
	if have, err := s.gitCredOf(r.Context(), u.String()); err != nil {
		return err
	} else if have == (gitCred{}) {
		return errorf(http.StatusNotFound, "There is nothing to take away | The cell has no key of its own for %s. | Nothing to do here.", u)
	}
	if err := s.saveGitCred(r.Context(), u.String(), gitCred{}); err != nil {
		return err
	}
	affects(r.Context(), "git/"+u.Host+u.Path)
	w.WriteHeader(http.StatusNoContent)
	return nil
}
