package appdata

import (
	"regexp"
	"slices"
	"strings"

	"github.com/eigen-hq/eigen-platform/internal/connector"
)

// The rule that says how a table is read: from its columns' names and types
// and a sample of its rows, without knowing the app.
var (
	// timeName is a column that holds when something was or is.
	timeName = regexp.MustCompile(`(?i)(^|_)(at|on|ts|date|time|timestamp|mtime|ctime|created|updated|modified|changed|edited|due|deadline|start|end|begin|birthday|expires?|datum|frist)(_|$)|(?i)(date|time|timestamp)$|[a-z](At|On)$`)
	// changedName orders a table's rows by how new they are, best first.
	changedName = []*regexp.Regexp{
		regexp.MustCompile(`(?i)^(last_?)?(updated?|modified|modification|changed?|edited|mtime)(_?(at|on|ts|time|date|timestamp))?$|(?i)^(last_?(change|update|edit|modified)|time_?updated|updated_unix)`),
		regexp.MustCompile(`(?i)^(created?|creation|inserted|posted|published|date|timestamp|time|ctime)(_?(at|on|ts|time|date|timestamp|unix))?$|(?i)^time_?created`),
	}
	deletedName = regexp.MustCompile(`(?i)^(is_?)?(deleted|trashed|removed|soft_?deleted)(_?(at|on|time|date|ts))?$|^(del|trash)$`)
	titleNames  = []string{"title", "subject", "display_name", "displayname", "full_name", "fullname", "name", "headline", "heading", "summary", "label", "caption", "filename", "file_name", "original_name", "topic", "titel", "betreff", "bezeichnung", "username", "login", "number", "reference", "code"}
	textName    = regexp.MustCompile(`(?i)^(content|contents|body|text|description|desc|message|note|notes|comment|comments|markdown|html|details?|about|bio|summary|excerpt|abstract|answer|question|instructions?|beschreibung|inhalt|notiz|kommentar|nachricht)(_?(text|html|md|markdown|raw|json|plain|long))?$|_(content|body|text|description|notes?|comment|message)$`)
	// telling facts make a row without a text worth finding: a contact, an
	// invoice, an appointment.
	telling = regexp.MustCompile(`(?i)(e?mail|phone|mobile|telephone|telefon|fax|address|street|city|zip|postal|country|website|company|organi[sz]ation|employer|due|deadline|start|end|birthday|location|place|amount|total|price|sum|cost|net|gross|betrag|hours|quantity|currency|iban|vat|priority|status|state)`)
	// dull columns say nothing to people.
	dull = regexp.MustCompile(`(?i)^(id|uid|uuid|guid|key|pk|rowid|oid|slug|position|pos|order|ordering|sort|sort_?order|rank|index|idx|weight|version|revision|lock_?version|etag|checksum|color|colour|hex_?color|icon|avatar|image|thumbnail|cover|theme|locale|language|lang|timezone|time_?zone|ip|ip_?address|user_?agent|mime|mime_?type|mimetype|content_?type|size|width|height|depth|level|lft|rgt|type_?id|parent|path|url|uri|href|link|permalink|referer|format|class|css|style|layout|template|settings|config|configuration|options|preferences|meta|metadata|properties|payload|data|raw|cache|etc|extra|flags?|counter|count|num|hits|views|(last_?)(seen|viewed|visited|visit|accessed|access|used|login|read|activity|active|sync|synced|checked)(_?(at|on|ts|time|date))?|view_?count|read_?count)$|(_|^)(count|uuid|guid|uid|color|colour|icon|avatar|url|uri|ip|position|order|hash|version|size|index)$|^bucket|blurhash`)
	// machine are the words in the name of a table a program keeps for
	// itself.
	machine = map[string]bool{}
	// people are those of its accounts.
	people = map[string]bool{"user": true, "users": true, "account": true, "accounts": true, "login": true, "logins": true, "admins": true, "admin": true}
)

func init() {
	for _, w := range strings.Fields(`session sessions token tokens migration migrations migrator schema cache caches lock locks job jobs queue queues worker workers
		activity activities metadata props properties cron log logs audit audits auditlog setting settings config configs configuration option options preference preferences webhook webhooks oauth oauth2 oidc saml ldap idp sso
		credential credentials password passwords key keys secret secrets permission permissions privilege privileges role roles acl acls grant grants policy policies
		stat stats statistic statistics metric metrics heartbeat notification notifications subscription subscriptions reset resets verification verifications identity identities
		revision revisions history histories snapshot snapshots version versions outbox inbox_state search fts index indexes sequence sequences plugin plugins extension extensions
		device devices login_attempts throttle ratelimit backup backups upload_sessions feature flags filter filters view views layout layouts favorite favorites favourite favourites license licenses changelog databasechangelog databasechangeloglock knex sequelize prisma alembic flyway django jobs_history temp tmp`) {
		machine[w] = true
	}
}

// reading is how a table is read.
type reading struct {
	t *table
	// title names a row, texts are what people wrote in it, facts the
	// columns told beside.
	title string
	texts []string
	facts []string
	// changed orders the rows, deleted marks those in the app's bin.
	changed string
	deleted []string
	// seen is the condition of the rows everyone in the app sees, empty for
	// all of them.
	seen string
	// skip is why none of it goes to the index, one of the words below.
	skip string
}

const (
	// A program's own table or its accounts: no one looks into it.
	skipMachine = "machine"
	// A list the others point to (labels, columns of a board): its names
	// stand in them.
	skipNames = "names"
	skipEmpty = "empty"
	skipLeft  = connector.LeftOut
)

// asked are the columns the platform may read: never one that holds bytes
// or by its name a secret.
func (t *table) asked() []string {
	var out []string
	for _, c := range t.cols {
		if c.kind != kindOther && c.kind != kindBytes && !secretWords.MatchString(c.name) || slices.Contains(t.key, c.name) {
			out = append(out, c.name)
		}
	}
	return out
}

// decide reads how t is to be read from a sample of its rows, each by
// column. One the app's manifest names holds what people wrote, whatever its
// name and columns look like.
func decide(t *table, sample []map[string]any, named bool) *reading {
	r := &reading{t: t}
	secrets := slices.ContainsFunc(t.cols, func(c column) bool { return secretWords.MatchString(c.name) })
	names := tokens(t.name)
	isMachine := slices.ContainsFunc(names, func(w string) bool { return machine[w] })
	isAccounts := isPeople(t.name)

	// What the sample says of each column.
	type seen struct{ filled, prose, wordy, long int }
	by := map[string]*seen{}
	for _, c := range t.cols {
		s := &seen{}
		by[c.name] = s
		if c.kind != kindText && c.kind != kindData || secretWords.MatchString(c.name) {
			continue
		}
		for _, row := range sample {
			v := say(row[c.name], c.kind, c.name)
			if v == "" {
				continue
			}
			s.filled++
			if c.kind == kindData || v[0] == '{' || v[0] == '[' || isCard(v) {
				v = written(v, c.kind)
			}
			if prose(v) || isCard(say(row[c.name], c.kind, c.name)) {
				s.prose++
			}
			if wordy(v) {
				s.wordy++
			}
			if len(v) > 200 {
				s.long++
			}
		}
	}
	for _, re := range changedName {
		if i := slices.IndexFunc(t.cols, func(c column) bool {
			return (c.kind == kindTime || c.kind == kindNumber) && re.MatchString(c.name)
		}); i >= 0 {
			r.changed = t.cols[i].name
			break
		}
	}
	r.deleted = deletedOf(t)
	for _, n := range titleNames {
		i := slices.IndexFunc(t.cols, func(c column) bool {
			return strings.EqualFold(strings.Join(own(c.name, names), "_"), n) && (c.kind == kindText || c.kind == kindNumber && n == "number")
		})
		if i < 0 || secretWords.MatchString(t.cols[i].name) {
			continue
		}
		if s := by[t.cols[i].name]; s.filled == 0 || s.wordy*2 >= s.filled || n == "number" || n == "code" || n == "reference" {
			r.title = t.cols[i].name
			break
		}
	}
	anyProse := false
	for _, c := range t.cols {
		s := by[c.name]
		if s.filled == 0 || c.name == r.title {
			continue
		}
		if s.prose*4 >= s.filled || textName.MatchString(strings.Join(own(c.name, names), "_")) && (s.prose > 0 || s.wordy*2 >= s.filled) {
			// A list of words beside a title is a fact, not a text.
			if r.texts = append(r.texts, c.name); s.prose > 0 {
				anyProse = true
			}
		}
	}
	told := 0
	for _, c := range t.cols {
		if c.kind == kindOther || c.kind == kindBytes || c.kind == kindData || c.name == r.title || slices.Contains(r.texts, c.name) || slices.Contains(t.key, c.name) && c.of == "" ||
			secretWords.MatchString(c.name) || dull.MatchString(c.name) || slices.Contains(r.deleted, c.name) || c.name == r.changed && changedName[0].MatchString(c.name) {
			continue
		}
		if r.facts = append(r.facts, c.name); telling.MatchString(c.name) && c.of == "" {
			told++
		}
	}
	switch {
	case !named && (isMachine || isAccounts && (secrets || !anyProse) || secrets && !anyProse) || len(t.key) == 0:
		r.skip = skipMachine
	case len(sample) == 0:
		r.skip = skipEmpty
	case !anyProse && (r.title == "" || told == 0):
		r.skip = skipNames
	}
	return r
}

// deletedOf are the columns that mark a row as in the app's bin.
func deletedOf(t *table) []string {
	var out []string
	for _, c := range t.cols {
		if deletedName.MatchString(c.name) && c.kind != kindOther {
			out = append(out, c.name)
		}
	}
	return out
}

// own is a column's name without its table's: post_title of wp_posts is the
// title.
func own(col string, table []string) []string {
	ws := tokens(col)
	if len(ws) > 1 && slices.ContainsFunc(table, func(t string) bool { return strings.TrimSuffix(t, "s") == strings.TrimSuffix(ws[0], "s") }) {
		return ws[1:]
	}
	return ws
}

var kindWords = []struct {
	kind  string
	words string
}{
	{"ticket", "task tasks issue issues ticket tickets todo todos case cases incident incidents bug bugs aufgabe aufgaben"},
	{"company", "company companies organisation organisations organization organizations supplier suppliers vendor vendors firma firmen"},
	{"person", "contact contacts person persons people customer customers client clients employee employees kontakt kontakte"},
}

// kindOfTable is what the index calls a row of the table.
func kindOfTable(name string) string {
	ws := tokens(name)
	if len(ws) == 0 {
		return "document"
	}
	for _, k := range kindWords {
		// The last word says what it is: a task_comment is no task.
		if slices.Contains(strings.Fields(k.words), ws[len(ws)-1]) {
			return k.kind
		}
	}
	return "document"
}
