package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/dnszone"
	"github.com/eigen-hq/eigen-platform/internal/elsewhere"
	"github.com/eigen-hq/eigen-platform/internal/mailcheck"
)

// getStepElsewhere says what to do at another company's site (E-1880), with
// this cell's own values and what the internet sees of it now. ?name= is the
// domain it is about: an app's own for address, the mail domain for
// mail-records. ?server= is the address of another server the same shall lead
// to, the new one of a move: the values and what the internet sees are its.
func (s *Server) getStepElsewhere(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	st := elsewhere.Of(r.PathValue("step"))
	if st == nil {
		return errorf(http.StatusNotFound, "There is no such step | These are the ones there are: %s. | Take one of them (getStepElsewhere)", strings.Join(elsewhere.All, ", "))
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	public, err := s.publicDNS(ctx)
	if err != nil {
		return err
	}
	name := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(r.URL.Query().Get("name")), "."))
	server := r.URL.Query().Get("server")
	if server != "" {
		if ip, err := netip.ParseAddr(server); err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
			return errorf(http.StatusBadRequest, "This is no address of a server on the internet | It needs the IPv4 address the new server is rented with, such as 203.0.113.20. | Copy it from the page of the server.")
		}
	}
	switch st.Step {
	case elsewhere.Address:
		err = s.addressElsewhere(ctx, public, st, name, server)
	case elsewhere.MailRecords, elsewhere.ReverseDNS, elsewhere.MailPort:
		err = s.mailElsewhere(ctx, public, st, name, server)
	case elsewhere.Ports:
		err = s.portsElsewhere(ctx, public, st, server)
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, st)
	return nil
}

// addressElsewhere is the entry that leads the cell's domain, or an app's own
// name, to the cell.
func (s *Server) addressElsewhere(ctx context.Context, public Resolver, st *elsewhere.Step, name, server string) error {
	needed, err := dnszone.Needed(ctx, s.Kube)
	if err != nil {
		return err
	}
	needed = slices.DeleteFunc(needed, func(r dnszone.Record) bool {
		if r.Type != "A" && (r.Type != "AAAA" || server != "") {
			return true
		}
		return r.Name != name && (name != "" || !strings.HasPrefix(r.Name, "*."))
	})
	if len(needed) == 0 {
		if name != "" {
			return errorf(http.StatusNotFound, "No app has the name %s | An app gets the name first, then its entry. | Give it to an app (updateApp)", name)
		}
		st.State, st.Says = elsewhere.Done, "This address came with the platform. There is nothing to enter."
		return nil
	}
	if name != "" {
		st.Title, st.Without = "Connect "+name+" to your server", "The app cannot be opened under this name."
	}
	for i := range needed {
		needed[i].Value = cmp.Or(server, needed[i].Value)
	}
	recordsElsewhere(ctx, public, st, needed)
	first := st.Entries[0]
	st.Asks = &elsewhere.Asks{Who: "A browser", Question: "Where is " + strings.Replace(needed[0].Name, "*.", "console.", 1) + "?", Should: needed[0].Value, Now: first.Now}
	return nil
}

// recordsElsewhere adds DNS records to a step, each with what is there now.
func recordsElsewhere(ctx context.Context, public Resolver, st *elsewhere.Step, records []dnszone.Record) {
	zone, keeper := elsewhere.Keeper(ctx, public, records[0].Name)
	st.Keeper = keeper
	steps := make([]dnszone.Step, len(records))
	for i, r := range records {
		steps[i] = dnszone.Step{Record: r, State: dnszone.Hand}
	}
	dnszone.Look(ctx, public, steps)
	var file []dnszone.Record
	for _, d := range steps {
		if d.State == dnszone.Spare {
			continue
		}
		var now []string
		if d.State == dnszone.Hand {
			now = dnszone.Held(ctx, public, d.Record)
		}
		value := d.Value
		// Only one SPF record may be there, so the address joins it.
		if d.Type == "TXT" && strings.HasPrefix(value, "v=spf1 ") && len(now) > 0 {
			addr := strings.SplitN(strings.Fields(value)[1], ":", 2)[1]
			value = mailcheck.SPFWith(now[0], addr)
		}
		e := elsewhere.Record(d.Type, d.Name, value, zone)
		e.For, e.Now = d.For, now
		switch {
		case d.State == dnszone.Set:
			e.State = elsewhere.Done
		case d.State == dnszone.Unknown:
			e.State = elsewhere.Unknown
		case len(now) > 0:
			e.State = elsewhere.Wrong
			e.Note = "There is one already. Change it instead of adding a second one."
		default:
			e.State = elsewhere.Missing
			// Importing only adds, so what replaces something stays by hand, and so does what moves the mail.
			if d.Type != "MX" {
				file = append(file, d.Record)
			}
		}
		if d.Type == "MX" && e.State != elsewhere.Done {
			e.Note = "Enter this one last. From then on, mail to you arrives here and no longer at your mail provider."
		}
		st.Entries = append(st.Entries, e)
	}
	if len(file) > 1 {
		st.File = dnszone.File(file)
	}
	st.State = worst(st.Entries)
	switch st.State {
	case elsewhere.Done:
		st.Says = "It is there."
		if len(st.Entries) > 1 {
			st.Says = "They are all there."
		}
	case elsewhere.Missing, elsewhere.Wrong:
		st.Says = "Waiting for the entry."
		if len(st.Entries) > 1 {
			st.Says = "Waiting for the entries."
		}
	case elsewhere.Unknown:
		st.Says = "The internet did not answer. I look again."
	}
}

// worst is the state of the entry that needs the most.
func worst(entries []elsewhere.Entry) string {
	for _, state := range []string{elsewhere.Wrong, elsewhere.Missing, elsewhere.Unknown} {
		if slices.ContainsFunc(entries, func(e elsewhere.Entry) bool { return e.State == state }) {
			return state
		}
	}
	return elsewhere.Done
}

func (s *Server) mailElsewhere(ctx context.Context, public Resolver, st *elsewhere.Step, name, server string) error {
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	if o == nil {
		return errorf(http.StatusConflict, "This cell has no mail server of its own | Only its own mail server needs this. | An admin can set it up under Mail (getMail)")
	}
	o.address = cmp.Or(server, o.address)
	switch st.Step {
	case elsewhere.MailRecords:
		if name != "" && name != o.domain {
			d, err := mailDomainName(name)
			if err != nil {
				return err
			}
			if ok, err := s.domainKnown(ctx, o, d); err != nil {
				return err
			} else if !ok {
				return notNamed("the domain " + d)
			}
			o = o.on(d)
		}
		var records []dnszone.Record
		for i, r := range mailcheck.Wanted(mailcheck.Server{Domain: o.domain, Host: o.host(), Address: o.address, Selector: o.selector, DKIM: o.dkim}) {
			what := []string{"Who may send for you (SPF)", "The seal on your mail (DKIM)", "What happens to forged mail (DMARC)", "The address of the mail server", "", "Where mail to you goes (MX)"}[i]
			if r.Type != "PTR" {
				records = append(records, dnszone.Record{Type: r.Type, Name: r.Name, Value: r.Value, For: what})
			}
		}
		recordsElsewhere(ctx, public, st, records)
		if now, err := s.ownMail(ctx); err != nil {
			return err
		} else if now != nil && now.domain != o.domain {
			for i, e := range st.Entries {
				if e.Fields[0].Value == "MX" && e.State != elsewhere.Done {
					st.Entries[i].Note = "Enter this one last, once the mail here has moved to this domain. Before that, mail to you would be refused."
				}
			}
		}
	case elsewhere.ReverseDNS:
		r := dnszone.Record{Type: "PTR", Name: o.address, Value: o.host()}
		_, st.Keeper = elsewhere.Keeper(ctx, public, elsewhere.Reverse(o.address))
		at := []dnszone.Step{{Record: r, State: dnszone.Hand}}
		dnszone.Look(ctx, public, at)
		e := elsewhere.Entry{Fields: []elsewhere.Field{{Label: "IPv4 address", Value: o.address}, {Label: "Reverse DNS", Value: o.host()}}}
		if strings.Contains(o.address, ":") {
			e.Fields[0].Label = "IPv6 address"
		}
		if at[0].State == dnszone.Hand {
			e.Now = dnszone.Held(ctx, public, r)
		}
		switch {
		case at[0].State == dnszone.Set:
			st.State, st.Says = elsewhere.Done, "The name is right now."
		case at[0].State == dnszone.Unknown:
			st.State, st.Says = elsewhere.Unknown, "The internet did not answer. I look again."
		case len(e.Now) > 0:
			st.State, st.Says = elsewhere.Wrong, "Waiting for the entry."
			st.Why = "Your server still carries its provider's name. That is why Gmail and Outlook often refuse your mail."
		default:
			st.State, st.Says = elsewhere.Missing, "Waiting for the entry."
		}
		e.State = st.State
		st.Entries = []elsewhere.Entry{e}
		st.Asks = &elsewhere.Asks{Who: "Gmail, Outlook and others", Question: "Who is " + o.address + "?", Should: o.host(), Now: e.Now}
	case elsewhere.MailPort:
		_, st.Keeper = elsewhere.Keeper(ctx, public, elsewhere.Reverse(o.address))
		st.Entries = []elsewhere.Entry{{For: "Outgoing mail", Fields: []elsewhere.Field{{Label: "Protocol", Value: "TCP"}, {Label: "Port", Value: "25"}, {Label: "Server", Value: o.address}}}}
		if server != "" {
			st.State, st.Says = elsewhere.Unknown, "Only the new server can try it, once the platform runs there."
			st.Entries[0].State = st.State
			return nil
		}
		domains, err := s.outsideDomains(ctx, o)
		if err != nil {
			return err
		}
		st.State, st.Says = elsewhere.Unknown, "I can only try it once someone here has a working mail address elsewhere."
		switch open, tried := s.mailPortOpen(ctx, domains); {
		case open:
			st.State, st.Says = elsewhere.Done, "Port 25 is open."
		case tried:
			st.State, st.Says = elsewhere.Missing, "Waiting for port 25."
		}
		st.Entries[0].State = st.State
	}
	return nil
}

// mailPortOpen tries the mail servers of domains at once: one that answers
// is enough, and a slow one keeps no other from its turn. A domain that
// takes no mail says nothing about the port; tried is whether any could.
func (s *Server) mailPortOpen(ctx context.Context, domains []string) (open, tried bool) {
	ctx, stop := context.WithTimeout(ctx, 6*time.Second)
	defer stop()
	domains = domains[:min(10, len(domains))]
	said := make(chan error, len(domains))
	for _, d := range domains {
		go func() { said <- s.delivers(ctx, []string{d}) }()
	}
	for range domains {
		err := <-said
		if err == nil {
			return true, true
		}
		tried = tried || !errors.Is(err, errNoMailServer)
	}
	return false, tried
}

// portsElsewhere are the ways in the cell needs, as a firewall asks for them.
func (s *Server) portsElsewhere(ctx context.Context, public Resolver, st *elsewhere.Step, server string) error {
	cfg, err := cell.LoadConfig(ctx, s.Kube)
	if err != nil {
		return err
	}
	_, st.Keeper = elsewhere.Keeper(ctx, public, elsewhere.Reverse(cmp.Or(server, cfg.PublicAddress)))
	add := func(what, protocol, port string) {
		st.Entries = append(st.Entries, elsewhere.Entry{For: what, Fields: []elsewhere.Field{{Label: "Protocol", Value: protocol}, {Label: "Port", Value: port}}})
	}
	add("Every page and the certificates", "TCP", "80, 443")
	add("Calls", "TCP, UDP", "3478")
	add("Calls", "UDP", "49152-49407")
	add("Your devices in the company network", "UDP", "41478")
	o, err := s.ownMail(ctx)
	if err != nil {
		return err
	}
	if o != nil && o.asleep == 0 {
		add("Mail", "TCP", "25, 465, 993")
	}
	return nil
}
