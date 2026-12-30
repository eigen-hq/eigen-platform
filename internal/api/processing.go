package api

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/sync/errgroup"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/say"
)

// The record of processing (E-1262, GDPR Art. 30): what the company does with
// people's data on this cell, who gets it, how long it stays and how it is
// protected. The platform writes it from what runs. What it cannot know it
// guesses by what kind of app it is, says so, and people or their agent put
// it right.

type processingView struct {
	At      time.Time `json:"at"`
	Company string    `json:"company"`
	// Contact is how to reach the company about data, Officer who looks
	// after data protection there, "none" where nobody has to.
	Contact    string                `json:"contact"`
	Officer    string                `json:"officer"`
	Activities []processingActivity  `json:"activities"`
	Recipients []processingRecipient `json:"recipients"`
	Measures   []processingMeasure   `json:"measures"`
	// Open is what a person or their agent still has to say, the most
	// important first.
	Open []processingOpen `json:"open"`
}

// processingActivity is one thing people's data is used for: an app's, or
// the platform's own.
type processingActivity struct {
	Key string `json:"key"`
	// App is the app it is about, empty for the platform's own.
	App     string `json:"app,omitempty"`
	Title   string `json:"title" said:"platform,Ours"`
	Purpose string `json:"purpose" said:"platform,Said"`
	// People are whose data it is, Data which.
	People string `json:"people" said:"platform,Said"`
	Data   string `json:"data" said:"platform,Said"`
	Keeps  string `json:"keeps" said:"platform,Said"`
	// Ours says that the title is the platform's word, Said that the rest is.
	Ours bool `json:"-"`
	Said bool `json:"-"`
	// To are the keys of the recipients outside that get some of it.
	To []string `json:"to"`
	// Says is who said whose data it is: person, agent, rule (guessed by the
	// kind of app), platform (its own) or nobody yet.
	Says string     `json:"says"`
	By   string     `json:"by,omitempty"`
	On   *time.Time `json:"saidAt,omitempty"`
}

// processingRecipient is who outside gets data of the cell.
type processingRecipient struct {
	Key  string `json:"key"`
	Kind string `json:"kind"`
	Name string `json:"name" said:"platform,Ours"`
	// Ours says that the name is what it is, not what somebody called it.
	Ours bool   `json:"-"`
	Host string `json:"host,omitempty"`
	// Country is where it is based (ISO 3166), empty when not known, and
	// Outside that this is outside the European Economic Area.
	Country string `json:"country,omitempty"`
	Outside bool   `json:"outside"`
	Data    string `json:"data" said:"platform"`
	// Contract: signed, notNeeded or missing; Signed is the day.
	Contract string `json:"contract"`
	Signed   string `json:"signed,omitempty"`
}

type processingMeasure struct {
	Title string `json:"title" said:"platform"`
	Says  string `json:"says" said:"platform"`
	// Fix is how many things the platform's own proof shows to fix in it.
	Fix  int    `json:"fix"`
	Page string `json:"page,omitempty"`
}

type processingOpen struct {
	// Kind is contact, officer, app or contract; Key what it is about.
	Kind string `json:"kind"`
	Key  string `json:"key,omitempty"`
	Text string `json:"text" said:"platform"`
}

// saidProcessing is what somebody said about an app, by its key in the
// ConfigMap.
type saidProcessing struct {
	Purpose string    `json:"purpose,omitempty"`
	People  string    `json:"people,omitempty"`
	Data    string    `json:"data,omitempty"`
	Keeps   string    `json:"keeps,omitempty"`
	Says    string    `json:"says"`
	By      string    `json:"by"`
	At      time.Time `json:"at"`
}

// The keys of cell.Processing.
const (
	processingContact  = "contact"
	processingOfficer  = "officer"
	processingApp      = "app."
	processingContract = "contract."
	noContract         = "none"
)

// keptByKind is what an app of a catalog category usually holds, and of
// whom: a first word that a person or their agent puts right.
var keptByKind = map[string]struct{ people, data string }{
	"Customers":           {"Customers, prospects and the people who write for them", "Names, contact details, and what was asked, offered and agreed"},
	"Finance":             {"Customers, suppliers and staff with expenses", "Names, addresses, bank details, invoices and payments"},
	"People":              {"Staff, applicants and people who left", "Contact details, contract, pay, working time and absences, which can say something about health"},
	"Marketing":           {"Customers, readers and visitors", "Names, mail addresses, and what was opened and read"},
	"Files and documents": {"Staff, customers and partners who appear in the files", "Files, and whatever stands in them about people"},
	"Teamwork":            {"Staff and the partners who work along", "Names, tasks, messages and appointments"},
	"Development":         {"Staff and others who work on the code", "Names, mail addresses and what each changed"},
	"Security":            {"Staff", "Names, accounts and passwords, each locked with its owner's key"},
	"Websites and IT":     {"Visitors of the websites, and staff", "The addresses of visitors' devices and the names of staff"},
	"AI assistant":        {"Staff and whoever they write about", "What was asked and answered"},
}

// economicArea are the countries of the European Economic Area, in which data
// moves as at home.
var economicArea = strings.Fields("AT BE BG HR CY CZ DK EE FI FR DE GR HU IE IS IT LI LV LT LU MT NL NO PL PT RO SE SI SK ES")

// contractFor are the recipients that work for the company with its data and
// so need a contract about that (GDPR Art. 28).
var contractFor = []string{"hosting", "model", "backup", "mail", "agent", "tool"}

func (s *Server) processing(ctx context.Context) (*processingView, error) {
	v := &processingView{At: s.now().UTC().Truncate(time.Second), Activities: []processingActivity{}, Recipients: []processingRecipient{}, Measures: []processingMeasure{}, Open: []processingOpen{}}
	var (
		cm        corev1.ConfigMap
		list      cellv1.AppList
		models    boundaryModels
		exits     []boundaryExit
		proof     *evidencePack
		computers int
	)
	cannot := func(err error) error {
		if err == nil {
			return nil
		}
		return upstream(http.StatusServiceUnavailable, err, "The record is not together yet: a part of the platform does not answer right now")
	}
	entries, err := s.catalog()
	if err != nil {
		return nil, err
	}
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		err := s.Kube.Get(gctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Processing}, &cm)
		return cannot(client.IgnoreNotFound(err))
	})
	g.Go(func() (err error) { v.Company, err = cell.ReadCompany(gctx, s.Kube); return cannot(err) })
	g.Go(func() error {
		if err := s.Kube.List(gctx, &list); err != nil {
			return cannot(err)
		}
		jobs, err := s.jobs(gctx)
		if err != nil {
			return cannot(err)
		}
		models, err = s.boundaryModels(gctx, list.Items, jobs)
		return cannot(err)
	})
	g.Go(func() error {
		// A record with a hole would look like nobody gets the data.
		var failed error
		exits = s.boundaryExits(gctx, func(what string, err error) { failed = cmp.Or(failed, fmt.Errorf("%s: %w", what, err)) })
		return cannot(failed)
	})
	if s.Actions != nil {
		g.Go(func() (err error) {
			proof, err = s.gatherEvidence(gctx, v.At.AddDate(0, 0, -90), v.At, 0)
			return err
		})
	}
	if s.Devices != nil {
		g.Go(func() error {
			ds, err := s.Devices.Devices(gctx, "")
			computers = len(ds)
			return cannot(err)
		})
	}
	if err := g.Wait(); err != nil {
		return nil, err
	}
	v.Contact, v.Officer = cm.Data[processingContact], cm.Data[processingOfficer]

	// Who outside gets something.
	add := func(r processingRecipient) {
		r.Outside = r.Country != "" && !slices.Contains(economicArea, r.Country)
		r.Contract = "notNeeded"
		if slices.Contains(contractFor, r.Kind) {
			switch on := cm.Data[processingContract+keyIn(r.Key)]; on {
			case "":
				r.Contract = "missing"
			case noContract:
			default:
				r.Contract, r.Signed = "signed", on
			}
		}
		v.Recipients = append(v.Recipients, r)
	}
	add(processingRecipient{Key: "hosting", Kind: "hosting", Name: "Where your machines stand", Ours: true, Data: "Everything on the cell lies on their disks"})
	modelOf := map[string][]string{} // the outside providers each app sends to
	var agentsTo []string
	for _, p := range models.Providers {
		if p.Inside || p.Name == "" {
			continue
		}
		key := "model/" + p.Name
		add(processingRecipient{Key: key, Kind: "model", Name: p.Name, Host: p.Host, Country: p.Country, Data: "What people and apps write to the AI, and what it reads to answer"})
		agentsTo = append(agentsTo, key)
		for _, u := range p.Users {
			if u.Kind == "app" {
				modelOf[u.Name] = append(modelOf[u.Name], key)
			}
		}
	}
	var backup, mail []string
	for _, e := range exits {
		if e.Kind == "channel" && e.Name == "ping" || e.Kind == "web" || e.Kind == "mail" && e.Host == "" {
			continue // no data about people, or nobody in between
		}
		key := e.Kind
		if e.Kind != "backup" && e.Kind != "mail" {
			key += "/" + e.Name
		}
		switch e.Kind {
		case "backup":
			backup = []string{key}
		case "mail":
			mail = []string{key}
		case "agent", "tool":
			agentsTo = append(agentsTo, key)
		}
		add(processingRecipient{Key: key, Kind: e.Kind, Name: e.Name, Ours: e.Ours, Host: e.Host, Data: e.Data})
	}

	// What the apps hold.
	apps := slices.DeleteFunc(list.Items, func(a cellv1.App) bool { return !mapped(&a) })
	slices.SortFunc(apps, func(a, b cellv1.App) int {
		return strings.Compare(strings.ToLower(a.Called()), strings.ToLower(b.Called()))
	})
	lang := languageOf(ctx)
	for i := range apps {
		a := &apps[i]
		p := processingActivity{Key: "app/" + a.Name, App: a.Name, Title: a.Called(), To: append([]string{}, modelOf[a.Name]...), Says: "nobody", Said: true, Keeps: "Until somebody deletes it in the app"}
		p.Purpose = appWords(entries).usedFor(a, lang)
		if a.Backed() {
			p.To = append(p.To, backup...)
		}
		for j := range entries {
			if e := &entries[j]; sameSource(&e.Spec, &a.Spec) {
				p.Purpose = cmp.Or(entryWords(e, lang).Description, p.Purpose)
				if k, ok := keptByKind[e.Annotations[cellv1.AnnotationCategory]]; ok {
					p.People, p.Data, p.Says = k.people, k.data, "rule"
				}
				break
			}
		}
		if raw := cm.Data[processingApp+a.Name]; raw != "" {
			var said saidProcessing
			if err := json.Unmarshal([]byte(raw), &said); err != nil {
				return nil, fmt.Errorf("ConfigMap %s, %s: %w", cell.Processing, a.Name, err)
			}
			p.Purpose, p.People, p.Data, p.Keeps = cmp.Or(said.Purpose, p.Purpose), cmp.Or(said.People, p.People), cmp.Or(said.Data, p.Data), cmp.Or(said.Keeps, p.Keeps)
			p.Says, p.Said, p.By, p.On = said.Says, false, said.By, &said.At
		}
		v.Activities = append(v.Activities, p)
	}
	own := func(key, title, purpose, whose, data, keeps string, to ...string) {
		v.Activities = append(v.Activities, processingActivity{Key: key, Title: title, Purpose: purpose, People: whose, Data: data, Keeps: keeps, To: append([]string{}, to...), Says: "platform", Ours: true, Said: true})
	}
	own("accounts", "Accounts and sign-in", "So everyone gets into their apps, and nobody else does", "Staff and guests", "Names, mail addresses, groups, and when and from where each signed in",
		"An account goes 20 days after somebody left, sign-ins after 120 days", backup...)
	own("agents", "Conversations with the agents", "So people get help with their IT", "Staff and whoever they write about", "What was asked and answered, files, and what an agent noted about a person",
		"A year after the last word, files 30 days; everyone can delete theirs sooner", append(slices.Clone(agentsTo), backup...)...)
	own("audit", "Who changed what", "So it can be settled later who did what", "Staff, guests and support", "Names, what each did and when", "This year and the three before it", backup...)
	if len(mail) > 0 || slices.ContainsFunc(exits, func(e boundaryExit) bool { return e.Kind == "mail" }) {
		own("mail", "Mail", "So people and apps can write to others", "Staff and everyone they write with", "Mail addresses and mails", "Until somebody deletes it in the mailbox", append(slices.Clone(mail), backup...)...)
	}
	if computers > 0 {
		own("devices", "Computers", "So the company's data on computers is safe", "Staff with a computer", "Whose computer it is, its system, and whether it is safe", "As long as the computer belongs to the company", backup...)
	}

	// How it is protected. What holds says so in its name; what does not is
	// named after the thing to look at.
	held := map[string]string{
		"changes":         "Every change can be traced",
		"audit":           "Every action is recorded",
		"backups":         "Backups checked by restoring them",
		"access":          "Second factor on, no unused accounts",
		"patches":         "Updates come by themselves",
		"vulnerabilities": "Known gaps closed where a fix exists",
	}
	v.Measures = append(v.Measures,
		processingMeasure{Title: "Encrypted on the way", Says: "Pages, apps and mail between servers that can do it are reached over encrypted connections only."},
		processingMeasure{Title: "Each app kept apart", Says: "Each app runs in a space of its own and reaches only what it needs."},
		processingMeasure{Title: "Backups encrypted", Says: "Backups are encrypted before they leave."})
	if proof != nil {
		for _, x := range proof.Sections {
			m := processingMeasure{Title: x.Title, Says: x.Says, Fix: len(x.Gaps)}
			if t := held[x.Key]; t != "" && len(x.Gaps) == 0 {
				m.Title = t
			}
			if len(x.Gaps) > 0 {
				m.Page = x.Gaps[0].Page
			}
			v.Measures = append(v.Measures, m)
		}
	}

	// What is still open.
	open := func(kind, key, text string) { v.Open = append(v.Open, processingOpen{kind, key, text}) }
	if v.Company == "" || v.Contact == "" {
		open("contact", "", "How can someone reach your company about their data?")
	}
	for _, p := range v.Activities {
		if p.Says == "nobody" {
			open("app", p.Key, fmt.Sprintf("Whose data does %s hold?", p.Title))
		}
	}
	for _, r := range v.Recipients {
		switch {
		case r.Contract != "missing":
		case r.Key == "hosting":
			open("contract", r.Key, "Is there a data processing contract with the company that hosts your machines?")
		case r.Outside:
			open("contract", r.Key, fmt.Sprintf("Is there a data processing contract with %s? They are based outside Europe, so it has to cover that too.", r.Name))
		default:
			open("contract", r.Key, fmt.Sprintf("Is there a data processing contract with %s?", r.Name))
		}
	}
	if v.Officer == "" {
		open("officer", "", "Who looks after data protection at your company?")
	}
	return v, nil
}

var notInKey = regexp.MustCompile(`[^-._a-zA-Z0-9]`)

// keyIn is a recipient's key as a ConfigMap takes it.
func keyIn(key string) string { return notInKey.ReplaceAllString(key, ".") }

func (s *Server) getProcessing(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	v, err := s.processing(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, v)
	return nil
}

// setProcessing takes what the platform cannot know. What is left out stays,
// and an empty word goes back to what the platform says itself.
func (s *Server) setProcessing(w http.ResponseWriter, r *http.Request, c *Caller) error {
	var req struct {
		Contact *string `json:"contact"`
		Officer *string `json:"officer"`
		Apps    map[string]struct {
			Purpose string `json:"purpose"`
			People  string `json:"people"`
			Data    string `json:"data"`
			Keeps   string `json:"keeps"`
		} `json:"apps"`
		Contracts map[string]string `json:"contracts"`
	}
	if err := readJSON(r, &req); err != nil {
		return err
	}
	set := map[string]*string{}
	put := func(key, text string) error {
		text = strings.TrimSpace(text)
		if utf8.RuneCountInString(text) > 500 {
			return errorf(http.StatusBadRequest, "This is too long for the record | The record takes short answers, a few lines each. | Say it in a sentence or two. | raw: more than 500 characters")
		}
		set[key] = &text
		if text == "" {
			set[key] = nil
		}
		return nil
	}
	if req.Contact != nil {
		if err := put(processingContact, *req.Contact); err != nil {
			return err
		}
	}
	if req.Officer != nil {
		if err := put(processingOfficer, *req.Officer); err != nil {
			return err
		}
	}
	for name, a := range req.Apps {
		app, err := s.app(r.Context(), name)
		if err != nil {
			return err
		}
		said := saidProcessing{Purpose: strings.TrimSpace(a.Purpose), People: strings.TrimSpace(a.People), Data: strings.TrimSpace(a.Data), Keeps: strings.TrimSpace(a.Keeps), Says: "person", By: c.Username, At: s.now().UTC().Truncate(time.Second)}
		if c.toModel() {
			said.Says = "agent"
		}
		if max(utf8.RuneCountInString(said.Purpose), utf8.RuneCountInString(said.People), utf8.RuneCountInString(said.Data), utf8.RuneCountInString(said.Keeps)) > 500 {
			return errorf(http.StatusBadRequest, "This is too long for the record | The record takes short answers, a few lines each. | Say it in a sentence or two. | raw: more than 500 characters")
		}
		affects(r.Context(), "app/"+app.Name)
		if said.Purpose+said.People+said.Data+said.Keeps == "" {
			set[processingApp+app.Name] = nil
			continue
		}
		raw, err := json.Marshal(said)
		if err != nil {
			return err
		}
		set[processingApp+app.Name] = new(string(raw))
	}
	if len(req.Contracts) > 0 {
		now, err := s.processing(r.Context())
		if err != nil {
			return err
		}
		for key, on := range req.Contracts {
			if !slices.ContainsFunc(now.Recipients, func(x processingRecipient) bool { return x.Key == key && slices.Contains(contractFor, x.Kind) }) {
				return errorf(http.StatusNotFound, "Nobody by this name gets data to work with | Contracts are kept for who works with your data. | See who that is (getProcessing) | raw: contracts %q", key)
			}
			if on != "" && on != noContract {
				day, err := time.Parse(time.DateOnly, on)
				if err != nil || day.After(s.now().Add(24*time.Hour)) {
					return errorf(http.StatusBadRequest, "This is not a day the contract can be from | It is a day up to today. | Pick the day it was signed | raw: contracts %q: %q is no date such as 2026-03-01", key, on)
				}
			}
			if err := put(processingContract+keyIn(key), on); err != nil {
				return err
			}
		}
	}
	if len(set) == 0 {
		return errorf(http.StatusBadRequest, "Nothing was said to keep | The record stays as it is. | Say what should stand in it (setProcessing) | raw: contact, officer, apps or contracts")
	}
	if err := s.patchConfig(r.Context(), cell.Processing, set); apierrors.IsNotFound(err) {
		return upstream(http.StatusServiceUnavailable, err, "This was not kept: the place for it is not on the cell yet")
	} else if err != nil {
		return err
	}
	return s.getProcessing(w, r, c)
}

// createProcessingRecord answers the record as a page to print or hand to
// the data protection authority.
func (s *Server) createProcessingRecord(w http.ResponseWriter, r *http.Request, _ *Caller) error {
	ctx := r.Context()
	v, err := s.processing(ctx)
	if err != nil {
		return err
	}
	zone, err := s.zone(ctx)
	if err != nil {
		return err
	}
	lang := cmp.Or(languageOf(ctx), "en")
	page, err := personHTMLOf(v.page(lang, zone))
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="record-of-processing-%s.html"`, v.At.In(zone).Format(time.DateOnly)))
	_, err = w.Write(page)
	return err
}

func (v *processingView) page(lang string, zone *time.Location) personPage {
	in := func(words string) string { return say.In(lang, words) }
	// Words of a person stay as they are.
	ourWord := func(ours bool, words string) string {
		if ours {
			return in(words)
		}
		return words
	}
	cells := func(texts ...string) []personCell {
		out := make([]personCell, len(texts))
		for i, t := range texts {
			out[i].Text = t
		}
		return out
	}
	made := (&personData{zone: zone}).at(lang, v.At)
	p := personPage{Lang: lang, Title: in("Record of processing"), Made: made,
		Lead: in("What the company does with people's data on its platform, who gets it, how long it stays and how it is protected (GDPR, Art. 30). The platform wrote it from what runs there.")}
	if len(v.Open) > 0 {
		p.Note = in("Not complete yet. These questions are open:")
		for _, o := range v.Open {
			p.Note += " " + in(o.Text)
		}
	}
	names := map[string]string{}
	recipients := personPart{Title: in("Who outside gets data"), Says: in("Companies that work with it for you, and services it goes to."), Head: []string{in("Who"), in("Where"), in("What"), in("Contract")}}
	for _, r := range v.Recipients {
		names[r.Key] = ourWord(r.Ours, r.Name)
		where := cmp.Or(r.Country, in("not known"))
		if r.Outside {
			where += ", " + in("outside the European Economic Area")
		}
		if r.Host != "" {
			where = r.Host + "\n" + where
		}
		contract := in("not needed")
		switch r.Contract {
		case "signed":
			contract = in("signed on") + " " + r.Signed
		case "missing":
			contract = in("still open")
		}
		recipients.Rows = append(recipients.Rows, cells(names[r.Key], where, in(r.Data), contract))
	}
	company := personPart{Title: in("Who answers for it"), Rows: [][]personCell{
		cells(in("Company"), cmp.Or(v.Company, in("still open"))), cells(in("Contact"), cmp.Or(v.Contact, in("still open")))}}
	switch v.Officer {
	case "":
		company.Rows = append(company.Rows, cells(in("Data protection officer"), in("still open")))
	case noContract:
		company.Rows = append(company.Rows, cells(in("Data protection officer"), in("none, the company does not need one")))
	default:
		company.Rows = append(company.Rows, cells(in("Data protection officer"), v.Officer))
	}
	what := personPart{Title: in("What data is used for"), Says: in("Each app, and what the platform itself keeps."), Head: []string{in("What"), in("What for"), in("Whose data"), in("Which data"), in("How long"), in("Who outside gets it")}}
	guessed := false
	for _, a := range v.Activities {
		whose := cmp.Or(ourWord(a.Said, a.People), in("still open"))
		if a.Says == "rule" {
			whose, guessed = whose+" *", true
		}
		var to []string
		for _, k := range a.To {
			to = append(to, names[k])
		}
		what.Rows = append(what.Rows, cells(ourWord(a.Ours, a.Title), cmp.Or(ourWord(a.Said, a.Purpose), in("still open")), whose, cmp.Or(ourWord(a.Said, a.Data), in("still open")), ourWord(a.Said, a.Keeps), cmp.Or(strings.Join(to, ", "), in("nobody"))))
	}
	if guessed {
		what.More = in("* What such an app usually holds. Nobody has confirmed it yet.")
	}
	measures := personPart{Title: in("How it is protected"), Says: in("As it stands on that day, with the numbers of the 90 days before (GDPR, Art. 32).")}
	for _, m := range v.Measures {
		measures.Rows = append(measures.Rows, cells(in(m.Title), in(m.Says)))
	}
	p.Parts = []personPart{company, what, recipients, measures}
	return p
}
