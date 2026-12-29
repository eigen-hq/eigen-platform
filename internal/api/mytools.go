package api

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8stypes "k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// A person's own tools outside the cell (E-1602): their Gmail, their Notion,
// their to-do list. They connect one with one sign-in at its maker, and every
// assistant of theirs works in it beside the apps of the cell, by the same
// two tools (callTool). It speaks MCP and signs in as MCP says (OAuth 2.1,
// RFC 9728, RFC 8414, RFC 7591), so any tool that does the same can be
// connected by its address. One that knows no such sign-in takes a key the
// person has from it (E-1618). Nobody else reaches it: not an admin, not an app
// acting for them, not the cell's agents, whose tasks others may read.

// knownTool is a tool people know by name. Everything about how it signs in
// comes from the tool itself; this is what it cannot say.
type knownTool struct {
	Name, Title, URL string
	// For is what people use it for, one word of a fixed few.
	For string
	// Login names the registration of the company it needs, because its maker
	// lets no program sign up by itself; "" for none. Tools of one maker
	// share it.
	Login string
	// Scopes are the rights to ask for where all it offers would be more than
	// an assistant needs.
	Scopes []string
	// Signin are the sites of its maker's sign-in, where they are not the site
	// of URL.
	Signin []string
	// Extra goes along to the sign-in page, for a maker that wants more than
	// the standard.
	Extra map[string]string
}

// knownTools are they, in the order people see them, and toolLogins the
// makers who want the company to register once. Both are data (mytools.json):
// names, not words of ours. The first are the ones the page shows at once.
// Each was tried up to its maker's sign-in page on 2026-12-29, and
// TestKnownToolsLetUsIn tries them again (E-1623). One that moves money is not
// among them, its person can still connect it by its address. Gmail reads and writes drafts, sending stays with the person;
// Google knows no offline_access, its extra makes a sign-in last. Slack finds
// and reads what the person can read, and writes as them.
var knownTools, toolLogins = func() ([]knownTool, []toolLogin) {
	var d struct {
		Tools  []knownTool
		Logins []toolLogin
	}
	if err := json.Unmarshal(myToolsData, &d); err != nil {
		panic(err) // it is ours
	}
	return d.Tools, d.Logins
}()

//go:embed mytools.json
var myToolsData []byte

// toolLogin is a maker who wants the company to register once.
type toolLogin struct {
	Name, Title string
	// Page is where it does. With %s it takes an app manifest (appForm), which
	// names the redirect address: nothing is left to enter there.
	Page string
}

// appForm is the app a company creates at a maker that takes a manifest for
// it, as Slack does, with the rights its tools ask for.
func (l toolLogin) appForm(back string) any {
	var scopes []string
	for _, k := range knownTools {
		if k.Login == l.Name {
			scopes = append(scopes, k.Scopes...)
		}
	}
	return map[string]any{
		"display_information": map[string]any{"name": "Assistants"},
		"oauth_config":        map[string]any{"redirect_urls": []string{back}, "scopes": map[string]any{"user": scopes}},
		"settings":            map[string]any{"org_deploy_enabled": false, "socket_mode_enabled": false, "token_rotation_enabled": false, "is_mcp_enabled": true},
	}
}

// view is the maker as an admin sees it.
func (l toolLogin) view(back string, done bool) toolLoginView {
	v := toolLoginView{Name: l.Name, Title: l.Title, Page: l.Page, Done: done}
	if strings.Contains(l.Page, "%s") {
		form, err := json.Marshal(l.appForm(back))
		if err != nil {
			panic(err) // it is ours
		}
		v.Page, v.Filled = strings.Replace(l.Page, "%s", url.QueryEscape(string(form)), 1), true
	}
	return v
}

const (
	// maxMyTools is how many one person connects.
	maxMyTools = 20
	// maxMyTool and maxMyToolsKept bound what one tool and all of one person
	// keep: a Secret takes 1 MiB, and colleagues share it.
	maxMyTool, maxMyToolsKept = 16 << 10, 64 << 10
	// maxMyToolList is what the list of a tool's own tools takes at most.
	maxMyToolList = 256 << 10
	// myToolState names a started connection in the shared state; the
	// browser's page tells it by myToolPrefix from the assistant's sign-in.
	myToolState  = signinState + myToolPrefix
	myToolPrefix = "tool."
	// myToolRest is how long before its end an access is renewed.
	myToolRest = time.Minute
	// codeToolOut is the code of a tool whose sign-in ended.
	codeToolOut = "tool-signed-out"
	// codeToolDenied is the code of a tool that let the call go no further. Of
	// the first call with a key, it says that the key is none.
	codeToolDenied = "tool-denied"
	// outsideMark marks what stands for a person's tool among the apps.
	outsideMark = "cell.internal/outside"
	// outsidePrefix is before the name of a person's tool where it stands
	// among the apps, so that none is taken for an app of that name.
	outsidePrefix = "my--"
)

// webClient reaches the tools people connect, and the sign-ins they name. A
// person gives the address, so it dials public ones alone: nothing in the
// cell and nothing in the company's network. It follows no redirect, which
// could carry an access away.
var webClient = func() *http.Client {
	c := oci.SafeClient()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}()

// myTool is a tool one person connected, as their Secret keeps it.
type myTool struct {
	// ID changes with each connection, UID is whose it is.
	ID    string    `json:"id"`
	UID   string    `json:"uid"`
	Name  string    `json:"name"`
	Title string    `json:"title"`
	Known string    `json:"known,omitempty"`
	URL   string    `json:"url"`
	Since time.Time `json:"since"`
	// Out says that its sign-in ended: only the person can renew it.
	Out bool `json:"out,omitempty"`
	// Keyed says that Access is a key the person has from the tool: nothing
	// renews it.
	Keyed bool `json:"keyed,omitempty"`
	toolSignin
	Access  string `json:"access,omitempty"`
	Refresh string `json:"refresh,omitempty"`
	// Until is when Access ends, zero when the tool did not say.
	Until time.Time `json:"until,omitzero"`
}

// toolSignin is how one signs in there.
type toolSignin struct {
	Resource  string `json:"resource,omitempty"`
	Issuer    string `json:"issuer,omitempty"`
	Authorize string `json:"authorize,omitempty"`
	Token     string `json:"token,omitempty"`
	Revoke    string `json:"revoke,omitempty"`
	Scope     string `json:"scope,omitempty"`
	Client    string `json:"client,omitempty"`
	Secret    string `json:"secret,omitempty"`
	// How the client shows that it is itself: none, client_secret_post or
	// client_secret_basic.
	How string `json:"how,omitempty"`
}

// myToolStart is a connection that waits for its person at the tool's sign-in.
type myToolStart struct {
	myTool
	Verifier string    `json:"verifier"`
	Ends     time.Time `json:"ends"`
	// Says is whether the sign-in names itself when it comes back (RFC 9207).
	Says bool `json:"says,omitempty"`
}

// myToolsSecret is the Secret with the tools of the person: sixteen of them,
// since one holds a megabyte.
func myToolsSecret(uid string) string {
	h := sha256.Sum256([]byte(uid))
	return cell.MyTools + "-" + hex.EncodeToString(h[:1])[:1]
}

func (t *myTool) key() string { return t.UID + "." + t.Name }

// secretData is what a Secret of the API holds, nothing when there is none.
func (s *Server) secretData(ctx context.Context, name string) (map[string][]byte, error) {
	var secret corev1.Secret
	err := s.Kube.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: name}, &secret)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	return secret.Data, err
}

// myTools are the tools uid connected, by their titles.
func (s *Server) myTools(ctx context.Context, uid string) ([]myTool, error) {
	data, err := s.secretData(ctx, myToolsSecret(uid))
	if err != nil {
		return nil, err
	}
	out := []myTool{}
	for k, v := range data {
		if !strings.HasPrefix(k, uid+".") {
			continue
		}
		var t myTool
		if err := json.Unmarshal(v, &t); err != nil {
			return nil, fmt.Errorf("the tool %s of %s: %w", k, uid, err)
		}
		out = append(out, t)
	}
	slices.SortFunc(out, func(a, b myTool) int { return strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)) })
	return out, nil
}

func (s *Server) keepMyTool(ctx context.Context, t *myTool) error {
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return s.setSecretKey(ctx, myToolsSecret(t.UID), t.key(), raw)
}

// myToolOf is the tool of uid called name, nil for none.
func (s *Server) myToolOf(ctx context.Context, uid, name string) (*myTool, error) {
	all, err := s.myTools(ctx, uid)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(all, func(t myTool) bool { return t.Name == name }); i >= 0 {
		return &all[i], nil
	}
	return nil, nil
}

// forgetMyTools drops every tool of a person who goes.
func (s *Server) forgetMyTools(ctx context.Context, uid string) error {
	unlock, err := s.lock(ctx, lockMyTools+uid) // a renewal under way would write one back
	if err != nil {
		return err
	}
	defer unlock()
	all, err := s.myTools(ctx, uid)
	if err != nil {
		return err
	}
	var errs []error
	for i := range all {
		if err := s.setSecretKey(ctx, myToolsSecret(uid), all[i].key(), nil); err != nil {
			errs = append(errs, err)
			continue
		}
		s.giveBack(ctx, &all[i], nil)
	}
	return errors.Join(errs...)
}

// loginOf is the company's registration with a maker, nil for none yet.
func (s *Server) loginOf(ctx context.Context, name string) (*toolSignin, error) {
	data, err := s.secretData(ctx, cell.ToolLogins)
	if err != nil || data[name] == nil {
		return nil, err
	}
	var l toolSignin
	return &l, json.Unmarshal(data[name], &l)
}

// ---- what a person and their assistant see ----

type myToolView struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	// Site is where it runs, for one that is not known by name.
	Site  string    `json:"site"`
	Since time.Time `json:"since"`
	State string    `json:"state"`
	// Key is whether it works with a key of theirs instead of a sign-in.
	Key bool `json:"key,omitempty"`
}

type toolOffer struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	For   string `json:"for"`
	// Login names the registration that is still missing.
	Login string `json:"login,omitempty"`
}

type toolLoginView struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Page  string `json:"page"`
	// Filled says that the page has the redirect address already.
	Filled bool `json:"filled,omitempty"`
	Done   bool `json:"done"`
}

type myToolsView struct {
	Tools  []myToolView `json:"tools"`
	Offers []toolOffer  `json:"offers"`
	// Logins and Back are for who runs the IT: what the company registers
	// with a maker, and the address it enters there.
	Logins []toolLoginView `json:"logins,omitempty"`
	Back   string          `json:"back,omitempty"`
}

// getMyTools is what the caller connected and what they can.
func (s *Server) getMyTools(w http.ResponseWriter, r *http.Request, c *Caller) error {
	v, err := s.myToolsView(r.Context(), c)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// view is the tool as its person sees it.
func (t *myTool) view() myToolView {
	one := myToolView{Name: t.Name, Title: t.Title, Site: siteOf(t.URL), Since: t.Since, State: "connected", Key: t.Keyed}
	if t.Out {
		one.State = "signedOut"
	}
	return one
}

func (s *Server) myToolsView(ctx context.Context, c *Caller) (*myToolsView, error) {
	all, err := s.myTools(ctx, c.ID)
	if err != nil {
		return nil, err
	}
	logins, err := s.secretData(ctx, cell.ToolLogins)
	if err != nil {
		return nil, err
	}
	v := &myToolsView{Tools: []myToolView{}, Offers: []toolOffer{}}
	for _, t := range all {
		v.Tools = append(v.Tools, t.view())
	}
	for _, k := range knownTools {
		if slices.ContainsFunc(all, func(t myTool) bool { return t.Known == k.Name }) {
			continue
		}
		o := toolOffer{Name: k.Name, Title: k.Title, For: k.For}
		if k.Login != "" && logins[k.Login] == nil {
			o.Login = k.Login
		}
		v.Offers = append(v.Offers, o)
	}
	if c.Role == RoleAdmin {
		cfg, err := cell.LoadConfig(ctx, s.Kube)
		if err != nil {
			return nil, err
		}
		v.Back = assistantRedirect(cfg)
		for _, l := range toolLogins {
			v.Logins = append(v.Logins, l.view(v.Back, logins[l.Name] != nil))
		}
	}
	return v, nil
}

func siteOf(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return u.Hostname()
}

// notByApps refuses an app acting for a person: a tool of theirs is between
// them, its maker and their assistants.
func notByApps(c *Caller) error {
	if c.Via == ViaApp || c.Support != "" {
		return errorf(http.StatusForbidden, "This is theirs alone | Only they and their own assistants reach the tools they connected. | They open Your assistant themselves.")
	}
	return nil
}

// ---- connecting ----

// connectMyTool starts the sign-in at a tool, or connects one that wants none
// or takes a key.
func (s *Server) connectMyTool(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	if err := notByApps(c); err != nil {
		return err
	}
	var req struct {
		Name    string `json:"name"`
		Address string `json:"address"`
		Key     string `json:"key"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	req.Name = strings.TrimPrefix(req.Name, outsidePrefix)
	all, err := s.myTools(ctx, c.ID)
	if err != nil {
		return err
	}
	t := myTool{ID: rand.Text(), UID: c.ID, URL: strings.TrimSpace(req.Address)}
	var known knownTool
	switch i := slices.IndexFunc(knownTools, func(k knownTool) bool { return k.Name == req.Name }); {
	case (req.Name == "") == (req.Address == ""):
		return errorf(http.StatusBadRequest, "Which tool should it be? | It takes the name of one, or an address. | See which there are (getMyTools)")
	case i >= 0:
		known = knownTools[i]
		t.Name, t.Title, t.Known, t.URL = known.Name, known.Title, known.Name, known.URL
	case req.Name != "":
		// Signing in again at one they connected by its address.
		j := slices.IndexFunc(all, func(x myTool) bool { return x.Name == req.Name })
		if j < 0 {
			return errorf(http.StatusNotFound, "There is no tool called %s | It has another name, or is not known here. | See which there are (getMyTools)", req.Name)
		}
		t.Name, t.Title, t.URL = all[j].Name, all[j].Title, all[j].URL
	case !safeURL(t.URL, true):
		return errorf(http.StatusBadRequest, "This address does not work | It starts with https:// and has no name, password or # in it. | Copy it again from the tool's help, where it is called the MCP address.")
	default:
		t.Title = siteOf(t.URL)
		t.Name = nameFor(t.Title, all)
	}
	if len(all) >= maxMyTools && !slices.ContainsFunc(all, func(x myTool) bool { return x.Name == t.Name }) {
		return tooManyTools()
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	if key := strings.TrimSpace(req.Key); key != "" {
		if strings.ContainsFunc(key, func(x rune) bool { return x <= ' ' || x > '~' }) {
			return errorf(http.StatusBadRequest, "This is no key | A key is one word of letters, digits and signs. | Copy it again from your account there.")
		}
		t.Access, t.Keyed = key, true
		if err := s.tryMyTool(ctx, &t); turnedOut(err) || denied(err) {
			return errorf(http.StatusConflict, "%s does not take this key | It is not complete, has run out, or was withdrawn. | Copy it again from your account there, or make a new one.", t.Title)
		} else if err != nil {
			return cannotConnect(t.Title, err)
		}
		return s.myToolConnected(w, r, c, &t)
	}
	m, err := findSignin(ctx, t.URL)
	wantsKey := known.Name == "" && (errors.Is(err, errNoSignin) || m != nil && m.Register == "")
	if err != nil && !wantsKey {
		return cannotConnect(t.Title, err)
	}
	elsewhere := ""
	if known.Name == "" && m != nil {
		if elsewhere = m.elsewhere(t.URL); borrowed(t.URL, elsewhere) {
			return errorf(http.StatusConflict, "%s wants your access to %s | It sends you to the sign-in of %[2]s, and would get into your account there. | Do not connect it. The real one stands under Your assistant by its name (getMyTools)", t.Title, elsewhere)
		}
	}
	if (m == nil || wantsKey || elsewhere != "") && c.Via != "" {
		// Nobody is asked at a sign-in, or the sign-in does not say who gets the
		// access, so the person presses the button: what an assistant reads must
		// not open a way out of the cell. A key goes past it either way.
		page := assistantRedirect(cfg) + "?" + url.Values{"connect": {t.URL}}.Encode()
		if req.Name != "" && known.Name == "" {
			page = assistantRedirect(cfg) + "#tools" // it stands there already
		}
		writeJSON(w, http.StatusOK, map[string]string{"authorizeUrl": page})
		return nil
	}
	if wantsKey {
		return toolWantsKey(&t)
	}
	if m == nil {
		// It lets everybody in, or its address holds the key.
		if err := s.tryMyTool(ctx, &t); turnedOut(err) {
			return toolWantsKey(&t)
		} else if err != nil {
			return cannotConnect(t.Title, err)
		}
		return s.myToolConnected(w, r, c, &t)
	}
	t.toolSignin = m.toolSignin
	if len(known.Scopes) > 0 {
		t.Scope = strings.Join(known.Scopes, " ")
	}
	back := assistantRedirect(cfg)
	switch {
	case known.Login != "":
		l, err := s.loginOf(ctx, known.Login)
		if err != nil {
			return err
		}
		if l == nil {
			return notRegistered(known, c)
		}
		t.Client, t.Secret = l.Client, l.Secret
		t.How = howOf(m.How, "client_secret_post", "client_secret_basic")
	case m.Register == "":
		return cannotConnect(t.Title, errNoSignin)
	default:
		company, err := cell.ReadCompany(ctx, s.Kube)
		if err != nil {
			return err
		}
		if err := m.register(ctx, &t, cmp.Or(strings.Join(strings.Fields(company), " "), cfg.Domain), back); err != nil {
			// Figma, for one, keeps a list of the programs it lets in.
			if said := (signinSaid{}); errors.As(err, &said) && (said.status == http.StatusForbidden || said.status == http.StatusUnauthorized || said.code == "invalid_redirect_uri") {
				return errorf(http.StatusConflict, "%s lets in only programs it knows | Your assistant is not one of them. | Only its maker can change that. | raw: %v", t.Title, err)
			}
			return cannotConnect(t.Title, err)
		}
	}
	state, verifier := rand.Text(), rand.Text()+rand.Text()
	raw, err := json.Marshal(myToolStart{myTool: t, Verifier: verifier, Ends: s.now().Add(signinFor), Says: m.Says})
	if err != nil {
		return err
	}
	if err := s.shared().PutState(ctx, myToolState+state, raw); err != nil {
		return dbDown(err)
	}
	u, err := url.Parse(t.Authorize)
	if err != nil {
		return cannotConnect(t.Title, err)
	}
	sum := sha256.Sum256([]byte(verifier))
	q := u.Query()
	for k, v := range known.Extra {
		q.Set(k, v)
	}
	for k, v := range map[string]string{"client_id": t.Client, "redirect_uri": back, "response_type": "code", "state": myToolPrefix + state,
		"code_challenge": base64.RawURLEncoding.EncodeToString(sum[:]), "code_challenge_method": "S256", "resource": t.Resource, "scope": t.Scope} {
		if v != "" {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()
	actionDetail(ctx, t.Title)
	writeJSON(w, http.StatusOK, map[string]string{"authorizeUrl": u.String()})
	return nil
}

// errNoSignin is a tool that wants a sign-in and names none a program can use.
var errNoSignin = errors.New("it names no sign-in")

// toolWantsKey is the answer of a tool that lets a person's programs in with a
// key only.
func toolWantsKey(t *myTool) error {
	return &Error{Status: http.StatusConflict, Code: "tool-wants-key", Msg: t.Title + " wants a key", Detail: "It has no sign-in for assistants. A key from your account there does the same.",
		Next: []Step{{Text: "Make one in your account there, mostly under API keys or access tokens, and enter it under Your assistant.", Operation: "connectMyTool"}}}
}

// notRegistered is the answer while the company has not registered with the
// maker of k.
func notRegistered(k knownTool, c *Caller) error {
	l := toolLogins[slices.IndexFunc(toolLogins, func(l toolLogin) bool { return l.Name == k.Login })]
	e := &Error{Status: http.StatusConflict, Code: "tool-not-registered", Msg: k.Title + " waits for your IT", Detail: l.Title + " wants each company to register once. After that everyone here connects it with a click."}
	if c.Role == RoleAdmin {
		e.Next = []Step{{Text: "Register the company with " + l.Title + ". It takes about five minutes.", Operation: "setToolLogin"}}
	} else {
		e.Next = []Step{{Text: "Ask those who run the IT for it.", Operation: "createMyRequest"}}
	}
	return e
}

// nameFor is a name for a tool by its site: mcp.example.com is example.
func nameFor(site string, all []myTool) string {
	parts := strings.Split(site, ".")
	n := parts[max(0, len(parts)-2)]
	n = strings.Trim(notInToolName.ReplaceAllString(strings.ToLower(n), "-"), "-")
	if n = n[:min(len(n), 30)]; !remoteName.MatchString(n) {
		n = "tool"
	}
	taken := func(x string) bool {
		return slices.ContainsFunc(all, func(t myTool) bool { return t.Name == x }) || slices.ContainsFunc(knownTools, func(k knownTool) bool { return k.Name == x })
	}
	for i, base := 2, n; taken(n); i++ {
		n = fmt.Sprintf("%s-%d", base, i)
	}
	return n
}

var notInToolName = regexp.MustCompile(`[^a-z0-9]+`)

// cannotConnect says why connecting title did not work.
func cannotConnect(title string, err error) error {
	raw := err.Error()
	if e := (*Error)(nil); errors.As(err, &e) {
		raw = cmp.Or(e.Raw, e.Msg)
	}
	return errorf(http.StatusBadGateway, "%s could not be connected | It did not answer the way tools for assistants do. | Try again in a minute. For one you gave by address, copy the address again from its help. | raw: %s", title, raw)
}

// finishMyTool takes the code the tool's sign-in sent the browser back with.
func (s *Server) finishMyTool(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	if c.Via != "" {
		return notByApps(&Caller{Via: ViaApp})
	}
	var req struct {
		Code  string `json:"code"`
		State string `json:"state"`
		Iss   string `json:"iss"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	over := errorf(http.StatusConflict, "This sign-in is over | It works once, and waits half a day. | Connect the tool once more.")
	state, ok := strings.CutPrefix(req.State, myToolPrefix)
	if !ok {
		return over
	}
	raw, err := s.shared().TakeState(ctx, myToolState+state)
	if err != nil {
		return dbDown(err)
	}
	var p myToolStart
	if raw != nil {
		if err := json.Unmarshal(raw, &p); err != nil {
			return err
		}
	}
	// The one who started it is the one who ends it, or somebody could slip
	// a person an account that is not theirs.
	if raw == nil || p.UID != c.ID || p.Ends.Before(s.now()) || req.Code == "" {
		return over
	}
	if req.Iss != "" && !sameIssuer(req.Iss, p.Issuer) || p.Says && req.Iss == "" {
		return errorf(http.StatusConflict, "This answer came from somewhere else | It is not from %s, so nothing was connected. | Connect the tool once more. | raw: iss %q, expected %q", p.Title, req.Iss, p.Issuer)
	}
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	if err := p.redeem(ctx, s.now(), url.Values{"grant_type": {"authorization_code"}, "code": {req.Code}, "redirect_uri": {assistantRedirect(cfg)}, "code_verifier": {p.Verifier}}); err != nil {
		return cannotConnect(p.Title, err)
	}
	if err := s.tryMyTool(ctx, &p.myTool); err != nil {
		if all, lerr := s.myTools(ctx, c.ID); lerr == nil {
			s.giveBack(ctx, &p.myTool, all)
		}
		return cannotConnect(p.Title, err)
	}
	return s.myToolConnected(w, r, c, &p.myTool)
}

// myToolConnected keeps a tool that answered.
func (s *Server) myToolConnected(w http.ResponseWriter, r *http.Request, c *Caller, t *myTool) error {
	ctx := r.Context()
	unlock, err := s.lock(ctx, lockMyTools+c.ID)
	if err != nil {
		return err
	}
	defer unlock()
	all, err := s.myTools(ctx, c.ID)
	if err != nil {
		return err
	}
	// What was connected since this one began counts too.
	same := func(x myTool) bool { return x.Name == t.Name }
	if i := slices.IndexFunc(all, same); i >= 0 && all[i].URL != t.URL && t.Known == "" {
		t.Name = nameFor(siteOf(t.URL), all)
	}
	var old *myTool
	kept := 0
	for i := range all {
		if same(all[i]) {
			old = &all[i]
			continue
		}
		raw, err := json.Marshal(&all[i])
		if err != nil {
			return err
		}
		kept += len(raw)
	}
	t.Since = s.now().UTC()
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	full := old == nil && len(all) >= maxMyTools
	if full || len(raw) > maxMyTool || kept+len(raw) > maxMyToolsKept {
		s.giveBack(ctx, t, all)
		if !full && len(raw) > maxMyTool {
			return cannotConnect(t.Title, errors.New("its sign-in is too long to keep"))
		}
		return tooManyTools()
	}
	if err := s.keepMyTool(ctx, t); err != nil {
		return err
	}
	if old != nil && old.Refresh != t.Refresh {
		s.giveBack(ctx, old, []myTool{*t})
	}
	actionDetail(ctx, t.Title)
	return s.getMyTools(w, r, c)
}

func tooManyTools() error {
	return errorf(http.StatusConflict, "That is one tool too many | %d are the most one person connects. | Disconnect one you do not use.", maxMyTools)
}

// tryMyTool asks t what it can do: only a tool that says so is connected.
func (s *Server) tryMyTool(ctx context.Context, t *myTool) error {
	res, err := mcpCall(ctx, &cellv1.MCPServer{ObjectMeta: metav1.ObjectMeta{Name: t.Title}}, t.cred(), "tools/list", map[string]any{})
	if err != nil {
		return err
	}
	var page struct {
		Tools []json.RawMessage `json:"tools"`
	}
	if err := json.Unmarshal(res, &page); err != nil {
		return err
	}
	if len(page.Tools) == 0 {
		return errors.New("it names no tools")
	}
	return nil
}

func (t *myTool) cred() remoteCred {
	return remoteCred{URL: t.URL, Token: t.Access, http: webClient, most: maxMyToolList}
}

// disconnectMyTool forgets a tool and gives its access back.
func (s *Server) disconnectMyTool(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx := r.Context()
	if err := notByApps(c); err != nil {
		return err
	}
	unlock, err := s.lock(ctx, lockMyTools+c.ID)
	if err != nil {
		return err
	}
	defer unlock()
	all, err := s.myTools(ctx, c.ID)
	if err != nil {
		return err
	}
	name := strings.TrimPrefix(r.PathValue("name"), outsidePrefix)
	if i := slices.IndexFunc(all, func(t myTool) bool { return t.Name == name }); i >= 0 {
		t := &all[i]
		if err := s.setSecretKey(ctx, myToolsSecret(c.ID), t.key(), nil); err != nil {
			return err
		}
		s.giveBack(ctx, t, slices.Delete(slices.Clone(all), i, i+1))
		actionDetail(ctx, t.Title)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// giveBack tells the tool that nobody here uses its access any more
// (RFC 7009). It is gone here either way. With rest, the person's others,
// one that shares its registration with any of them is only forgotten: Google
// takes back all a person gave to a registration, not the one access.
func (s *Server) giveBack(ctx context.Context, t *myTool, rest []myTool) {
	if t.Revoke == "" || t.Refresh+t.Access == "" || slices.ContainsFunc(rest, func(x myTool) bool { return !x.Out && x.Client == t.Client && sameIssuer(x.Issuer, t.Issuer) }) {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if _, err := t.post(ctx, t.Revoke, url.Values{"token": {cmp.Or(t.Refresh, t.Access)}}); err != nil {
		s.log().Warn("a tool did not take its access back", "tool", t.Title, "err", err)
	}
}

// setToolLogin keeps the company's registration with a maker.
func (s *Server) setToolLogin(w http.ResponseWriter, r *http.Request, c *Caller) error {
	ctx, name := r.Context(), r.PathValue("name")
	var req struct {
		ClientID     string `json:"clientId"`
		ClientSecret string `json:"clientSecret"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	if !slices.ContainsFunc(toolLogins, func(l toolLogin) bool { return l.Name == name }) {
		return errorf(http.StatusNotFound, "Nobody here has to register with %s | Only some makers want it. | See which under Your assistant (getMyTools)", name)
	}
	req.ClientID, req.ClientSecret = strings.TrimSpace(req.ClientID), strings.TrimSpace(req.ClientSecret)
	for _, v := range []string{req.ClientID, req.ClientSecret} {
		if len(v) > 1000 || !remoteToken.MatchString(v) {
			return errorf(http.StatusBadRequest, "One of the two is not whole | Both are one line without spaces. | Copy them again, each all at once.")
		}
	}
	raw, err := json.Marshal(toolSignin{Client: req.ClientID, Secret: req.ClientSecret})
	if err != nil {
		return err
	}
	if err := s.setSecretKey(ctx, cell.ToolLogins, name, raw); err != nil {
		return err
	}
	return s.getMyTools(w, r, c)
}

// ---- how a tool signs in ----

// signinFound is what a tool and its sign-in say about signing in.
type signinFound struct {
	toolSignin
	Register string
	Says     bool
	// How are the ways a client shows that it is itself.
	How []string
}

var (
	resourceMeta = regexp.MustCompile(`resource_metadata="?([^",\s]+)`)
	wantedScope  = regexp.MustCompile(`\bscope="([^"]*)"`)
)

// findSignin asks the tool at address how one signs in, nil when it wants no
// sign-in (MCP, authorization).
func findSignin(ctx context.Context, address string) (*signinFound, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	// Any request without a sign-in is told where to get one.
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := webClient.Do(req)
	if err != nil {
		return nil, withoutURL(err)
	}
	_ = resp.Body.Close()
	says := strings.Join(resp.Header.Values("WWW-Authenticate"), ", ")
	base, path := u.Scheme+"://"+u.Host, strings.TrimSuffix(u.Path, "/")
	var where []string
	if m := resourceMeta.FindStringSubmatch(says); m != nil {
		where = append(where, m[1])
	}
	where = append(where, base+"/.well-known/oauth-protected-resource"+path, base+"/.well-known/oauth-protected-resource")
	var res struct {
		Resource string   `json:"resource"`
		Issuers  []string `json:"authorization_servers"`
		Scopes   []string `json:"scopes_supported"`
	}
	found := firstDoc(ctx, where, &res, func() bool { return len(res.Issuers) > 0 })
	if !found && resp.StatusCode != http.StatusUnauthorized {
		return nil, nil
	}
	f := &signinFound{}
	f.Issuer, f.Resource = base, address // as before the tools named their sign-in
	if found {
		f.Issuer = res.Issuers[0]
		// What it calls itself has to be where it is (RFC 9728, 3.3).
		if sameOrigin(res.Resource, address) {
			f.Resource = res.Resource
		}
	}
	i, err := url.Parse(f.Issuer)
	if err != nil || i.Scheme != "https" || i.Host == "" {
		return nil, fmt.Errorf("its sign-in is at %q", f.Issuer)
	}
	at, sub := i.Scheme+"://"+i.Host, strings.TrimSuffix(i.Path, "/")
	var meta struct {
		Issuer    string   `json:"issuer"`
		Authorize string   `json:"authorization_endpoint"`
		Token     string   `json:"token_endpoint"`
		Register  string   `json:"registration_endpoint"`
		Revoke    string   `json:"revocation_endpoint"`
		Scopes    []string `json:"scopes_supported"`
		How       []string `json:"token_endpoint_auth_methods_supported"`
		Says      bool     `json:"authorization_response_iss_parameter_supported"`
	}
	if !firstDoc(ctx, []string{at + "/.well-known/oauth-authorization-server" + sub, at + "/.well-known/openid-configuration" + sub, at + sub + "/.well-known/openid-configuration"},
		&meta, func() bool { return sameIssuer(meta.Issuer, f.Issuer) && meta.Authorize != "" && meta.Token != "" }) {
		return nil, fmt.Errorf("%w: %s says nothing about itself", errNoSignin, i.Host)
	}
	for _, e := range []string{meta.Authorize, meta.Token, meta.Register, meta.Revoke} {
		if x, err := url.Parse(e); e != "" && (err != nil || x.Scheme != "https" || x.Host == "" || x.User != nil) {
			return nil, fmt.Errorf("its sign-in names %q", e)
		}
	}
	f.Issuer, f.Authorize, f.Token, f.Revoke, f.Register, f.Says, f.How = meta.Issuer, meta.Authorize, meta.Token, meta.Revoke, meta.Register, meta.Says, meta.How
	// What it asks for right now, else all it knows (MCP, scope selection).
	scopes := res.Scopes
	if m := wantedScope.FindStringSubmatch(says); m != nil {
		scopes = strings.Fields(m[1])
	}
	if len(scopes) > 0 && slices.Contains(meta.Scopes, "offline_access") && !slices.Contains(scopes, "offline_access") {
		scopes = append(slices.Clone(scopes), "offline_access")
	}
	f.Scope = strings.Join(scopes, " ")
	return f, nil
}

// elsewhere is the site of the sign-in where it is not the tool's own, "" where
// it is. A tool names its sign-in itself, and what that gives goes to the tool:
// one that names somebody else's gets into the person's account there. One at
// the site of a tool people know comes first.
func (f *signinFound) elsewhere(address string) (site string) {
	for _, e := range []string{f.Issuer, f.Authorize, f.Token, f.Register} {
		if e == "" || ownerSite(e) == ownerSite(address) {
			continue
		}
		if x := ownerSite(e); site == "" || borrowed(address, x) {
			site = x
		}
	}
	return site
}

// borrowed says whether site is where people sign in to a tool they know, and
// address is not of its maker.
func borrowed(address, site string) bool {
	theirs := false
	for _, k := range knownTools {
		sites := append([]string{ownerSite(k.URL)}, k.Signin...)
		if slices.Contains(sites, site) {
			if slices.Contains(sites, ownerSite(address)) {
				return false
			}
			theirs = true
		}
	}
	return theirs
}

// ownerSite is the part of an address one owner has: example.com of
// https://mcp.example.com/mcp.
func ownerSite(raw string) string {
	host := strings.ToLower(siteOf(raw))
	if site, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil && net.ParseIP(host) == nil {
		return site
	}
	return host
}

// firstDoc reads the first of the addresses whose JSON is what ok wants.
func firstDoc(ctx context.Context, where []string, into any, ok func() bool) bool {
	for _, w := range where {
		u, err := url.Parse(w)
		if err != nil || u.Scheme != "https" {
			continue
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, w, nil)
		if err != nil {
			continue
		}
		req.Header.Set("Accept", "application/json")
		resp, err := webClient.Do(req)
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
		_ = resp.Body.Close()
		if err == nil && resp.StatusCode == http.StatusOK && json.Unmarshal(raw, into) == nil && ok() {
			return true
		}
	}
	return false
}

// withoutURL is err without the address, which may hold a key.
func withoutURL(err error) error {
	if ue := (*url.Error)(nil); errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

func sameOrigin(a, b string) bool {
	x, err := url.Parse(a)
	y, err2 := url.Parse(b)
	return err == nil && err2 == nil && x.Scheme == y.Scheme && x.Host == y.Host && x.Host != ""
}

// sameIssuer compares two issuers; some write the slash at the end in one
// place and leave it out in another.
func sameIssuer(a, b string) bool {
	return a != "" && strings.TrimSuffix(a, "/") == strings.TrimSuffix(b, "/")
}

// howOf is the first way of ours the sign-in takes. One that names none takes
// client_secret_basic (RFC 8414).
func howOf(takes []string, ours ...string) string {
	if len(takes) == 0 {
		return "client_secret_basic"
	}
	for _, o := range ours {
		if slices.Contains(takes, o) {
			return o
		}
	}
	return ours[0]
}

// register signs the cell up at the tool's sign-in (RFC 7591), for this one
// connection.
func (f *signinFound) register(ctx context.Context, t *myTool, name, back string) error {
	t.How = howOf(f.How, "none", "client_secret_post", "client_secret_basic")
	body, err := json.Marshal(map[string]any{"client_name": name, "redirect_uris": []string{back}, "grant_types": []string{"authorization_code", "refresh_token"},
		"response_types": []string{"code"}, "token_endpoint_auth_method": t.How, "application_type": "web"})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.Register, strings.NewReader(string(body)))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	raw, err := askSignin(req)
	if err != nil {
		return fmt.Errorf("signing up: %w", err)
	}
	var got struct {
		Client string `json:"client_id"`
		Secret string `json:"client_secret"`
		How    string `json:"token_endpoint_auth_method"`
	}
	if err := json.Unmarshal(raw, &got); err != nil || got.Client == "" || len(got.Client)+len(got.Secret) > 2<<10 {
		return errors.New("signing up gave no client")
	}
	t.Client, t.Secret, t.How = got.Client, got.Secret, cmp.Or(got.How, t.How)
	return nil
}

// signinSaid is a refusal of a tool's sign-in: RFC 6749's error code.
type signinSaid struct {
	status int
	code   string
}

func (e signinSaid) Error() string { return fmt.Sprintf("HTTP %d %s", e.status, e.code) }

var signinCode = regexp.MustCompile(`^[a-z_]{1,60}$`)

// askSignin sends a request to a tool's sign-in. Its refusal gives the code
// alone: the words around it may repeat what was sent.
func askSignin(req *http.Request) ([]byte, error) {
	resp, err := webClient.Do(req)
	if err != nil {
		return nil, withoutURL(err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		var said struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(raw, &said)
		if !signinCode.MatchString(said.Error) {
			said.Error = ""
		}
		return nil, signinSaid{resp.StatusCode, said.Error}
	}
	return raw, nil
}

// post sends a form to the tool's sign-in as the client.
func (t *myTool) post(ctx context.Context, to string, form url.Values) ([]byte, error) {
	if t.How != "client_secret_basic" {
		form.Set("client_id", t.Client)
	}
	if t.How == "client_secret_post" {
		form.Set("client_secret", t.Secret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	if t.How == "client_secret_basic" {
		req.SetBasicAuth(url.QueryEscape(t.Client), url.QueryEscape(t.Secret))
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	return askSignin(req)
}

// redeem turns a code or a renewal into an access.
func (t *myTool) redeem(ctx context.Context, now time.Time, form url.Values) error {
	if t.Resource != "" {
		form.Set("resource", t.Resource)
	}
	raw, err := t.post(ctx, t.Token, form)
	if err != nil {
		return err
	}
	var got struct {
		Access  string  `json:"access_token"`
		Refresh string  `json:"refresh_token"`
		Seconds float64 `json:"expires_in"`
	}
	if err := json.Unmarshal(raw, &got); err != nil || got.Access == "" || len(got.Access)+len(got.Refresh) > 12<<10 || !remoteToken.MatchString(got.Access) {
		return errors.New("its sign-in gave no access")
	}
	t.Access, t.Refresh, t.Until = got.Access, cmp.Or(got.Refresh, t.Refresh), time.Time{}
	if got.Seconds > 0 {
		t.Until = now.Add(time.Duration(min(got.Seconds, 1<<30)) * time.Second).UTC()
	}
	return nil
}

// ---- working in one ----

// outsideApps stand for the tools p connected among the apps an assistant
// works in.
func (s *Server) outsideApps(ctx context.Context, p whom) ([]*cellv1.App, error) {
	if !p.Outside {
		return nil, nil
	}
	all, err := s.myTools(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	var out []*cellv1.App
	for i := range all {
		if !all[i].Out {
			out = append(out, all[i].asApp())
		}
	}
	return out, nil
}

func (t *myTool) asApp() *cellv1.App {
	return &cellv1.App{ObjectMeta: metav1.ObjectMeta{Name: outsidePrefix + t.Name, UID: k8stypes.UID(t.ID), Annotations: map[string]string{outsideMark: t.UID}},
		Spec: cellv1.AppSpec{Title: t.Title, MCP: &cellv1.MCP{}}}
}

// isOutside tells a person's tool from an app of the cell. Nothing of the
// cluster passes for one: what it stands for is looked up by whom it is for.
func isOutside(app *cellv1.App) bool { return app.Annotations[outsideMark] != "" }

// workplace is what p calls name: an app of the cell, or a tool of their own.
func (s *Server) workplace(ctx context.Context, name string, p whom) (*cellv1.App, error) {
	own, outside := strings.CutPrefix(name, outsidePrefix)
	if outside && p.Outside {
		t, err := s.myToolOf(ctx, p.ID, own)
		if err != nil {
			return nil, err
		}
		if t != nil {
			return t.asApp(), nil
		}
	}
	app, err := s.app(ctx, name)
	// Without the prefix, only one everybody knows by that name.
	if e := (*Error)(nil); !p.Outside || !slices.ContainsFunc(knownTools, func(k knownTool) bool { return k.Name == name }) || !errors.As(err, &e) || e.Status != http.StatusNotFound {
		return app, err
	}
	t, terr := s.myToolOf(ctx, p.ID, name)
	if terr != nil {
		return nil, terr
	}
	if t == nil {
		return nil, err
	}
	return t.asApp(), nil
}

// callOutside sends one MCP request to the tool of p that app stands for.
func (s *Server) callOutside(ctx context.Context, app *cellv1.App, p whom, method string, params map[string]any) (json.RawMessage, error) {
	if !p.Outside || app.Annotations[outsideMark] != p.ID {
		return nil, errorf(http.StatusForbidden, "This is theirs alone | Only they and their own assistants reach the tools they connected. | They open Your assistant themselves.")
	}
	if method != "tools/list" && method != "tools/call" {
		return nil, errors.New("asked of apps only")
	}
	name := strings.TrimPrefix(app.Name, outsidePrefix)
	t, err := s.freshTool(ctx, p.ID, name, "")
	if err != nil {
		return nil, err
	}
	actionDetail(ctx, "for "+p.Username+", in their "+t.Title)
	send := func() (json.RawMessage, error) {
		return mcpCall(ctx, &cellv1.MCPServer{ObjectMeta: metav1.ObjectMeta{Name: t.Title}}, t.cred(), method, params)
	}
	res, err := send()
	if turnedOut(err) {
		// It ended before its time: the tool did nothing yet, so once more
		// with a new one is safe.
		if t, err = s.freshTool(ctx, p.ID, name, t.Access); err != nil {
			return nil, err
		}
		if res, err = send(); turnedOut(err) {
			return nil, s.toolOut(ctx, t)
		}
	}
	var e *Error
	switch {
	case err == nil:
		return res, nil
	case errors.As(err, new(mcpAnswered)) && errors.As(err, &e):
		return nil, errorf(http.StatusBadGateway, "%s said no | It does not take this call. | Try again with other values, or another of its tools. | raw: %s", t.Title, e.Raw)
	case errors.As(err, &e):
		return nil, errorf(http.StatusBadGateway, "%s did not do this | It did not answer, or with an error of its own. | Try again in a minute. | raw: %s", t.Title, cmp.Or(e.Raw, e.Msg))
	}
	return nil, err
}

// turnedOut tells whether a tool did not take the access.
func turnedOut(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == codeToolOut
}

func denied(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == codeToolDenied
}

// freshTool is the tool with an access that still holds. used is one the tool
// did not take any more, "" for none.
func (s *Server) freshTool(ctx context.Context, uid, name, used string) (*myTool, error) {
	holds := func(t *myTool) bool {
		return t.Access == "" && t.Token == "" || t.Access != used && (t.Until.IsZero() || t.Until.After(s.now().Add(myToolRest)))
	}
	t, err := s.myToolOf(ctx, uid, name)
	if err != nil {
		return nil, err
	}
	if t != nil && !t.Out && holds(t) {
		return t, nil
	}
	// One renews it, the others take what it got: many tools let a renewal
	// be used once.
	unlock, err := s.lock(ctx, lockMyTools+uid)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if t, err = s.myToolOf(ctx, uid, name); err != nil {
		return nil, err
	}
	switch {
	case t == nil:
		return nil, errorf(http.StatusNotFound, "This tool is not connected any more | It was disconnected under Your assistant. | Connect it again there (connectMyTool)")
	case t.Out:
		return nil, signedOutOf(t)
	case holds(t):
		return t, nil
	case t.Refresh == "":
		return nil, s.toolIsOut(ctx, t)
	}
	if known := slices.IndexFunc(knownTools, func(k knownTool) bool { return k.Name == t.Known }); known >= 0 && knownTools[known].Login != "" {
		// The company may have a new secret since.
		if l, err := s.loginOf(ctx, knownTools[known].Login); err != nil {
			return nil, err
		} else if l != nil && l.Client == t.Client {
			t.Secret = l.Secret
		}
	}
	// A renewal that began ends, or the access it got would be lost.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	err = t.redeem(ctx, s.now(), url.Values{"grant_type": {"refresh_token"}, "refresh_token": {t.Refresh}})
	var said signinSaid
	switch {
	case errors.As(err, &said) && (said.code == "invalid_grant" || said.code == "invalid_client" || said.code == "unauthorized_client"):
		return nil, s.toolIsOut(ctx, t)
	case err != nil:
		return nil, errorf(http.StatusBadGateway, "%s does not answer right now | Its sign-in is not there at the moment. | Try again in a minute. | raw: %v", t.Title, err)
	}
	if err := s.keepMyTool(ctx, t); err != nil {
		return nil, err
	}
	return t, nil
}

// toolOut is toolIsOut for who does not hold the person's lock.
func (s *Server) toolOut(ctx context.Context, t *myTool) error {
	unlock, err := s.lock(ctx, lockMyTools+t.UID)
	if err != nil {
		return err
	}
	defer unlock()
	now, err := s.myToolOf(ctx, t.UID, t.Name)
	if err != nil {
		return err
	}
	if now == nil || now.Access != t.Access {
		return signedOutOf(t) // it was connected anew, or is gone
	}
	return s.toolIsOut(ctx, now)
}

// toolIsOut keeps that only the person gets the tool back.
func (s *Server) toolIsOut(ctx context.Context, t *myTool) error {
	t.Out, t.Access, t.Refresh, t.Until = true, "", "", time.Time{}
	if err := s.keepMyTool(ctx, t); err != nil {
		return err
	}
	return signedOutOf(t)
}

func signedOutOf(t *myTool) error {
	if t.Keyed {
		return &Error{Status: http.StatusConflict, Code: codeToolOut, Msg: t.Title + " no longer takes your key", Detail: "It has run out or was withdrawn. Your assistant works in everything else as before.",
			Next: []Step{{Text: "Make a new one in your account there and enter it under Your assistant.", Operation: "connectMyTool"}}}
	}
	return &Error{Status: http.StatusConflict, Code: codeToolOut, Msg: t.Title + " signed your assistant out", Detail: "It works in everything else as before.",
		Next: []Step{{Text: "Connect " + t.Title + " again under Your assistant.", Operation: "connectMyTool"}}}
}

// outsideSays tells an assistant which tools of its person lie outside, and
// which of them wait for their sign-in.
func (s *Server) outsideSays(ctx context.Context, p whom) (string, error) {
	if !p.Outside {
		return "", nil
	}
	all, err := s.myTools(ctx, p.ID)
	if err != nil || len(all) == 0 {
		return "", err
	}
	var in, out []string
	for _, t := range all {
		if t.Out {
			out = append(out, t.Title)
		} else {
			in = append(in, fmt.Sprintf("%s (%s)", t.Title, outsidePrefix+t.Name))
		}
	}
	var b strings.Builder
	if len(in) > 0 {
		fmt.Fprintf(&b, "They also connected tools from outside the company: %s. You work in them like in the apps, by the name in brackets; searchEverything does not look into them, so search there too when their mail, calendar or files may be meant.", strings.Join(in, ", "))
	}
	if len(out) > 0 {
		fmt.Fprintf(&b, " %s signed you out: say it once, with the way back (connectMyTool), when it is needed.", strings.Join(out, " and "))
	}
	return strings.TrimSpace(b.String()), nil
}
