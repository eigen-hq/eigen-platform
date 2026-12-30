package say

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode"

	"github.com/eigen-hq/eigen-platform/internal/say/source"
)

// ready says that every sentence has its German: a change that says something
// new brings its German along.
const ready = true

var tree = sync.OnceValues(func() (*source.Tree, error) { return source.Load("../..") })

func load(t *testing.T) *source.Tree {
	t.Helper()
	if testing.Short() {
		t.Skip("reads the whole source")
	}
	s, err := tree()
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// tell fails with a list, or only counts until everything has its German.
func tell(t *testing.T, what string, lines []string) {
	t.Helper()
	if len(lines) == 0 {
		return
	}
	if !ready {
		t.Logf("%d %s", len(lines), what)
		return
	}
	t.Errorf("%d %s:\n%s", len(lines), what, strings.Join(lines[:min(len(lines), 40)], "\n"))
}

// Every sentence of the platform has its German beside it.
func TestWords(t *testing.T) {
	texts := load(t).Texts()
	at := map[string]string{}
	for _, x := range texts {
		at[x.Key] = fmt.Sprintf("%s:%d: %s", x.File, x.Line, x.Key)
	}
	for _, lang := range Languages() {
		files, err := Files(lang)
		if err != nil {
			t.Fatal(err)
		}
		has := map[string]bool{}
		var open, gone []string
		for name, content := range files {
			entries, err := Entries(content)
			if err != nil {
				t.Errorf("%s/%s: %v", lang, name, err)
			}
			for _, e := range entries {
				has[e.Key] = true
				line := fmt.Sprintf("%s/%s:%d: %s", lang, name, e.Line, e.Key)
				if e.Text == Open {
					open = append(open, line)
				}
				if at[e.Key] == "" {
					gone = append(gone, line)
				}
			}
		}
		var missing []string
		for key, line := range at {
			if !has[key] {
				missing = append(missing, line)
			}
		}
		for _, l := range [][]string{open, gone, missing} {
			slices.Sort(l)
		}
		tell(t, lang+": sentences wait for their words", open)
		tell(t, lang+": sentences are not in the words files (go run ./internal/say/words puts them there)", missing)
		tell(t, lang+": sentences of the words files are gone from the source (go run ./internal/say/words takes them out)", gone)
	}
}

// forMachines is what only a machine or an agent says: an operation or a field
// of the API, a rule's name, a size or a time as the cluster writes it.
var forMachines = regexp.MustCompile(`\b[a-z]+[A-Z][A-Za-z]+\b|\b\d+[KMGT]i\b|\b[KMGT]iB\b|\bRFC \d|\bpolicy:|\d{4}-\d\d-\d\dT\d\d`)

// aNameSo are words written so that people do read: a product, a part of the
// file with their data, and what they paste into their own assistant.
var aNameSo = strings.NewReplacer("ownCloud", "", "onAccount", "", "takeWork", "", "doWork", "")

// What people read has no code, no field and no value as a machine writes it.
// A sentence that only agents and programs read says so: its German is "=".
func TestNothingRaw(t *testing.T) {
	files, err := Files("de")
	if err != nil {
		t.Fatal(err)
	}
	german := map[string]string{}
	for _, content := range files {
		entries, _ := Entries(content)
		for _, e := range entries {
			german[e.Key] = e.Text
		}
	}
	var raw []string
	for _, x := range load(t).Texts() {
		// The contract is written for programs; its German is for people.
		if to := german[x.Key]; to == Same || x.File == "api/openapi.yaml" {
			if m := forMachines.FindString(argument.ReplaceAllString(to, "$1")); m != "" {
				raw = append(raw, fmt.Sprintf("%s:%d: the German has %q: %s", x.File, x.Line, m, to))
			}
			continue
		}
		said := aNameSo.Replace(argument.ReplaceAllString(x.Key, "$1"))
		if m := forMachines.FindString(said); m != "" {
			raw = append(raw, fmt.Sprintf("%s:%d: %q is for machines: %s", x.File, x.Line, m, x.Key))
		}
		for _, r := range x.Raw {
			raw = append(raw, fmt.Sprintf("%s:%d: %s: %s", x.File, x.Line, r, x.Key))
		}
	}
	tell(t, "sentences show people what is for machines: say it in their words and put the rest behind \"raw: \" (E-730), or give it the German \"=\" if no person reads it", raw)
}

// The words of the German console and of what the API says are those of the
// products people know (E-1145). These are the ones we made up before.
var ownWords = regexp.MustCompile(`(?i)\b(zurück(ge|zu)?hol(en|t)|abgeschnitten|hereinlassen|rundg[aä]ng\p{L}*|probel[aä]uf\p{L}*|online-speicher|überblick|anlegen|angelegt|wartet auf ein ja)\b|rolle prüfung|admins und die prüfung`)

var auditorKey = regexp.MustCompile(`^(?i:auditors?)$`)

func TestTheWordsPeopleKnow(t *testing.T) {
	var own []string
	for _, root := range []string{"de", "../../console/i18n/de"} {
		if err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".txt") {
				return err
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			lines := strings.Split(string(content), "\n")
			for i, line := range lines {
				// The role; a check is a "Prüfung" too.
				if i > 0 && auditorKey.MatchString(lines[i-1]) && strings.TrimSpace(line) != "Auditor" {
					own = append(own, fmt.Sprintf("%s:%d: the role is Auditor: %s", path, i+1, strings.TrimSpace(line)))
				}
				if m := ownWords.FindString(line); strings.HasPrefix(line, "  ") && m != "" && !strings.HasSuffix(path, "shell/nav.ts.txt") {
					own = append(own, fmt.Sprintf("%s:%d: %q: %s", path, i+1, m, strings.TrimSpace(line)))
				}
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	tell(t, "say it as the products people know do: the words are in console/i18n/README.md", own)
}

var argument = regexp.MustCompile(`(^|[^\\])\{([#@&/~]*)([\p{L}\p{N}]+)\}`)

// shapeOf is a sentence without the names of its arguments. Two that meet
// share the place between them, so it takes two rounds.
func shapeOf(key string) string {
	return argument.ReplaceAllString(argument.ReplaceAllString(key, "$1{}"), "$1{}")
}

// wayOf is a value of an argument that the translation has a way of its own
// for.
func wayOf(ns []node, name string) string {
	for _, n := range ns {
		for _, c := range n.cases {
			if n.name == name && !c.other {
				return c.when
			}
			if w := wayOf(c.say, name); w != "" {
				return w
			}
		}
	}
	return ""
}

// sample fills a sentence with names an app, a group or a person could have:
// the platform itself has a Calendar and a Team chat, and an "and" of its own.
// Words of the platform's own that the translation tells apart are those.
func sample(key string, to []node) (text string, names []string) {
	n := 0
	text = argument.ReplaceAllStringFunc(key, func(m string) string {
		p := argument.FindStringSubmatch(m)
		n++
		switch p[2] {
		case "#":
			return p[1] + "3"
		case "@", "@~":
			return p[1] + "2 weeks"
		case "&", "&~":
			names = append(names, "Calendar, Team chat und Research and Development")
			return p[1] + "Calendar, Team chat and" + Joined + " Research and Development"
		case "/", "/~":
			names = append(names, "Calendar, Team chat oder This or That")
			return p[1] + "Calendar, Team chat or" + Joined + " This or That"
		}
		if way := wayOf(to, p[3]); p[2] == "~" && way != "" {
			return p[1] + way
		}
		name := []string{"Calendar", "Team chat", "Files", "anna@example.org"}[n%4]
		if codes.MatchString(p[3]) {
			name = "calendar"
		}
		if sizes.MatchString(p[3]) {
			return p[1] + fmt.Sprintf("%d GB", n)
		}
		names = append(names, name)
		return p[1] + name
	})
	return strings.NewReplacer(`\n`, "\n", `\{`, "{").Replace(text), names
}

// What the console tells from the platform's words it finds in German too
// (console/src/lib/spoken.ts).
func TestConsole(t *testing.T) {
	src, err := os.ReadFile("../../console/src/lib/spoken.ts")
	if err != nil {
		t.Fatal(err)
	}
	files, err := Files("de")
	if err != nil {
		t.Fatal(err)
	}
	// Where the sentences stand that each is about.
	about := map[string]string{
		"asCompanyApp": "controller/ownapps.go.txt", "falseAlarm": "health/malware.go.txt", "hourlyCheck": "health/health.go.txt",
		"credentials": "controller/deploy", "malicious": "controller/malware", "unneeded": "api/room.go.txt",
		"mayNotRead": "controller/adapted.go.txt", "inviteWent": "api/support.go.txt", "notInGroups": "api/v1alpha1/rules.go.txt",
		"noRuleFits": "api/v1alpha1/rules.go.txt", "viaAssistant": "common.txt",
	}
	all := regexp.MustCompile(`(?m)^  (\w+): /(.+)/(i?),$`).FindAllStringSubmatch(string(src), -1)
	if len(all) != len(about) {
		t.Errorf("spoken.ts has %d patterns, this test knows %d", len(all), len(about))
	}
	for _, m := range all {
		is := regexp.MustCompile("(?s" + m[3] + ")" + m[2])
		fits := func(text string) bool {
			return slices.ContainsFunc(sentences(text), func(s string) bool { return is.MatchString(strings.TrimSuffix(s, ".")) })
		}
		found := false
		for name, content := range files {
			if about[m[1]] == "" || !strings.HasPrefix(name, about[m[1]]) {
				continue
			}
			entries, _ := Entries(content)
			for _, e := range entries {
				if !fits(e.Key) {
					continue
				}
				found = true
				if e.Text != Open && e.Text != Same && !fits(e.Text) {
					t.Errorf("the console looks for %s and does not find it in %q (%s:%d)", m[1], e.Text, name, e.Line)
				}
			}
		}
		if !found {
			t.Errorf("the platform says nothing any more that the console finds as %s", m[1])
		}
	}
}

// Every translation can be read, keeps the names as they are and is found
// again: no other sentence takes its place.
func TestTranslations(t *testing.T) {
	for _, lang := range Languages() {
		files, err := Files(lang)
		if err != nil {
			t.Fatal(err)
		}
		tb, shapes := tableOf(lang), map[string]string{}
		for _, name := range slices.Sorted(maps.Keys(files)) {
			entries, _ := Entries(files[name])
			for _, e := range entries {
				if e.Text == Open || e.Text == Same {
					continue
				}
				at := fmt.Sprintf("%s/%s:%d", lang, name, e.Line)
				s, err := newSentence(e.Key, e.Text)
				if err != nil {
					t.Errorf("%s: %v", at, err)
					continue
				}
				shape := shapeOf(e.Key)
				if first := shapes[shape]; first != "" {
					t.Errorf("%s: %q reads like the one at %s: let the code say it once", at, e.Key, first)
				}
				shapes[shape] = at
				if strings.Contains(shape, "{}{}") {
					continue // where two arguments meet, only real values can be told apart
				}
				text, names := sample(e.Key, s.to)
				values, ok := s.match(&round{table: tb, left: enough}, text)
				if !ok {
					t.Errorf("%s: %q cannot be told from names like %q", at, e.Key, names)
					continue
				}
				got := In(lang, text)
				if want := s.said(&round{table: tb, left: enough}, values); got != want {
					t.Errorf("%s: another sentence takes the place of %q:\n got %q\nwant %q", at, e.Key, got, want)
				}
				for _, n := range names {
					if !strings.Contains(got, n) && !strings.Contains(e.Text, "|") {
						t.Errorf("%s: %q changes the name %q: %q", at, e.Key, n, got)
					}
				}
			}
		}
	}
}

// The code puts things in a row: "the files of Ada, the mail of Ben and 2
// more". Each is said as it is alone, whatever stands beside it.
func TestRows(t *testing.T) {
	for _, lang := range Languages() {
		files, err := Files(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range slices.Sorted(maps.Keys(files)) {
			entries, _ := Entries(files[name])
			var before string
			for _, e := range entries {
				// What can stand in a row starts small and does not end.
				if e.Text == Open || e.Text == Same || !startsWith(e.Key, unicode.IsLower) || strings.ContainsAny(e.Key, ",;:.?!") || strings.Contains(shapeOf(e.Key), "{}{}") || len(wordsOf(argument.ReplaceAllString(e.Key, ""))) < 2 {
					continue
				}
				s, err := newSentence(e.Key, e.Text)
				if err != nil {
					continue // told by TestTranslations
				}
				one, _ := sample(e.Key, s.to)
				if before == "" {
					before = one
				}
				for _, row := range [][]string{{one, one}, {before, one}, {one, before, one}} {
					var want []string
					for _, x := range row {
						want = append(want, In(lang, x))
					}
					if got, want := In(lang, strings.Join(row, ", ")+" and 2 more"), strings.Join(want, ", ")+fmt.Sprintf(tableOf(lang).more, "2"); got != want {
						t.Errorf("%s/%s:%d: in a row that goes on %q is said as\n got %q\nwant %q", lang, name, e.Line, e.Key, got, want)
						break
					}
					if got, want := In(lang, strings.Join(row, ", ")), strings.Join(want, ", "); got != want {
						t.Errorf("%s/%s:%d: in a row %q is said as\n got %q\nwant %q", lang, name, e.Line, e.Key, got, want)
						break
					}
				}
				before = one
			}
		}
	}
}

// A long text, such as a letter's, is said to its end; one made up to be
// slow ends soon.
func TestLongTexts(t *testing.T) {
	files, err := Files("de")
	if err != nil {
		t.Fatal(err)
	}
	var says, want []string
	for _, name := range slices.Sorted(maps.Keys(files)) {
		entries, _ := Entries(files[name])
		for _, e := range entries {
			if !argument.MatchString(e.Key) && strings.HasSuffix(e.Key, ".") && len(e.Key) > 60 && e.Text != Same && len(says) < 20 {
				says, want = append(says, plainText.Replace(e.Key)), append(want, plainText.Replace(e.Text))
			}
		}
	}
	if got := In("de", strings.Join(says, " ")); got != strings.Join(want, " ") {
		t.Errorf("%d sentences in a row became\n%s", len(says), got)
	}
	r := &round{table: tableOf("de"), left: enough}
	r.compose(strings.Repeat("x: y (z) and it is gone; ", 150), 1)
	if r.left < -longest {
		t.Errorf("what nobody knows took %d bytes of work", enough-r.left)
	}
}

// notForPeople are the fields that get sentences and that no person reads as
// they are, by who does.
var notForPeople = func() map[string]bool {
	out := map[string]bool{}
	for _, names := range []string{
		// Resources of the cell; the API shows them in views of its own.
		"Breach.Reason doc.Object VulnState.Error VulnState.ScanError MalwareState.Error AlertStatus.Reason DeployStatus.Summary DeployStatus.Question ExportStatus.Message RequestStatus.Why",
		"ChangeRequestSpec.Reason ChangeRequestSpec.AskedFor TaskSpec.Input TaskStatus.Result TaskStatus.Said TaskStatus.SaidTo TaskRun.Result TaskReply.Text TaskProposal.Outcome",
		// Agents, ours and others.
		"answer.Result wireMessage.Content wireMessage.ReasoningContent wireTool.Description wireTool.Parameters item.Output item.Text part.Text",
		"adaptTask.Title adaptTask.Text changeView.AskedFor deployView.GoesOn workView.Says doneView.Says handoffView.Next webSearch().Next taskView.Input createTaskRequest.Input",
		"toolView.Title toolView.Description toolView.InputSchema toolHints.Title tracePart.Content tracePart.Response a2aPart.Text a2aWait.Title a2aWait.Means a2aWait.Why a2aAnswer.Label remoteRun.Text replyView.Text letterView.Summary",
		"ContextEntry.Body contextRequest.Body exportEntry.Body Document.Body Document.More",
		// Programs, IT and files.
		"rpcError.Message RuleLine.Raw trouble.Raw DeployFit.Evidence zip().Check updateRequest.Reason booking.Why booked.Why SignInValue.Where",
		// A letter says itself in the language of each who gets it (cell.Letter).
		"Letter.Subject Letter.Say Letter.More Letter.See Letter.About Letter.Raw",
		// The command for the terminal says its own words in its person's language (internal/cli/german.go).
		"failure.Title failure.Detail failure.Raw step.Text",
		// What a phone shows is in its person's language already (noticeOf).
		"notice.Title notice.Body",
		// Names, addresses, and the screen of a locked computer, which has the company's language already.
		"KnownList.Name Step.Operation Step.Link learningOffer.Changes state.Lock",
	} {
		for _, n := range strings.Fields(names) {
			out[n] = true
		}
	}
	return out
}()

// A field that people read says so (`said:"platform"`, or "mixed" where
// people, apps and agents write into it too); else its texts stay English.
func TestFields(t *testing.T) {
	sentence := regexp.MustCompile(`^\p{Lu}\S* \S+ \S+ \S+`)
	var open []string
	for _, f := range load(t).Fields() {
		_, name, _ := strings.Cut(f.Name, ".")
		if f.Mark != "" || notForPeople[name] {
			continue
		}
		for _, x := range f.Texts() {
			if sentence.MatchString(x.Key) {
				p := f.Pos()
				open = append(open, fmt.Sprintf("%s:%d: %s gets %q", p.Filename, p.Line, f.Name, x.Key))
				break
			}
		}
	}
	if len(open) > 0 {
		t.Errorf("%d fields get sentences of the platform and do not say who reads them. Mark them `said:\"platform\"` (or \"mixed\"), or add them to notForPeople:\n%s", len(open), strings.Join(open, "\n"))
	}
}

// An answer full of sentences costs a German a few milliseconds the first
// time, and next to nothing again.
func BenchmarkAnswer(b *testing.B) {
	files, err := Files("de")
	if err != nil {
		b.Fatal(err)
	}
	type view struct {
		Name string `json:"name"`
		Says string `json:"says" said:"platform"`
	}
	var all []view
	for _, name := range slices.Sorted(maps.Keys(files)) {
		entries, _ := Entries(files[name])
		for i := 0; i < len(entries); i += 12 {
			if s, err := newSentence(entries[i].Key, entries[i].Text); err == nil {
				text, _ := sample(s.key, s.to)
				all = append(all, view{Name: "Files", Says: text})
			}
		}
	}
	all = all[:500]
	b.Run("first", func(b *testing.B) {
		for b.Loop() {
			clear(tableOf("de").kept.said)
			Answer("de", all)
		}
	})
	b.Run("again", func(b *testing.B) {
		for b.Loop() {
			Answer("de", all)
		}
	})
}
