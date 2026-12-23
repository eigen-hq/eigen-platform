package v1alpha1

import (
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

// Where a call or a command inside an app goes outside the cell (E-862): the
// mail addresses and links it hands the app to write to or to open. A text
// that merely holds one, such as a page with a link in it, goes nowhere.

var (
	// recipient is one entry of a list of recipients: an address, alone or
	// after a name.
	recipient = regexp.MustCompile(`^(?:[^<>]*<)?(?:(?i:mailto):)?([^@\s<>]+@[^@\s<>]+\.[\p{L}]{2,})>?$`)
	// anyLink and anyAddress find them where the text is a format of its own
	// (a form, XML, a calendar) or a command's word.
	anyLink    = regexp.MustCompile(`[A-Za-z][A-Za-z0-9+.-]*://[^\s<>"'&;,]+`)
	anyAddress = regexp.MustCompile(`[^@\s<>"'=:;,&/]+@[^@\s<>"'=:;,&/]+\.[\p{L}]{2,}`)
	xmlns      = regexp.MustCompile(`xmlns(?::\w+)?\s*=\s*(?:"[^"]*"|'[^']*')`)
	prose      = regexp.MustCompile(`(?i)^text/(?:plain|markdown|html)\b`)
)

// Reaches are the mail addresses and links outside the cell call c goes to.
// It fails for a call that does not read as JSON with each key once.
func (c AppCall) Reaches() ([]string, error) {
	p, err := partsOf(c)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, place := range p.places {
		s, ok := p.values[place].(string)
		if !ok {
			continue
		}
		if place != "body" {
			out = append(out, valueReaches(s)...)
			continue
		}
		// A body that is no JSON goes as it is.
		kind := ""
		for k, v := range c.Headers {
			if strings.EqualFold(k, "Content-Type") {
				kind = v
			}
		}
		if !prose.MatchString(kind) {
			if form, err := url.QueryUnescape(s); err == nil {
				s = form
			}
			out = append(out, textReaches(xmlns.ReplaceAllString(s, ""))...)
		}
	}
	return outside(out), nil
}

// Reaches are the mail addresses and links outside the cell the command
// names.
func (c *ChangeCommand) Reaches() []string {
	if c == nil {
		return nil
	}
	var out []string
	for _, w := range c.Argv {
		out = append(out, textReaches(w)...)
	}
	return outside(out)
}

// valueReaches are the addresses value s consists of: a link, or a list of
// recipients.
func valueReaches(s string) []string {
	s = strings.TrimSpace(s)
	if strings.Contains(s, "://") && !strings.ContainsAny(s, " \t\r\n") {
		return []string{s}
	}
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		if m := recipient.FindStringSubmatch(strings.TrimSpace(part)); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

func textReaches(s string) []string {
	links := anyLink.FindAllString(s, -1)
	// What is left holds no user:password@host.
	return append(links, anyAddress.FindAllString(anyLink.ReplaceAllString(s, " "), -1)...)
}

// outside leaves out the links to the cell's own services.
func outside(all []string) []string {
	out := slices.DeleteFunc(all, func(s string) bool {
		if !strings.Contains(s, "://") {
			return false
		}
		u, err := url.Parse(s)
		return err == nil && u.Host != "" && inside(u.Hostname())
	})
	slices.Sort(out)
	return slices.Compact(out)
}

// inside tells a host only the cell's network knows.
func inside(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.IsLoopback() || ip.IsPrivate()
	}
	return !strings.Contains(host, ".") || strings.HasSuffix(host, ".svc") || strings.HasSuffix(host, ".cluster.local")
}
