package api

import (
	"cmp"
	"maps"
	"math"
	"net/http"
	"slices"
	"strings"
	"sync"
	"unicode"
)

// People say "an account for a program", "the laptop was stolen" or "make
// Anna an admin"; the contract says machine, device and group. Finding an
// operation by the words of a job (E-894) is the way to everything without a
// tool of its own, for the cell's agents and for people's own assistants, so
// it has to understand those words. TestFindsWhatPeopleMean holds what people
// say; a request that found nothing useful goes in there, and its word below.

// alike are words that mean the same thing here, each line with the
// contract's own word first. A word of the job stands for all of its line,
// most for the first.
var alike = [][]string{
	{"user", "person", "people", "employee", "staff", "colleague", "coworker", "member", "worker", "hire", "starter", "human"},
	{"guest", "outside", "outsider", "external", "adviser", "advisor", "accountant", "freelancer", "contractor", "agency", "consultant"},
	{"account", "user", "login"},
	{"machine account", "program", "tool", "script", "robot", "bot", "service account", "technical user", "automation", "integration", "daemon"},
	{"invite", "onboard", "welcome", "join"},
	{"leave", "offboard", "resign", "quit", "fire", "depart", "dismiss"},
	{"group", "department", "team", "division", "role", "admin", "administrator", "manager", "auditor"},
	{"device", "notebook", "laptop", "computer", "pc", "desktop", "workstation"},
	{"lost", "stolen", "lose", "theft", "missing", "stole", "left"},
	{"erase", "wipe"},
	{"machine", "server", "node", "vps", "hardware", "host"},
	{"second factor", "2fa", "mfa", "totp", "authenticator", "otp", "passkey"},
	{"password", "credential", "passphrase"},
	{"sign in", "login", "signin", "log in", "sso", "logon"},
	{"budget", "limit", "spend", "cost", "money", "cap", "bill", "price", "expensive", "invoice"},
	{"models", "ai", "llm", "gpt", "chatgpt", "claude", "gemini", "openai", "anthropic", "mistral"},
	{"provider", "vendor"},
	{"channel", "slack", "teams", "matrix", "telegram", "webhook", "notify", "notification", "alarm"},
	{"warning", "alert"},
	{"backup", "snapshot"},
	{"restore", "recover", "bring back", "roll back", "rollback"},
	{"undo", "revert", "take back"},
	{"update", "upgrade", "patch", "version"},
	{"automatic", "automatically", "itself", "window", "night", "schedule"},
	{"place", "location", "country", "germany", "region", "office"},
	{"block", "ban", "deny", "forbid"},
	{"export", "takeout", "take along", "copy of everything"},
	{"move out", "migrate", "another hoster", "other hoster", "switch hoster"},
	{"domain", "address", "url", "hostname", "subdomain"},
	{"actions", "log", "history", "audit", "who changed", "who did"},
	{"security", "safe", "secure", "hacked", "attack"},
	{"support", "helpdesk"},
	{"company", "firm", "organisation", "organization", "business", "logo", "branding"},
	{"web", "internet", "online", "browse"},
	{"key", "token", "secret"},
	{"database", "sql", "postgres", "excel", "bi", "tableau"},
	{"pause", "stop", "suspend", "switch off", "turn off", "disable", "sleep"},
	{"start", "resume", "switch on", "turn on", "enable", "wake"},
	{"remove", "delete", "uninstall", "get rid"},
	{"install", "add", "set up", "get", "buy", "book"},
	{"create", "make", "add", "new", "open"},
	{"set", "change", "switch", "edit", "rename", "adjust", "configure"},
	{"access", "right", "permission", "allowed", "may", "share"},
	{"context", "knowledge", "note", "wiki entry", "policy", "howto"},
	{"mailbox", "inbox", "email", "mail"},
	{"shared mailbox", "team mailbox", "info address"},
	{"wifi", "wlan", "wireless", "wi fi"},
	{"file", "document", "attachment", "folder"},
	{"disk", "storage", "space", "full"},
	{"assistant", "helper"},
	{"preferences", "quiet", "language", "notifications", "mute"},
	{"malware", "virus", "infected", "trojan"},
	{"vulnerability", "cve", "hole"},
	{"repository", "repo", "git", "github", "gitlab"},
	{"deploy", "publish", "ship", "release"},
	{"evidence", "auditor", "compliance", "proof", "gdpr", "iso"},
	{"round", "check up", "checkup", "patrol"},
	{"log", "error", "crash"},
	{"goes", "go", "sent", "travel"},
}

// smallWords say nothing about a job.
var smallWords = map[string]bool{"a": true, "an": true, "the": true, "of": true, "to": true, "for": true, "in": true, "on": true, "and": true, "or": true,
	"my": true, "our": true, "is": true, "it": true, "with": true, "from": true, "by": true, "how": true, "do": true, "i": true, "can": true, "all": true,
	"we": true, "us": true, "me": true, "his": true, "her": true, "their": true, "this": true, "that": true, "someone": true, "something": true, "be": true,
	"are": true, "was": true, "has": true, "have": true, "what": true, "where": true, "which": true, "at": true, "please": true, "need": true, "want": true,
	"cannot": true, "not": true, "now": true, "more": true, "today": true, "who": true, "s": true, "t": true}

// What a word of the job counts by where the operation says it.
const (
	inText  = 1.0
	inPath  = 4.0
	inFirst = 5.0
	inName  = 8.0
)

// findable is where a word of an operation stands, by its stem: how much a
// hit there counts.
type findable struct {
	op    *callable
	words map[string]float64
}

// finder is the contract made searchable.
type finder struct {
	ops []findable
	// rare is how much a word tells: one that stands everywhere (set, app)
	// tells little.
	rare map[string]float64
	// same are the words that mean the same as one, by its stem.
	same map[string][]way
}

// way is one way to say a thing, by the stems of its words; ours is the one
// the contract uses.
type way struct {
	words []string
	ours  bool
}

var finding = sync.OnceValues(func() (*finder, error) {
	ops, err := callables()
	if err != nil {
		return nil, err
	}
	f := &finder{rare: map[string]float64{}, same: map[string][]way{}}
	for _, id := range slices.Sorted(maps.Keys(ops)) {
		op := ops[id]
		x := findable{op: op, words: map[string]float64{}}
		add := func(text string, counts float64) {
			for _, w := range strings.Fields(wordsOf(text)) {
				if w = stem(w); x.words[w] < counts {
					x.words[w] = counts
				}
			}
		}
		add(op.Description, inText)
		add(op.Path, inPath)
		add(firstSentence(op.Description), inFirst)
		add(apart(op.ID), inName)
		f.ops = append(f.ops, x)
		for w := range x.words {
			f.rare[w]++
		}
	}
	for w, n := range f.rare {
		f.rare[w] = math.Log(1 + float64(len(f.ops))/n)
	}
	for _, line := range alike {
		var all []way
		for i, term := range line {
			all = append(all, way{words: stems(term), ours: i == 0})
		}
		for _, w := range all {
			k := strings.Join(w.words, " ")
			f.same[k] = append(f.same[k], all...)
		}
	}
	return f, nil
})

// apart is an operation's name in words: "set device wi fi".
func apart(id string) string {
	var b strings.Builder
	for _, r := range id {
		if unicode.IsUpper(r) {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

func stems(s string) []string {
	var out []string
	for _, w := range strings.Fields(wordsOf(s)) {
		out = append(out, stem(w))
	}
	return out
}

// stem is a word without the ending that makes it another form of itself.
func stem(w string) string {
	for _, end := range []string{"ings", "ing", "ies", "ed", "es", "s", "y", "e"} {
		if rest, ok := strings.CutSuffix(w, end); ok && len(rest) >= 3 {
			return rest
		}
	}
	return w
}

// jobWords are the words of a job that tell something.
func jobWords(job string) []string {
	return slices.DeleteFunc(strings.Fields(wordsOf(job)), func(w string) bool { return smallWords[w] })
}

// meanings are the things a job names, each with the ways to say it: the
// words as they stand first, then what means the same.
func (f *finder) meanings(job string) [][]way {
	words := strings.Fields(wordsOf(job))
	var out [][]way
	for i := 0; i < len(words); i++ {
		// Two words that are one thing: second factor, sign in.
		if i+1 < len(words) {
			two := []string{stem(words[i]), stem(words[i+1])}
			if same := f.same[strings.Join(two, " ")]; same != nil {
				out = append(out, append([]way{{words: two}}, same...))
				i++
				continue
			}
		}
		if smallWords[words[i]] {
			continue
		}
		one := []string{stem(words[i])}
		out = append(out, append([]way{{words: one}}, f.same[one[0]]...))
	}
	return out
}

// found are the operations that do what the words of a job ask for, the best
// first, and whether the first is sure to be meant: it says every part of the
// job up front. No table knows all words, so otherwise whoever asks gets the
// names of everything besides and picks.
func found(ops map[string]*callable, job string) (hits []*callable, sure bool) {
	f, err := finding()
	if err != nil {
		return nil, false
	}
	means := f.meanings(job)
	score := map[*callable]float64{}
	named := map[*callable]int{}
	plain := map[*callable]int{}
	for _, x := range f.ops {
		if ops[x.op.ID] == nil {
			continue
		}
		for _, ways := range means {
			best, first := 0.0, false
			for i, way := range ways {
				n, least := 0.0, inName
				for _, w := range way.words {
					at := x.words[w]
					if at == 0 {
						n, least = 0, 0
						break
					}
					n += at * f.rare[w]
					least = min(least, at)
				}
				first = first || least >= inPath && (i == 0 || way.ours)
				switch {
				case i == 0:
				case way.ours:
					n *= 0.8
				default:
					n *= 0.4
				}
				best = max(best, n/float64(len(way.words)))
			}
			if best > 0 {
				score[x.op] += best
				named[x.op]++
			}
			if first {
				plain[x.op]++
			}
		}
		if score[x.op] > 0 {
			// One that has every part of the job beats one that has a
			// single part of it many times, and doing something is no
			// reading; one that says it begins the change is none either.
			score[x.op] *= float64(named[x.op]) / float64(len(means))
			begins := strings.Fields(wordsOf(x.op.Description))
			if reads := x.op.Method == http.MethodGet && (len(begins) == 0 || !slices.Contains(doing, begins[0])); reads && says(job, doing) || !reads && says(job, looking) || x.op.Closed != "" {
				score[x.op] *= 0.6
			}
			hits = append(hits, x.op)
		}
	}
	slices.SortFunc(hits, func(a, b *callable) int {
		return cmp.Or(cmp.Compare(score[b], score[a]), strings.Compare(a.ID, b.ID))
	})
	hits = hits[:min(len(hits), maxFound)]
	return hits, len(hits) > 0 && plain[hits[0]] == len(means)
}

// doing are the words that ask to change something, looking those that only
// want to know.
var (
	doing = []string{"set", "change", "add", "create", "make", "new", "remove", "delete", "stop", "start", "reset", "invite", "lock", "block", "unblock", "give", "take",
		"turn", "switch", "allow", "send", "connect", "move", "rename", "undo", "restore", "install", "uninstall", "update", "let", "force", "wipe", "back", "export", "share", "leave", "leaves"}
	looking = []string{"who", "what", "where", "how", "which", "show", "list", "see", "when", "why", "is"}
)

func says(job string, words []string) bool {
	return slices.ContainsFunc(strings.Fields(wordsOf(job)), func(w string) bool { return slices.Contains(words, w) })
}

// areasOf are the names of all operations open to an AI whose person can call
// them, by the part of the platform they are about.
func areasOf(ops map[string]*callable, can func(*callable) bool) map[string][]string {
	out := map[string][]string{}
	for _, id := range slices.Sorted(maps.Keys(ops)) {
		if op := ops[id]; op.Closed == "" && can(op) {
			area, _, _ := strings.Cut(strings.TrimPrefix(op.Path, "/v0/"), "/")
			out[area] = append(out[area], id)
		}
	}
	return out
}
