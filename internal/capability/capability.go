// Package capability is the fixed list of jobs an app can do for a company
// (E-464): what people pick an app for, not each of its features. The list
// is ours and changes with the release, so two readings of an app name the
// same job the same way. What fits nothing is a gap somebody reads, never a
// new entry.
package capability

import (
	"slices"
	"strings"
	"unicode"
)

// Group is a part of the company's work; the map shows one block each.
type Group struct {
	ID    string `json:"id"`
	Title string `json:"title" said:"platform"`
}

// Capability is one job.
type Capability struct {
	ID    string `json:"id"`
	Group string `json:"group"`
	Title string `json:"title" said:"platform"`
	// Says is the job in one line, so a person and a model pick the same.
	Says string `json:"says" said:"platform"`
	// Cell is what the cell does of it by itself, without an app.
	Cell string `json:"cell,omitempty" said:"platform"`
	// With is the job whose apps see to this one too while no app is made
	// for it alone: pictures lie with the files.
	With string `json:"-"`
	// words are what people call it, in English and German, and the
	// products they know for it.
	words []string
}

// Groups in the order the map shows them.
var Groups = []Group{
	{"communication", "Communication"}, {"files", "Files and documents"}, {"work", "Work"}, {"customers", "Customers"},
	{"finance", "Finance"}, {"people", "People"}, {"data", "Data and AI"}, {"media", "Media"},
	{"development", "Development"}, {"it", "IT and security"},
}

// List is every job, in the order the map shows them. Its ids are the enum
// of Capability in api/openapi.yaml and of a deploy's picks; a test holds
// them together.
var List = []Capability{
	{ID: "mail", Group: "communication", Title: "Mail", Says: "Send, receive and sort mail: a mail server or a mail program.",
		Cell: "The cell can give people mailboxes itself.",
		words: []string{"email", "e-mail", "inbox", "mailbox", "webmail", "outlook", "gmail", "thunderbird", "roundcube",
			"e-mails", "emails", "mails", "postfach", "postfächer"}},
	{ID: "chat", Group: "communication", Title: "Team chat", Says: "Write to colleagues in channels and direct messages.",
		words: []string{"messenger", "messaging", "instant messages", "slack", "teams", "mattermost", "rocket.chat", "element", "matrix", "zulip",
			"chatten", "nachrichten", "whatsapp"}},
	{ID: "video-calls", Group: "communication", Title: "Video calls", Says: "Talk by video or voice and share a screen.",
		words: []string{"video", "video call", "video conference", "meetings online", "zoom", "google meet", "jitsi", "bigbluebutton", "webinar",
			"video calls", "videokonferenz", "videokonferenzen", "videoanruf", "videoanrufe", "videocall", "videocalls", "online meetings", "besprechungen"}},
	{ID: "calendar", Group: "communication", Title: "Calendar", Says: "Keep appointments and share calendars with colleagues.",
		words: []string{"calendars", "appointments", "schedule", "google calendar", "caldav",
			"appointment", "termin", "termine", "kalender", "terminplanung", "dienstplan"}},
	{ID: "contacts", Group: "communication", Title: "Contacts", Says: "A shared address book of people and companies.",
		words: []string{"address book", "carddav", "phone numbers",
			"kontakte", "adressbuch", "telefonnummern", "adressen"}},

	{ID: "file-storage", Group: "files", Title: "Files and sharing", Says: "Store files, keep them the same on every device and share them.",
		words: []string{"files", "file", "file sharing", "file storage", "cloud storage", "file sync", "dropbox", "google drive", "onedrive", "sharepoint", "nextcloud", "owncloud", "opencloud", "seafile",
			"share files", "drawings", "plans", "datei", "dateien", "ordner", "pläne", "baupläne", "bauzeichnungen", "zeichnungen", "unterlagen", "ablage", "netzlaufwerk"}},
	{ID: "office-editing", Group: "files", Title: "Office documents", Says: "Write texts, spreadsheets and slides in the browser, also several people at once.",
		words: []string{"spreadsheet", "spreadsheets", "word processor", "presentation", "presentations", "slides", "google docs", "office 365", "microsoft 365", "word", "excel", "powerpoint", "collabora", "onlyoffice",
			"tabelle", "tabellen", "excel-listen", "präsentation", "präsentationen", "textverarbeitung", "angebote schreiben"}},
	{ID: "document-archive", Group: "files", Title: "Document archive", Says: "Keep scans, letters and receipts and find them again by their text.",
		words: []string{"scans", "scan", "paperless", "document management", "dms", "archive", "ocr", "docspell", "mayan",
			"belege", "belegarchiv", "archiv", "dokumentenverwaltung", "dokumentenmanagement"}},
	{ID: "wiki", Group: "files", Title: "Wiki and handbook", Says: "Pages that hold what the company knows: handbooks, how-tos, processes.",
		words: []string{"knowledge base", "handbook", "manual", "intranet", "documentation", "confluence", "notion", "bookstack", "wiki.js", "outline", "xwiki", "mediawiki",
			"how-tos", "processes", "handbuch", "anleitungen", "prozesse", "wissensdatenbank", "dokumentation"}},
	{ID: "notes", Group: "files", Title: "Notes and shared drafts", Says: "Write things down quickly, alone or together in one text.",
		words: []string{"note", "notepad", "meeting notes", "pad", "pads", "markdown", "evernote", "onenote", "etherpad", "hedgedoc", "memos", "joplin", "obsidian",
			"notes", "notiz", "notizen", "protokoll", "protokolle", "mitschriften"}},
	{ID: "forms", Group: "files", Title: "Forms and surveys", Says: "Ask people something and collect the answers.",
		words: []string{"form", "survey", "surveys", "questionnaire", "poll", "polls", "feedback", "google forms", "typeform", "limesurvey", "formbricks",
			"formular", "formulare", "umfrage", "umfragen", "fragebogen"}},
	{ID: "e-signature", Group: "files", Title: "E-signatures", Says: "Have contracts and papers signed online.",
		words: []string{"signature", "signatures", "sign contracts", "esign", "contract signing", "docusign", "documenso", "docuseal",
			"unterschrift", "unterschriften", "unterschreiben", "signieren"}},

	{ID: "projects", Group: "work", Title: "Projects and tasks", Says: "Plan work, hand out tasks and see how far they are, as a list or a board.",
		words: []string{"project", "project management", "task", "tasks", "to-do", "todo", "todos", "to do list", "board", "boards", "kanban", "gantt", "trello", "asana", "jira", "monday", "clickup", "basecamp", "todoist", "planner", "vikunja", "kaneo", "planka", "wekan", "openproject",
			"projects", "who does what", "deadlines", "projekt", "projekte", "aufgabe", "aufgaben", "wer macht was", "baustelle", "baustellen", "construction site", "construction sites"}},
	{ID: "time-tracking", Group: "work", Title: "Time tracking", Says: "Record hours worked, by person, project or customer.",
		words: []string{"time sheet", "timesheet", "timesheets", "working hours", "track hours", "toggl", "clockify", "kimai",
			"zeiterfassung", "arbeitszeit", "arbeitszeiten", "stundenzettel"}},
	{ID: "whiteboard", Group: "work", Title: "Whiteboard and diagrams", Says: "Draw and think together on one canvas, or make diagrams.",
		words: []string{"diagram", "diagrams", "flowchart", "mind map", "miro", "visio", "excalidraw", "draw.io", "drawio",
			"skizzen", "ablaufdiagramm"}},

	{ID: "crm", Group: "customers", Title: "Customer relations", Says: "Keep customers, deals and what was agreed with them.",
		words: []string{"crm", "customers", "leads", "sales", "deals", "salesforce", "hubspot", "pipedrive", "espocrm", "suitecrm", "twenty",
			"kunden", "kundenverwaltung", "kundendaten", "vertrieb", "interessenten"}},
	{ID: "helpdesk", Group: "customers", Title: "Helpdesk", Says: "Answer customers' or colleagues' questions as tickets.",
		words: []string{"help desk", "ticket", "tickets", "customer support", "support desk", "live chat", "zendesk", "freshdesk", "zammad", "chatwoot", "freescout",
			"kundenanfragen", "anfragen", "support-anfragen", "reklamationen"}},
	{ID: "newsletter", Group: "customers", Title: "Newsletter", Says: "Send mailings to many people and see what was read.",
		words: []string{"newsletters", "mailing", "mailing list", "campaign", "campaigns", "email marketing", "mailchimp", "brevo", "listmonk", "mautic",
			"rundmail", "rundmails", "rundbrief"}},
	{ID: "website", Group: "customers", Title: "Website", Says: "The company's pages on the internet, or a blog.",
		words: []string{"web site", "homepage", "blog", "cms", "landing page", "wordpress", "ghost", "squarespace", "wix", "webflow", "typo3", "joomla", "drupal",
			"webseite", "internetseite"}},
	{ID: "analytics", Group: "customers", Title: "Visitor analytics", Says: "See who visits a website or uses a product, and what they do there.",
		words: []string{"analytics", "web analytics", "product analytics", "visitors", "who visits", "visits", "traffic", "page views", "pageviews", "website statistics", "google analytics", "umami", "plausible", "matomo", "posthog", "fathom",
			"besucherzahlen", "webseitenbesucher"}},
	{ID: "shop", Group: "customers", Title: "Online shop", Says: "Sell goods or services on the internet.",
		words: []string{"shop", "store", "e-commerce", "ecommerce", "webshop", "shopify", "woocommerce", "shopware", "medusa",
			"onlineshop", "online-shop"}},
	{ID: "booking", Group: "customers", Title: "Booking", Says: "Let others book an appointment, a room or a seat.",
		words: []string{"bookings", "book a meeting", "appointment booking", "reservation", "reservations", "room booking", "calendly", "cal.com", "doodle", "easyappointments",
			"buchung", "buchungen", "terminbuchung", "reservierung", "reservierungen", "online-termine"}},

	{ID: "invoices", Group: "finance", Title: "Invoices", Says: "Write offers and invoices and see which are paid.",
		words: []string{"invoice", "invoicing", "billing", "bills", "offers", "quotes", "invoice ninja", "invoiceninja", "stripe invoicing", "freshbooks",
			"rechnung", "rechnungen", "angebote", "angebot"}},
	{ID: "accounting", Group: "finance", Title: "Accounting", Says: "Keep the books: accounts, taxes, the year's figures.",
		words: []string{"bookkeeping", "books", "ledger", "taxes", "payroll", "lohnabrechnung*", "gehaltsabrechnung*", "lohnbuchhaltung", "quickbooks", "xero", "datev", "lexware", "firefly", "akaunting",
			"buchhaltung", "steuern", "buchführung"}},
	{ID: "expenses", Group: "finance", Title: "Expenses", Says: "Hand in receipts and travel costs and get them back.",
		words: []string{"expense", "receipts", "travel costs", "reimbursement", "expensify",
			"spesen", "reisekosten", "quittungen"}},
	{ID: "erp", Group: "finance", Title: "Stock and orders", Says: "Goods, stock, purchases and orders in one place (ERP).",
		words: []string{"erp", "inventory", "warehouse", "stock", "purchasing", "cash register", "point of sale", "kasse", "kassensystem*", "odoo", "erpnext", "dolibarr", "sap", "inventree", "assets",
			"lager", "warenwirtschaft", "bestellungen", "lagerbestand"}},

	{ID: "staff", Group: "people", Title: "Staff records", Says: "Who works here, in which role, with their papers.",
		words: []string{"hr", "human resources", "employees", "staff directory", "org chart", "personio", "bamboohr", "orangehrm",
			"personalakte", "personalakten", "mitarbeiterdaten"}},
	{ID: "absences", Group: "people", Title: "Absences", Says: "Ask for leave, report sick and see who is away.",
		words: []string{"absence", "leave", "vacation", "vacations", "holiday", "holidays", "sick leave", "time off",
			"urlaub", "urlaubsanträge", "abwesenheit", "abwesenheiten", "krankmeldung", "krankmeldungen"}},
	{ID: "recruiting", Group: "people", Title: "Recruiting", Says: "Open positions, applications and interviews.",
		words: []string{"applicants", "applications", "jobs page", "hiring", "ats", "greenhouse", "opencats",
			"bewerbung", "bewerbungen", "bewerber", "stellenanzeigen"}},
	{ID: "training", Group: "people", Title: "Courses and training", Says: "Teach: courses, lessons and tests.",
		words: []string{"course", "courses", "e-learning", "elearning", "lms", "onboarding", "lessons", "moodle", "classroom",
			"schulung", "schulungen", "kurse", "einarbeitung"}},

	{ID: "dashboards", Group: "data", Title: "Dashboards and reports", Says: "Turn numbers from other systems into charts and reports.",
		words: []string{"dashboard", "reports", "reporting", "charts", "statistics", "bi", "business intelligence", "power bi", "tableau", "metabase", "grafana", "superset",
			"auswertung", "auswertungen", "kennzahlen", "berichte"}},
	{ID: "tables", Group: "data", Title: "Tables and small databases", Says: "Build lists and simple tools on a database without code.",
		words: []string{"database", "databases", "low-code", "no-code", "airtable", "nocodb", "baserow", "appsmith", "budibase", "tooljet",
			"datenbank", "datenbanken"}},
	{ID: "automation", Group: "data", Title: "Automation", Says: "Let one system start work in another by itself.",
		words: []string{"automations", "automate", "workflow", "workflows", "integration", "integrations", "zapier", "make.com", "n8n", "node-red", "activepieces", "windmill",
			"automatisierung", "automatisieren"}},
	{ID: "ai-assistant", Group: "data", Title: "AI assistant", Says: "Ask a language model questions and work with it on texts.",
		words: []string{"ai", "ai chat", "chatgpt", "claude", "copilot", "llm", "language model", "open webui", "librechat", "anythingllm", "dify",
			"ki", "ki-assistent"}},
	{ID: "ai-quality", Group: "data", Title: "AI quality", Says: "See what an AI did for each answer, score the answers and compare versions.",
		words: []string{"ai observability", "llm observability", "llm traces", "ai traces", "evals", "llm evals", "ai evals", "prompt management", "langfuse", "langsmith", "opik", "phoenix", "helicone", "langwatch"}},

	{ID: "photos", Group: "media", Title: "Photos and videos", Says: "Keep pictures and videos, sort them and show them.", With: "file-storage",
		words: []string{"photo", "pictures", "images", "video library", "gallery", "google photos", "immich", "photoprism", "jellyfin", "plex", "peertube",
			"photos", "videos", "foto", "fotos", "bilder"}},
	{ID: "design", Group: "media", Title: "Design", Says: "Draw screens, graphics and print.",
		words: []string{"graphics", "graphic design", "mockups", "prototype", "figma", "canva", "adobe", "penpot",
			"entwürfe", "grafik", "grafiken"}},

	{ID: "code", Group: "development", Title: "Code", Says: "Keep source code, with its history and reviews.",
		words: []string{"git", "code hosting", "repository", "repositories", "source code", "github", "gitlab", "bitbucket", "gitea", "forgejo",
			"quellcode", "programmieren", "programmcode"}},
	{ID: "builds", Group: "development", Title: "Builds and tests", Says: "Build, test and ship software by itself (CI).",
		words: []string{"ci", "ci/cd", "pipeline", "pipelines", "continuous integration", "jenkins", "github actions", "woodpecker", "drone"}},
	{ID: "issues", Group: "development", Title: "Issues", Says: "Collect bugs and wishes for software and work them off.",
		words: []string{"issue", "bug", "bugs", "bug tracker", "issue tracker", "linear", "redmine", "youtrack", "bugzilla", "sentry"}},
	{ID: "packages", Group: "development", Title: "Package registry", Says: "Keep finished builds, packages and container images.",
		words: []string{"registry", "container registry", "artifacts", "docker hub", "harbor", "nexus", "artifactory", "verdaccio"}},

	{ID: "passwords", Group: "it", Title: "Passwords", Says: "Keep passwords safe and share them with the right people.",
		words: []string{"password", "password manager", "vault", "1password", "lastpass", "bitwarden", "vaultwarden", "passbolt", "keepass",
			"passwords", "passwort", "passwörter", "zugangsdaten"}},
	{ID: "monitoring", Group: "it", Title: "Monitoring", Says: "Watch websites and systems and warn when one is down.",
		Cell: "The cell watches its own machines and apps and warns you.",
		words: []string{"uptime", "status page", "health checks", "alerts", "pingdom", "uptimerobot", "uptime kuma", "zabbix", "nagios", "checkmk", "prometheus",
			"überwachung", "erreichbarkeit"}},
	{ID: "backup", Group: "it", Title: "Backup", Says: "Copy data of computers and systems to a safe place.",
		Cell: "The cell backs up its own apps every day.",
		words: []string{"backups", "back up", "restore", "veeam", "borg", "duplicati", "restic", "urbackup",
			"datensicherung", "sicherung", "sicherungen"}},
}

// Get is the job of that id.
func Get(id string) (Capability, bool) {
	i := slices.IndexFunc(List, func(c Capability) bool { return c.ID == id })
	if i < 0 {
		return Capability{}, false
	}
	return List[i], true
}

// Sort puts ids in the order of List and drops doubles and unknown ones.
func Sort(ids []string) []string {
	out := []string{}
	for _, c := range List {
		if slices.Contains(ids, c.ID) {
			out = append(out, c.ID)
		}
	}
	return out
}

// For are the jobs text asks for, in a person's words ("something like
// Trello", "write an invoice"), by the words people use for each; none when
// it names none. It compares whole words, so "formula" asks for no form; of
// a link or an image it takes the project's name, not who hosts it.
func For(text string) []string {
	if c, ok := Get(strings.TrimSpace(text)); ok {
		return []string{c.ID}
	}
	var in []string
	for _, part := range strings.Fields(text) {
		in = append(in, words(project(part))...)
	}
	out := []string{}
	for _, c := range List {
		if slices.ContainsFunc(append([]string{c.Title, c.ID}, c.words...), func(w string) bool { return holds(in, words(w)) }) {
			out = append(out, c.ID)
		}
	}
	return out
}

// project is the part of a link or an image that names what it is:
// "wiki:2.1" of "ghcr.io/team/wiki:2.1". Any other text stays as it is.
func project(s string) string {
	_, rest, link := strings.Cut(s, "://")
	if !link {
		rest = s
	}
	host, path, ok := strings.Cut(rest, "/")
	if !ok || !link && !strings.Contains(host, ".") {
		return s
	}
	if _, name, ok := strings.Cut(strings.Trim(path, "/"), "/"); ok {
		return name
	}
	return path
}

// Names is whether text names what is called name, in whole words.
func Names(text, name string) bool { return holds(words(text), words(name)) }

// small are words around an app's name when a person asks for it, in English
// and German: "where is our notes app".
var small = strings.Fields("a an the my our your is are where what which do we have to for of in on and or with please app apps application program tool " +
	"ein eine einen der die das den dem mein meine unser unsere unseren ist sind wo was welche haben wir zu für von im in am und oder mit bitte anwendung programm")

// Called is whether text calls an app with one of names by a part of its
// name (E-845): every word of text but the small ones begins a word of the
// names, so "notes" and "our notes app" find "E2E notes", and "sales notes"
// does not. A plural of a word there counts, of three letters or more.
func Called(text string, names ...string) bool {
	in := words(strings.Join(names, " "))
	asked := slices.DeleteFunc(words(text), func(w string) bool { return slices.Contains(small, w) })
	if len(asked) == 0 {
		return false
	}
	for _, w := range asked {
		if !slices.ContainsFunc(in, func(have string) bool {
			return have == w || len(w) >= 3 && strings.HasPrefix(have, w) || len(have) >= 3 && w == have+"s"
		}) {
			return false
		}
	}
	return true
}

// words splits s into lower case words; a dot or a hyphen splits too, so
// "to-do" and "to do" are the same.
func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// holds is whether phrase stands in in, word by word.
func holds(in, phrase []string) bool {
	for i := 0; len(phrase) > 0 && i+len(phrase) <= len(in); i++ {
		if slices.Equal(in[i:i+len(phrase)], phrase) {
			return true
		}
	}
	return false
}
