package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
	"github.com/eigen-hq/eigen-platform/internal/oci"
)

// Someone with an account at several companies switches between them in
// their settings (E-1420). Each company has a platform and accounts of its
// own; here is only the person's list of where else to go.

// companyPatience is how long another platform gets to answer.
const companyPatience = 8 * time.Second

// myCompany is one of them, with where its pages are.
type myCompany struct {
	Name    string `json:"name"`
	Domain  string `json:"domain"`
	Start   string `json:"start"`
	Console string `json:"console"`
}

type myCompanies struct {
	Here  myCompany   `json:"here"`
	Items []myCompany `json:"items"`
}

func companyView(c cell.OtherCompany) myCompany {
	v := myCompany{Name: c.Name, Domain: c.Domain, Start: "https://start." + c.Domain + "/", Console: "https://console." + c.Domain + "/"}
	if v.Name == "" {
		v.Name = c.Domain
	}
	return v
}

func (s *Server) viewCompanies(ctx context.Context, u *keycloak.User) (myCompanies, error) {
	name, err := cell.ReadCompany(ctx, s.Kube)
	if err != nil {
		return myCompanies{}, err
	}
	v := myCompanies{Here: companyView(cell.OtherCompany{Name: name, Domain: s.Domain}), Items: []myCompany{}}
	for _, c := range u.Companies {
		v.Items = append(v.Items, companyView(c))
	}
	return v, nil
}

// withCompanies is the caller's own account. No app gets to know where else
// somebody works, and none puts an address there they would trust.
func (s *Server) withCompanies(r *http.Request, c *Caller) (*keycloak.User, error) {
	if c.Via == ViaApp {
		return nil, errorf(http.StatusForbidden, "An app does not get this list | Where else somebody has an account is only for them. | Open your settings to switch or to change it.")
	}
	return s.self(r, c)
}

func (s *Server) listMyCompanies(w http.ResponseWriter, r *http.Request, c *Caller) error {
	u, err := s.withCompanies(r, c)
	if err != nil {
		return err
	}
	v, err := s.viewCompanies(r.Context(), u)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// addMyCompany puts another company on the caller's list, once a platform
// like this one answers at its address: a typo, or a page that only looks
// like a sign-in, does not become a button one trusts. Adding one again
// reads its name anew.
func (s *Server) addMyCompany(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Address string `json:"address"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	u, err := s.withCompanies(r, c)
	if err != nil {
		return err
	}
	domains := companyDomains(req.Address)
	if len(domains) == 0 {
		return coded("no-company-address", errorf(http.StatusBadRequest, "That does not look like an address | It is what stands at the top of the browser when you work there, such as start.example.com. | Copy it from there and paste it here."))
	}
	if slices.Contains(domains, s.Domain) {
		return coded("own-company", errorf(http.StatusConflict, "That is the company you are in | You are signed in here already. | Enter the address of the other one."))
	}
	found, err := s.findCompany(r.Context(), domains)
	if err != nil {
		return err
	}
	list := slices.Clone(u.Companies)
	if i := slices.IndexFunc(list, func(o cell.OtherCompany) bool { return o.Domain == found.Domain }); i >= 0 {
		list[i] = found
	} else if len(list) >= cell.MaxOtherCompanies {
		return coded("too-many-companies", errorf(http.StatusConflict, "Your list is full | It holds %d companies. | Take one off that you no longer need, then add this one (removeMyCompany)", cell.MaxOtherCompanies))
	} else {
		list = append(list, found)
	}
	return s.keepCompanies(w, r, c, list)
}

// removeMyCompany takes one off the list. The account there stays.
func (s *Server) removeMyCompany(w http.ResponseWriter, r *http.Request, c *Caller) error {
	u, err := s.withCompanies(r, c)
	if err != nil {
		return err
	}
	domain := strings.ToLower(r.PathValue("domain"))
	list := slices.DeleteFunc(slices.Clone(u.Companies), func(o cell.OtherCompany) bool { return o.Domain == domain })
	if len(list) == len(u.Companies) {
		return errorf(http.StatusNotFound, "This company is not on your list | Maybe it was taken off already. | See which ones are (listMyCompanies)")
	}
	return s.keepCompanies(w, r, c, list)
}

func (s *Server) keepCompanies(w http.ResponseWriter, r *http.Request, c *Caller, list []cell.OtherCompany) error {
	u, err := s.Identity.SetCompanies(r.Context(), c.Username, list)
	if err != nil {
		return identityError(err)
	}
	v, err := s.viewCompanies(r.Context(), &u)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// findCompany asks the domains in turn and answers the first that is a
// platform like this one, with the name it gives its company.
func (s *Server) findCompany(ctx context.Context, domains []string) (cell.OtherCompany, error) {
	var errs []error
	answered := false
	for _, d := range domains {
		l, spoke, err := s.askCompany(ctx, d)
		if err == nil {
			// It is another company's word: one that does not pass as a name is none.
			name, why := cell.CompanyName(l.Company)
			if why != "" {
				name = ""
			}
			return cell.OtherCompany{Name: name, Domain: d}, nil
		}
		answered = answered || spoke
		errs = append(errs, fmt.Errorf("%s: %w", d, err))
	}
	at, raw := domains[0], errors.Join(errs...)
	if answered {
		return cell.OtherCompany{}, coded("no-company-there", errorf(http.StatusUnprocessableEntity, "There is no platform like this one at %s | Something answers there, but it is no sign-in like the one here. Do not enter your password there. | Compare the address with the one in your invitation. | raw: %v", at, raw))
	}
	return cell.OtherCompany{}, coded("company-away", errorf(http.StatusUnprocessableEntity, "I do not reach %s | Either there is a typo in it, or it is away right now, or it only opens inside that company's own network. | Compare the address with the one in your invitation. | Try again in a few minutes. | raw: %v", at, raw))
}

// askCompany reads the public sign-in answer of the platform at a domain.
// Whoever serves it must own the start page's host there, and its answer
// must be about that very host. spoke is whether anything answered.
func (s *Server) askCompany(ctx context.Context, domain string) (l Login, spoke bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, companyPatience)
	defer cancel()
	start := "https://start." + domain + "/"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, start+"v0/login", nil)
	if err != nil {
		return l, false, err
	}
	resp, err := s.otherCompanies().Do(req)
	if err != nil {
		return l, false, err
	}
	defer func() { _ = resp.Body.Close() }()
	// Its identity restarts: a platform nonetheless, only not now.
	if resp.StatusCode == http.StatusServiceUnavailable {
		return l, false, errors.New(resp.Status)
	}
	if resp.StatusCode != http.StatusOK {
		return l, true, errors.New(resp.Status)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&l); err != nil {
		return l, true, err
	}
	at, err := url.Parse(l.AuthorizationEndpoint)
	if err != nil || l.ClientID != keycloak.StartClient || l.RedirectURI != start || at.Scheme != "https" || !strings.HasSuffix(at.Host, "."+domain) {
		return l, true, errors.New("the answer is not that of a start page at this address")
	}
	return l, true, nil
}

// otherCompanies reaches public addresses only, so nobody looks around in
// the cell's own network with it, and follows no redirect.
func (s *Server) otherCompanies() *http.Client {
	if s.Companies != nil {
		return s.Companies
	}
	c := oci.SafeClient()
	c.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return c
}

// ownPages are the hosts a platform's own pages have below its domain.
var ownPages = map[string]bool{"start": true, "assistant": true, "console": true, "auth": true, "api": true, "mcp": true}

var companyHost = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]*[a-z0-9]$`)

// companyDomains are the domains a platform may have whose address somebody
// pasted, the likeliest first: any of its pages or apps, the bare domain,
// or a mail address there.
func companyDomains(address string) []string {
	a := strings.TrimSpace(address)
	if i := strings.Index(a, "://"); i >= 0 {
		a = a[i+3:]
	}
	if i := strings.IndexAny(a, "/?#"); i >= 0 {
		a = a[:i]
	}
	a = a[strings.LastIndex(a, "@")+1:]
	a, _, _ = strings.Cut(a, ":")
	host, err := idna.Lookup.ToASCII(strings.Trim(a, ". "))
	if err != nil || len(host) > 240 || !companyHost.MatchString(host) {
		return nil
	}
	first, rest, _ := strings.Cut(host, ".")
	// Nobody's platform is at "com" or "co.uk".
	if _, err := publicsuffix.EffectiveTLDPlusOne(rest); err != nil {
		return []string{host}
	}
	if ownPages[first] {
		return []string{rest}
	}
	return []string{host, rest}
}

// coded is e with a code of its own.
func coded(code string, e *Error) *Error {
	e.Code = code
	return e
}
