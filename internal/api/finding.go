package api

import (
	"cmp"
	"maps"
	"math"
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
// say; a request that found nothing useful goes in there. The ways people ask for
// one operation stand with it in the contract (x-asked, E-1201), words that mean
// the same everywhere below.

// alike are words that mean the same thing here: one of the job stands for
// all of its line.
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
	{"actions", "log", "history", "audit"},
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
	{"app", "software", "application", "program", "tool", "wiki", "crm", "erp", "chat", "website", "portal", "shop", "calendar", "helpdesk"},
	{"copy", "duplicate", "clone"},
	{"restore", "rewind"},
	{"down", "offline", "unreachable", "dead"},
	{"broken", "fails", "failing", "wrong", "problem"},
	{"slow", "sluggish", "lag", "hangs", "stuck"},
	{"question", "ask", "contact"},
}

// smallWords say nothing about a job.
var smallWords = func() map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(`a an the of to for in on at with from by and or but if so as than then
		i me my mine we us our you your he she they them his her their it its this that these those who what where which how
		is are was were be been am do does did has have had can cannot could should would will shall
		not no don doesn didn isn aren won can s t ll ve re d
		please need needs want wants someone something somebody everything all any some every each more just still also really
		here there now today already again yet too very`) {
		out[w] = true
	}
	return out
}()

// What a word of the job counts by where the operation says it.
const (
	inText  = 1.0
	inPath  = 4.0
	inFirst = 5.0
	inName  = 8.0
)

// findable is where a word of an operation stands, by its stem: how much a
// hit there counts. asked are the ways people ask for it, each by the stems
// of its words, with those that tell something true.
type findable struct {
	op    *callable
	words map[string]float64
	asked []map[string]bool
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

// way is one way to say a thing, by the stems of its words.
type way []string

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
		in := maps.Clone(x.words)
		for way := range strings.SplitSeq(op.Asked, ";") {
			words := map[string]bool{}
			for _, w := range strings.Fields(wordsOf(way)) {
				words[stem(w)] = !smallWords[w]
				if !smallWords[w] {
					in[stem(w)] = inText
				}
			}
			x.asked = append(x.asked, words)
		}
		f.ops = append(f.ops, x)
		for w := range in {
			f.rare[w]++
		}
	}
	for w, n := range f.rare {
		f.rare[w] = math.Log(1 + float64(len(f.ops))/max(n, 3))
	}
	for _, line := range alike {
		var all []way
		for _, term := range line {
			all = append(all, stems(term))
		}
		for _, w := range all {
			k := strings.Join(w, " ")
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

// meanings are the things a job names, each with the ways to say it: the
// words as they stand first, then what means the same. The name of one of the
// apps means an app.
func (f *finder) meanings(job string, apps []string) [][]way {
	words := strings.Fields(wordsOf(job))
	var out [][]way
	for i := 0; i < len(words); i++ {
		// Two words that are one thing: second factor, sign in.
		if i+1 < len(words) {
			two := []string{stem(words[i]), stem(words[i+1])}
			if same := f.same[strings.Join(two, " ")]; same != nil {
				out = append(out, append([]way{two}, same...))
				i++
				continue
			}
		}
		if smallWords[words[i]] {
			continue
		}
		one := []string{stem(words[i])}
		same := f.same[one[0]]
		if same == nil && slices.Contains(apps, words[i]) {
			same = f.same[stem("app")]
		}
		out = append(out, append([]way{one}, same...))
	}
	return out
}

// What tells the operations of a job apart, tried on 580 jobs in people's
// words, most of them written by someone who had not seen the words here.
const (
	// asAskedTells is how much more a way people ask for it tells than the
	// words of the description.
	asAskedTells = 1.5
	// likeIt is how well a word that means the same stands for the one said.
	likeIt = 0.7
	// otherWay is what is left of one that reads where the job is to do
	// something, or the other way round.
	otherWay = 0.5
	// theirOwn and notTheirOwn are for what is about whoever asks, when
	// the job says so (my laptop) and when it does not.
	theirOwn    = 1.2
	notTheirOwn = 0.85
	// nearBest is how much of the best one's score another needs to be named:
	// what stood below never was what somebody meant, in 686 jobs.
	nearBest = 0.3
	// fits is the least score, times how many of the job's words an operation
	// here knows at all, of one that does the job: 95 of 100 jobs for the
	// platform reach it, and 35 of 100 for the work inside an app.
	fits = 0.43
)

// found are the operations that do what the words of a job ask for, the best
// first, and whether that one likely does it: words of the work inside an app
// hit something here too.
func found(ops map[string]*callable, job string, names []string) ([]*callable, bool) {
	f, err := finding()
	if err != nil {
		return nil, false
	}
	// Words no operation knows, such as a name, tell nothing here.
	var apps []string
	for _, n := range names {
		apps = append(apps, strings.Fields(wordsOf(n))...)
	}
	means := f.meanings(job, apps)
	said := float64(len(means))
	means = slices.DeleteFunc(means, func(ways []way) bool { return f.tells(ways) == 0 })
	most := 0.0
	for _, ways := range means {
		most += f.tells(ways)
	}
	if most == 0 {
		return nil, false
	}
	mine := says(job, []string{"my", "i", "me", "mine", "myself"})
	score := map[*callable]float64{}
	var hits []*callable
	for _, x := range f.ops {
		if ops[x.op.ID] == nil {
			continue
		}
		n := f.inWords(x, means)/most/inName + asAskedTells*f.asAsked(x, means)
		if n == 0 {
			continue
		}
		// Doing something is no reading; one that says it begins the change
		// is none either.
		begins := strings.Fields(wordsOf(x.op.Description))
		if reads := x.op.reads() && (len(begins) == 0 || !slices.Contains(doing, begins[0])); reads && says(job, doing) || !reads && says(job, looking) || x.op.Closed != "" {
			n *= otherWay
		}
		if strings.Contains(x.op.Path, "/me/") {
			if mine {
				n *= theirOwn
			} else {
				n *= notTheirOwn
			}
		}
		score[x.op] = n
		hits = append(hits, x.op)
	}
	slices.SortFunc(hits, func(a, b *callable) int {
		return cmp.Or(cmp.Compare(score[b], score[a]), strings.Compare(a.ID, b.ID))
	})
	hits = hits[:min(len(hits), maxFound)]
	if i := slices.IndexFunc(hits, func(hit *callable) bool { return score[hit] < nearBest*score[hits[0]] }); i > 0 {
		hits = hits[:i]
	}
	return hits, len(hits) > 0 && score[hits[0]]*float64(len(means)) >= fits*said
}

// tells is how much a part of a job tells: as much as the word itself, or
// where no operation has it, the one that means the same.
func (f *finder) tells(ways []way) float64 {
	n := 0.0
	for i, way := range ways {
		of := 0.0
		for _, w := range way {
			of += f.rare[w] / float64(len(way))
		}
		if i == 0 && of > 0 {
			return of
		}
		n = max(n, of)
	}
	return n
}

// alikeness is how well the i-th way to say a thing stands for the one in the
// job, which comes first.
func alikeness(i int) float64 {
	if i == 0 {
		return 1
	}
	return likeIt
}

// inWords is how much of a job stands in an operation's own words.
func (f *finder) inWords(x findable, means [][]way) float64 {
	score, named := 0.0, 0
	for _, ways := range means {
		best := 0.0
		for i, way := range ways {
			n := 0.0
			for _, w := range way {
				at := x.words[w]
				if at == 0 {
					n = 0
					break
				}
				n += at * f.rare[w]
			}
			best = max(best, n*alikeness(i)/float64(len(way)))
		}
		if best > 0 {
			score += best
			named++
		}
	}
	// One that has every part of the job beats one that has a single part
	// of it many times.
	return score * float64(named) / float64(max(len(means), 1))
}

// asAsked is how near a job comes to one of the ways people ask for an
// operation: 1 for the same words.
func (f *finder) asAsked(x findable, means [][]way) float64 {
	best := 0.0
	for _, asked := range x.asked {
		whole, has := 0.0, map[string]float64{}
		for w, tells := range asked {
			if tells {
				whole += f.rare[w]
			}
		}
		said, job := 0.0, 0.0
		for _, ways := range means {
			tells, hit := f.tells(ways), 0.0
			job += tells
			for i, way := range ways {
				if slices.ContainsFunc(way, func(w string) bool { _, ok := asked[w]; return !ok }) {
					continue
				}
				like := alikeness(i)
				hit = max(hit, like)
				for _, w := range way {
					has[w] = max(has[w], like)
				}
			}
			said += tells * hit
		}
		if said == 0 {
			continue
		}
		covers := 0.0
		for w, like := range has {
			if asked[w] {
				covers += f.rare[w] * like
			}
		}
		best = max(best, math.Sqrt(covers/whole)*said/job)
	}
	return best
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
