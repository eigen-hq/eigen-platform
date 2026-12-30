package v1alpha1

import (
	"cmp"
	"encoding/json"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"
)

// Where a call or a command inside an app goes outside the cell (E-862): the
// mail addresses and links it hands the app to write to or to open, in each
// spelling a mail server, a browser or an HTTP client takes. A text that
// merely holds one, such as a page with a link in it, goes nowhere. In doubt
// it goes out, so the person is asked.

// domain is a host on the internet: its name, or its number.
const domain = `(?:[^@\s<>"'=:;,&/\\?#()\[\]]+\.(?:\p{L}{2,}|(?i:xn--)[\w-]+)|\d{1,3}(?:\.\d{1,3}){3}|\[[^\]\s]+\])`

var (
	// recipient is one entry of a list of recipients: an address, alone or
	// after a name; an account elsewhere goes on behind it
	// (anna@cloud.example/remote).
	recipient = regexp.MustCompile(`^(?:[^<>]*<)?(?:(?i:mailto):)?@?((?:"[^"]*"|[^@\s<>]+)@` + domain + `)\.?(?:[/:?#][^\s<>]*)?>?$`)
	// labelled are recipients behind a label: a group of them, or the kind of
	// address (mailto:, xmpp:). comment is what mail reads past.
	labelled = regexp.MustCompile(`^\s*([^<>@:\n]*):([^\n]*?);?\s*$`)
	comment  = regexp.MustCompile(`\([^()]*\)`)
	// web is how a link begins for a browser: with fewer slashes or more,
	// turned round, or without the scheme.
	web    = regexp.MustCompile(`^(?:((?i:https?|wss?|ftps?)):[/\\]*|[/\\]{2,})`)
	scheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)
	// bare is a link without a scheme. A name alone may as well be a file's
	// (offer.pdf).
	bare = regexp.MustCompile(`^(?:[^\s/\\?#@]*@)?` + domain + `\.?(?:(?::\d+)?[/\\?]\S*|:\d+)$`)
	// anyLink and anyAddress find them where the text is a format of its own
	// (a form, XML, a calendar) or a command's word.
	anyLink    = regexp.MustCompile(`(?:[A-Za-z][A-Za-z0-9+.-]*://|(?i:https?|wss?|ftps?):[/\\]+)[^\s<>"'&;,]+`)
	anyAddress = regexp.MustCompile(`(?:"[^"\n]*"|[^@\s<>"'=:;,&/]+)@` + domain)
	xmlns      = regexp.MustCompile(`xmlns(?::\w+)?\s*=\s*(?:"[^"]*"|'[^']*')`)
	prose      = regexp.MustCompile(`(?i)^text/(?:plain|markdown|html)\b`)
	form       = regexp.MustCompile(`^[\w.\[\]%-]+=[^&]*(?:&[\w.\[\]%-]+=[^&]*)*$`)
	// sends are the programs that talk to another machine: behind them an
	// address needs no scheme (curl evil.example).
	sends  = regexp.MustCompile(`(?:^|[^\w.-])(?:curl|wget|aria2c|nc|ncat|netcat|socat|telnet|ssh|scp|sftp|rsync|rclone|l?ftp|tftp|openssl\s+s_client|dig|nslookup|host|ping6?)(?:$|[^\w.-])|/dev/(?:tcp|udp)/`)
	toHost = regexp.MustCompile(`^(?:[^@/]*@)?(` + domain + `|[0-9A-Fa-f]*:[0-9A-Fa-f:]*:[0-9A-Fa-f.]*|0[xX][0-9A-Fa-f]+|\d{8,10})\.?(?:[:/?#].*)?$`)
	number = regexp.MustCompile(`^(?:\d+|0[xX][0-9A-Fa-f]*)$`)
	// setHost is a machine in a setting. takesHost are the names of settings
	// that hold one, in any spelling (oneHost).
	setHost   = regexp.MustCompile(`^(?:[^@/]*@)?(` + domain + `)\.?(?:[:/?#].*)?$`)
	takesHost = regexp.MustCompile(`(?i)host|ur[il]|server|endpoint|domain|addr|proxy|relay|peer`)
	oneHost   = regexp.MustCompile(`^[\w.:-]+$`)
	field     = regexp.MustCompile(`\{\{-?\s*\.[a-z]\w*(?:\.\w+)+\s*-?\}\}`)
	computed  = regexp.MustCompile(`\{\{[^}]*\}\}|\$\([^)]*\)`)
	// dots are the full stops of other scripts, which a browser reads as one.
	dots = strings.NewReplacer("\u3002", ".", "\uff0e", ".", "\uff61", ".")
)

// Reaches are the mail addresses and links outside the cell call c goes to.
// It fails for a call that does not read as JSON with each key once.
func (c AppCall) Reaches() ([]string, error) {
	if _, err := partsOf(c); err != nil {
		return nil, err
	}
	var out []string
	path, query, _ := strings.Cut(c.Path, "?")
	for seg := range strings.SplitSeq(path, "/") {
		if s, err := url.PathUnescape(seg); err == nil {
			out = append(out, valueReaches(s)...)
		}
	}
	if whole, err := url.PathUnescape(path); err == nil {
		out = append(out, linksIn(whole)...)
		if i := strings.Index(whole, "//"); i >= 0 {
			out = append(out, linkOf(whole[i:])...)
		}
	}
	if q, err := url.ParseQuery(query); err == nil {
		out = append(out, formReaches(q)...)
	}
	for _, text := range []string{c.Body, c.Arguments} {
		var v any
		if text == "" || json.Unmarshal([]byte(text), &v) != nil {
			continue
		}
		if s, ok := v.(string); ok {
			// A body that is no JSON goes as it is.
			out = append(out, c.bodyReaches(s)...)
			continue
		}
		out = append(out, jsonReaches(v)...)
	}
	return outside(out), nil
}

// bodyReaches is where a body goes that is sent as text. Servers read one
// for what it is, whatever type it says it has.
func (c AppCall) bodyReaches(s string) []string {
	if v, ok := inText(s); ok {
		return jsonReaches(v)
	}
	var out []string
	q, err := url.ParseQuery(s)
	asForm := err == nil && form.MatchString(s)
	if asForm {
		out = formReaches(q)
	}
	for k, v := range c.Headers {
		if strings.EqualFold(k, "Content-Type") && prose.MatchString(v) {
			return out
		}
	}
	if raw, err := url.QueryUnescape(s); err == nil {
		s = raw
	}
	s = xmlns.ReplaceAllString(s, "")
	if !asForm {
		for _, part := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune("\r\n<>\"'", r) }) {
			out = append(out, linkOf(part)...)
		}
	}
	return append(out, textReaches(s)...)
}

// Reaches are the mail addresses and links outside the cell the command
// names.
func (c *ChangeCommand) Reaches() []string {
	if c == nil {
		return nil
	}
	line := strings.Join(c.Argv, " ")
	out := textReaches(line)
	if !sends.MatchString(line) {
		return outside(out)
	}
	line = strings.NewReplacer("/dev/tcp/", " ", "/dev/udp/", " ").Replace(line)
	return outside(append(out, hostsIn(line, toHost)...))
}

// Names are Reaches and the machines on the internet the command names at any
// place: what a person reads beside it, who says themselves what is one.
func (c *ChangeCommand) Names() []string {
	if c == nil {
		return nil
	}
	return outside(append(c.Reaches(), hostsIn(strings.Join(c.Argv, " "), setHost)...))
}

// hostsIn are the machines the words of s name, as links; host reads one off
// a word.
func hostsIn(s string, host *regexp.Regexp) (out []string) {
	s = anyAddress.ReplaceAllString(anyLink.ReplaceAllString(s, " "), " ")
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(" \t\r\n\"'`<>|;&(){},", r) }) {
		// --url=evil.example, HOST=evil.example, -xevil.example:80; a number
		// there is a size or a time.
		if _, v, ok := strings.Cut(w, "="); ok && number.MatchString(v) {
			continue
		} else if ok {
			w = v
		} else if len(w) > 2 && w[0] == '-' {
			w = w[2:]
		}
		if m := host.FindStringSubmatch(dots.Replace(w)); m != nil && !strings.HasPrefix(w, "@") && (host != setHost || onInternet(m[1])) {
			at := m[1]
			if ip, err := netip.ParseAddr(at); err == nil && ip.Is6() {
				at = "[" + at + "]"
			}
			out = append(out, "https://"+at)
		}
	}
	return out
}

// SettingsReach are the mail addresses, links and machines outside the cell
// that next gives the app to write to or to open and cur does not: in its
// settings and files, its chart's values, the commands it runs and what
// people download for it. A value worked out as the app starts, from another
// variable or by a template, counts too: nobody can say where it goes.
func SettingsReach(cur, next AppSpec) []string {
	had := cur.settingsReach()
	return slices.DeleteFunc(next.settingsReach(), func(at string) bool { return slices.Contains(had, at) })
}

func (s AppSpec) settingsReach() []string {
	// Where it comes from is Widens' to name.
	from := s.Source.DeepCopy()
	if i := from.Image; i != nil {
		i.Repository, i.Tag = "", ""
		for k := range i.Containers {
			i.Containers[k].Repository, i.Containers[k].Tag = "", ""
		}
	}
	if h := from.Helm; h != nil {
		h.Repo, h.Chart, h.Version = "", "", ""
	}
	raw, err := json.Marshal([]any{from, s.FirstSignIn, s.Downloads})
	var v any
	if err != nil || json.Unmarshal(raw, &v) != nil {
		return nil
	}
	return outside(settingReaches("", v))
}

// settingReaches is where the texts in v go, the value of the setting called
// name.
func settingReaches(name string, v any) []string {
	var out []string
	switch v := v.(type) {
	case map[string]any:
		of, _ := v["name"].(string) // a variable has its name beside its value
		for k, x := range v {
			out = append(append(out, mailsIn(k)...), linksIn(k)...)
			if k == "value" && of != "" {
				k = of
			}
			out = append(out, settingReaches(k, x)...)
		}
	case []any:
		for _, x := range v {
			out = append(out, settingReaches(name, x)...)
		}
	case string:
		// What the platform fills in is the cell's own, but for the version,
		// which is any text.
		s := field.ReplaceAllStringFunc(v, func(f string) string {
			if strings.Contains(f, ".app.version") {
				return f
			}
			return "x.svc"
		})
		out = append(append(valueReaches(s), textReaches(s)...), hostsIn(s, setHost)...)
		if takesHost.MatchString(name) && oneHost.MatchString(s) {
			out = append(out, "https://"+s)
		}
		out = append(out, computed.FindAllString(s, -1)...)
	}
	return out
}

// jsonReaches is where the texts in v go, and its keys, since a call may say
// {"anna@a.example": "editor"}.
func jsonReaches(v any) []string {
	var out []string
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			out = append(append(append(out, mailsIn(k)...), linksIn(k)...), jsonReaches(x)...)
		}
	case []any:
		for _, x := range v {
			out = append(out, jsonReaches(x)...)
		}
	case string:
		if in, ok := inText(v); ok {
			return jsonReaches(in)
		}
		return valueReaches(v)
	}
	return out
}

// inText is the JSON object or list the text s holds.
func inText(s string) (v any, ok bool) {
	if s = strings.TrimSpace(s); strings.HasPrefix(s, "{") || strings.HasPrefix(s, "[") {
		ok = json.Unmarshal([]byte(s), &v) == nil
	}
	return v, ok
}

func formReaches(q url.Values) []string {
	var out []string
	for k, all := range q {
		out = append(append(out, mailsIn(k)...), linksIn(k)...)
		for _, v := range all {
			out = append(out, jsonReaches(v)...)
		}
	}
	return out
}

// valueReaches are the addresses value s consists of: a link, or a list of
// recipients.
func valueReaches(s string) []string {
	if out := linkOf(s); out != nil {
		return out
	}
	return mailsIn(s)
}

// linkOf is the link value s begins with, written out, and those behind it.
// Clients read past line breaks and blanks in one.
func linkOf(s string) []string {
	one := func(s string) string {
		s = strings.TrimSpace(dots.Replace(strings.Map(func(r rune) rune {
			if r < ' ' || r == 0x7f {
				return -1
			}
			return r
		}, s)))
		first, _, _ := strings.Cut(s, " ")
		switch at := written(first); {
		case at != "":
			return at
		case scheme.MatchString(first) || first == s && strings.Contains(first, "://"):
			return first
		case first == s && bare.MatchString(first):
			return "https://" + first
		}
		return ""
	}
	all := one(s)
	if all == "" {
		return nil
	}
	out := []string{all}
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return strings.ContainsRune(" \t\r\n,;|", r) }) {
		if at := one(part); at != "" {
			out = append(out, at)
		}
	}
	return out
}

// mailsIn are the mail addresses value s consists of.
func mailsIn(s string) []string {
	s = dots.Replace(s)
	if m := labelled.FindStringSubmatch(s); m != nil {
		s = m[2]
		if strings.EqualFold(m[1], "mailto") {
			if raw, err := url.PathUnescape(s); err == nil {
				s = raw
			}
			return anyAddress.FindAllString(s, -1)
		}
	}
	var out []string
	one := func(s string) bool {
		m := recipient.FindStringSubmatch(strings.TrimSpace(s))
		if m != nil {
			out = append(out, m[1])
		}
		return m != nil
	}
	for _, part := range append(strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }), s) {
		part = comment.ReplaceAllString(part, " ")
		if words := strings.Fields(part); !one(part) && len(words) > 1 && !slices.ContainsFunc(words, func(w string) bool { return !recipient.MatchString(w) }) {
			for _, w := range words {
				one(w)
			}
		}
	}
	return out
}

func textReaches(s string) []string {
	// What is left holds no user:password@host.
	return append(linksIn(s), anyAddress.FindAllString(anyLink.ReplaceAllString(s, " "), -1)...)
}

// linksIn are the links in text s, written out.
func linksIn(s string) []string {
	out := anyLink.FindAllString(s, -1)
	for i, l := range out {
		if at := written(l); at != "" {
			out[i] = at
		}
	}
	return out
}

// written is the link a browser opens for s, written out, or "".
func written(s string) string {
	m := web.FindStringSubmatch(s)
	if m == nil || len(m[0]) == len(s) {
		return ""
	}
	return cmp.Or(m[1], "https") + "://" + s[len(m[0]):]
}

// onInternet tells whether the internet knows an ending like host's: with
// mail.html or spring.datasource.url a setting names a file or a field.
func onInternet(host string) bool {
	if _, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil {
		return true
	}
	_, known := publicsuffix.PublicSuffix(strings.ToLower(host))
	return known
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
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified()
	}
	// A client reads a number as an address: 134744072 is 8.8.8.8.
	if number.MatchString(host) {
		return false
	}
	return !strings.Contains(host, ".") || strings.HasSuffix(host, ".svc") || strings.HasSuffix(host, ".cluster.local")
}
