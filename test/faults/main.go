//go:build linux

// Command faults measures what the tests of a package are worth. It plants
// small mistakes into the code, one at a time (a check left out, a condition the
// wrong way round, a limit one off), and looks which tests notice. A mistake
// nobody notices is a gap. A test that is never the only one to notice anything
// may be one too many.
//
//	go run ./test/faults [-by ./internal/api] [-o result.json] ./internal/store
//
// All mistakes are compiled in at once and asleep, so that a package is built
// once and not once per mistake. The tests run in a sandbox (sandbox.go): code
// with a mistake in it may do anything.
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"flag"
	"fmt"
	"go/parser"
	"go/token"
	"maps"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

type result struct {
	Package string            `json:"package"`
	Faults  []*verdict        `json:"faults"`
	Tests   map[string]*tried `json:"tests"`
	Minutes float64           `json:"minutes"`
}

// verdict is what became of one fault.
type verdict struct {
	fault
	Reached int      `json:"reached"` // tests that come by
	Tried   []string `json:"tried,omitempty"`
	Found   []string `json:"found,omitempty"`
	How     string   `json:"how,omitempty"` // when it did more than fail: crashes, hangs
}

// tried is what a test did.
type tried struct {
	Took    float64 `json:"took"`
	Reached int     `json:"reached"`
	Tried   int     `json:"tried"`
	Found   int     `json:"found"`
	Only    int     `json:"only"` // faults no other test found, though others were asked
	Odd     string  `json:"odd,omitempty"`
}

func main() {
	if len(os.Args) > 3 && os.Args[1] == "inside" {
		fmt.Fprintln(os.Stderr, inside(os.Args[2], os.Args[3], os.Args[4:]))
		os.Exit(9)
	}
	r := runner{}
	flag.StringVar(&r.dir, "C", ".", "folder of the module")
	by := flag.String("by", "", "packages, with commas, whose tests are asked about what its own do not find")
	flag.IntVar(&r.most, "tests", 4, "ask this many tests at once about a fault, those that see the least first, and more only while nobody finds it")
	flag.IntVar(&r.enough, "enough", 40, "a fault that this many tests met and nobody noticed is one that nobody finds")
	flag.IntVar(&r.sample, "sample", 0, "look at only this many faults, picked by chance (0: all)")
	flag.StringVar(&r.shard, "shard", "", "look at only a part of the faults: 2/6")
	flag.IntVar(&r.procs, "p", runtime.NumCPU(), "tests at once")
	flag.DurationVar(&r.limit, "for", time.Hour, "stop after this time with what is known")
	flag.DurationVar(&r.each, "each", 5*time.Minute, "a slow test gets this long per round, with as many faults as fit, picked by chance")
	only := flag.String("run", "", "only tests whose name matches")
	flag.StringVar(&r.out, "o", "faults.json", "where the result goes, and after each round what is known so far")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "faults [-C module] [-o result.json] ./package")
		os.Exit(2)
	}
	if *only != "" {
		r.only = regexp.MustCompile(*only)
	}
	pkgs := []string{flag.Arg(0)}
	if *by != "" {
		pkgs = append(pkgs, strings.Split(*by, ",")...)
	}
	res, err := r.weigh(pkgs)
	if err == nil {
		err = writeJSON(r.out, res)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	fmt.Print(res.say())
}

type runner struct {
	dir, shard, out     string
	most, sample, procs int
	enough              int
	limit, each         time.Duration
	only                *regexp.Regexp

	work   string
	suites []suite
	end    time.Time
}

// suite are the tests of one package: the first is the one with the faults.
type suite struct {
	pkg, at, bin string
}

func (r *runner) weigh(pkgs []string) (*result, error) {
	began := time.Now()
	r.end = began.Add(r.limit)
	var err error
	if r.work, err = os.MkdirTemp("", "faults-"); err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(r.work) }()
	if err := r.apiServer(); err != nil {
		return nil, err
	}
	faults, err := r.build(pkgs)
	if err != nil {
		return nil, err
	}
	seen, took, odd := map[string][]int{}, map[string]float64{}, map[string]string{}
	for i := range r.suites {
		if err := r.look(i, seen, took, odd); err != nil {
			return nil, err
		}
	}
	res := &result{Package: r.suites[0].pkg, Tests: map[string]*tried{}}
	by := map[int][]string{}
	for t, ids := range seen {
		res.Tests[t] = &tried{Took: took[t], Reached: len(ids), Odd: odd[t]}
		if odd[t] != "" {
			continue
		}
		for _, id := range ids {
			by[id] = append(by[id], t)
		}
	}
	dice := rand.New(rand.NewPCG(1, 2)) // the same ones every time
	if r.sample > 0 && r.sample < len(faults) {
		dice.Shuffle(len(faults), func(i, j int) { faults[i], faults[j] = faults[j], faults[i] })
		faults = faults[:r.sample]
	}
	if r.shard != "" {
		var i, n int
		if _, err := fmt.Sscanf(r.shard, "%d/%d", &i, &n); err != nil || i < 1 || i > n {
			return nil, fmt.Errorf("no part of the faults: %s", r.shard)
		}
		faults = slices.DeleteFunc(faults, func(f fault) bool { return f.ID%n != i-1 })
	}
	slices.SortFunc(faults, func(a, b fault) int { return cmp.Compare(a.ID, b.ID) })
	verdicts := map[int]*verdict{}
	for _, f := range faults {
		v := &verdict{fault: f, Reached: len(by[f.ID])}
		verdicts[f.ID] = v
		res.Faults = append(res.Faults, v)
		slices.SortFunc(by[f.ID], func(a, b string) int {
			return cmp.Or(cmp.Compare(strings.Count(a, ":"), strings.Count(b, ":")), cmp.Compare(len(seen[a]), len(seen[b])), cmp.Compare(a, b))
		})
	}
	// First everybody who sees the least of the code, then for what is still
	// open the others, until one finds it.
	for from := 0; from < r.enough; from += r.most {
		ask := map[string][]int{}
		for id, v := range verdicts {
			if len(v.Found) > 0 || from >= len(by[id]) {
				continue
			}
			for _, t := range by[id][from:min(from+r.most, len(by[id]))] {
				ask[t] = append(ask[t], id)
			}
		}
		if len(ask) == 0 || time.Now().After(r.end) {
			break
		}
		for t, ids := range ask {
			slices.Sort(ids)
			if fit := int(r.each.Seconds() / max(took[t], 0.001)); fit < len(ids) {
				dice.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
				ask[t] = ids[:max(fit, 1)]
			}
		}
		r.ask(ask, took, verdicts, res)
		res.count(began)
		if err := writeJSON(r.out, res); err != nil { // what is known so far, if it ends before its time
			return nil, err
		}
	}
	res.count(began)
	return res, nil
}

var refused = regexp.MustCompile(`(?m)^(\S+\.go):(\d+):\d+: (.*)$`)

// build makes one test binary with every fault in it. What the compiler does not
// take is no mistake anybody could make, and goes.
func (r *runner) build(patterns []string) ([]fault, error) {
	pkg, module, root, err := load(r.dir, patterns[0])
	if err != nil {
		return nil, err
	}
	var tests []string
	for i, p := range patterns {
		c := exec.Command("go", "list", "-f", "{{.ImportPath}}\n{{.Dir}}", p)
		c.Dir = r.dir
		b, err := c.Output()
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p, err)
		}
		name, at, _ := strings.Cut(strings.TrimSpace(string(b)), "\n")
		r.suites = append(r.suites, suite{pkg: name, at: at, bin: fmt.Sprintf("tests.%d", i)})
		files, err := filepath.Glob(filepath.Join(at, "*_test.go"))
		if err != nil {
			return nil, err
		}
		tests = append(tests, files...)
	}
	refuse := map[int]bool{}
	overlay := map[string]string{}
	lay := func(at string, src []byte) error {
		to := filepath.Join(r.work, fmt.Sprintf("%d-%s", len(overlay), filepath.Base(at)))
		if had := overlay[at]; had != "" {
			to = had
		}
		overlay[at] = to
		return os.WriteFile(to, src, 0o644)
	}
	if err := lay(filepath.Join(root, helperDir, "zzfault.go"), []byte(helper)); err != nil {
		return nil, err
	}
	for _, at := range tests {
		src, err := os.ReadFile(at)
		if err != nil {
			return nil, err
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, at, src, parser.ParseComments)
		if err != nil {
			return nil, err
		}
		if src = hook(src, f, fset.File(f.Pos()), module); src != nil {
			if err := lay(at, src); err != nil {
				return nil, err
			}
		}
	}
	for range 30 {
		p := planter{pkg: pkg, root: root, refuse: refuse}
		for i, f := range pkg.Syntax {
			src, err := p.plant(f, pkg.CompiledGoFiles[i])
			if err != nil {
				return nil, err
			}
			if src != nil {
				if err := lay(pkg.CompiledGoFiles[i], src); err != nil {
					return nil, err
				}
			}
		}
		if err := writeJSON(filepath.Join(r.work, "overlay.json"), map[string]any{"Replace": overlay}); err != nil {
			return nil, err
		}
		said, err := r.compile(0)
		if err == nil {
			kept := slices.DeleteFunc(slices.Clone(p.faults), func(f fault) bool { return refuse[f.ID] })
			fmt.Fprintf(os.Stderr, "%s: %d faults, %d the compiler does not take\n", pkg.PkgPath, len(kept), len(refuse))
			for i := 1; i < len(r.suites); i++ {
				if said, err := r.compile(i); err != nil {
					return nil, fmt.Errorf("%s does not build:\n%s", r.suites[i].pkg, said)
				}
			}
			return kept, nil
		}
		before := len(refuse)
		for _, m := range refused.FindAllStringSubmatch(said, -1) {
			line, _ := strconv.Atoi(m[2])
			for _, f := range p.faults {
				if f.Line == line && filepath.Base(f.File) == filepath.Base(m[1]) {
					refuse[f.ID] = true
				}
			}
		}
		if len(refuse) == before {
			return nil, fmt.Errorf("%s does not build:\n%s", pkg.PkgPath, said[:min(len(said), 4000)])
		}
	}
	return nil, fmt.Errorf("%s does not build after thirty rounds", pkg.PkgPath)
}

func (r *runner) compile(i int) (said string, err error) {
	c := exec.Command("go", "test", "-c", "-vet=off", "-gcflags=-e", "-overlay", filepath.Join(r.work, "overlay.json"), "-o", filepath.Join(r.work, r.suites[i].bin), r.suites[i].pkg)
	c.Dir = r.dir
	b, err := c.CombinedOutput()
	return string(b), err
}

type line struct {
	Test   string  `json:"test"`
	ID     int     `json:"id"`
	Failed bool    `json:"failed"`
	How    string  `json:"how"`
	Took   float64 `json:"took"`
	Seen   []int   `json:"seen"`
}

func (r *runner) lines(name string) (ls []line, err error) {
	b, err := os.ReadFile(filepath.Join(r.work, name))
	if err != nil {
		return nil, err
	}
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(nil, 1<<26)
	for sc.Scan() {
		var l line
		if json.Unmarshal(sc.Bytes(), &l) == nil { // a line cut off in a crash
			ls = append(ls, l)
		}
	}
	return ls, sc.Err()
}

// apiServer lets the API server of envtest start where no way leads out: it
// asks for the address others would reach it at, and gets one.
func (r *runner) apiServer() error {
	from := os.Getenv("KUBEBUILDER_ASSETS")
	if from == "" {
		return nil
	}
	to := filepath.Join(r.work, "assets")
	if err := os.Mkdir(to, 0o755); err != nil {
		return err
	}
	for _, name := range []string{"etcd", "kubectl"} {
		if err := os.Symlink(filepath.Join(from, name), filepath.Join(to, name)); err != nil {
			return err
		}
	}
	return os.WriteFile(filepath.Join(to, "kube-apiserver"), []byte("#!/bin/sh\nexec '"+from+"/kube-apiserver' --advertise-address=192.0.2.1 \"$@\"\n"), 0o755)
}

func (r *runner) test(s suite, mode, out string, more []string, args ...string) *exec.Cmd {
	env := append(os.Environ(), "HOME=/tmp", "TMPDIR=/tmp", "FAULTS_MODE="+mode, "FAULTS_OUT="+filepath.Join(place, out))
	if os.Getenv("KUBEBUILDER_ASSETS") != "" {
		env = append(env, "KUBEBUILDER_ASSETS="+filepath.Join(place, "assets"))
	}
	return sandboxed(r.work, s.at, append(env, more...), append([]string{filepath.Join(place, s.bin), "-test.parallel=1", "-test.timeout=0"}, args...)...)
}

// name of a test: that of another package carries it in front.
func (r *runner) name(i int, test string) string {
	if i == 0 {
		return test
	}
	return r.suites[i].pkg + ":" + test
}

func (r *runner) suiteOf(name string) (suite, string) {
	pkg, test, other := strings.Cut(name, ":")
	for _, s := range r.suites {
		if other && s.pkg == pkg {
			return s, test
		}
	}
	return r.suites[0], name
}

// look runs every test of a suite once and writes down what it comes by.
func (r *runner) look(suite int, seen map[string][]int, took map[string]float64, odd map[string]string) error {
	s := r.suites[suite]
	b, err := r.test(s, "", "none", nil, "-test.list", ".").CombinedOutput()
	if err != nil {
		return fmt.Errorf("list the tests: %w: %s", err, b)
	}
	var all []string
	for _, t := range strings.Fields(string(b)) {
		if strings.HasPrefix(t, "Test") && (r.only == nil || r.only.MatchString(t)) {
			all = append(all, t)
		}
	}
	var wg sync.WaitGroup
	for i := range r.procs {
		var mine []string
		for j := i; j < len(all); j += r.procs {
			mine = append(mine, all[j])
		}
		if len(mine) == 0 {
			continue
		}
		wg.Go(func() {
			c := r.test(s, "seen", fmt.Sprintf("seen.%d.%d", suite, i), nil, "-test.run", "^("+strings.Join(mine, "|")+")$")
			if b, err := c.CombinedOutput(); err != nil {
				fmt.Fprintf(os.Stderr, "without a fault: %v\n%s\n", err, tail(b))
			}
		})
	}
	wg.Wait()
	usable := 0
	for i := range min(r.procs, len(all)) {
		ls, err := r.lines(fmt.Sprintf("seen.%d.%d", suite, i))
		if err != nil {
			return err
		}
		for _, l := range ls {
			if l.Test == "" {
				continue
			}
			t := r.name(suite, l.Test)
			seen[t], took[t] = l.Seen, l.Took
			switch {
			case l.Failed:
				odd[t] = "fails in the sandbox"
			case l.How != "":
				odd[t] = l.How
			default:
				usable++
			}
		}
	}
	fmt.Fprintf(os.Stderr, "%s: %d tests, %d of them usable here\n", s.pkg, len(all), usable)
	return nil
}

func tail(b []byte) []byte {
	if len(b) > 3000 {
		return b[len(b)-3000:]
	}
	return b
}

// ask runs each test with each fault it is asked about.
func (r *runner) ask(ask map[string][]int, took map[string]float64, verdicts map[int]*verdict, res *result) {
	names := slices.Collect(maps.Keys(ask))
	slices.SortFunc(names, func(a, b string) int { // the longest first, so that the end is not one alone
		return cmp.Compare(took[b]*float64(len(ask[b])), took[a]*float64(len(ask[a])))
	})
	var mu sync.Mutex
	var wg sync.WaitGroup
	next := make(chan string)
	for i := range r.procs {
		wg.Go(func() {
			for t := range next {
				ls, odd := r.one(i, t, ask[t], took[t])
				mu.Lock()
				res.Tests[t].Odd = odd
				for _, l := range ls {
					v := verdicts[l.ID]
					v.Tried = append(v.Tried, t)
					res.Tests[t].Tried++
					if l.Failed {
						v.Found = append(v.Found, t)
						v.How = l.How
					}
				}
				mu.Unlock()
			}
		})
	}
	for _, t := range names {
		if time.Now().After(r.end) {
			break
		}
		next <- t
	}
	close(next)
	wg.Wait()
}

// one asks one test about its faults, in as few processes as it takes.
func (r *runner) one(worker int, name string, ids []int, took float64) (got []line, odd string) {
	s, test := r.suiteOf(name)
	slices.Sort(ids)
	limit := time.Duration(max(3, min(took*8, 60)) * float64(time.Second))
	mode, bad := "run", 0
	for len(ids) > 0 && time.Now().Before(r.end) {
		out, list := fmt.Sprintf("run.%d", worker), fmt.Sprintf("list.%d", worker)
		_ = os.Remove(filepath.Join(r.work, out))
		now := ids
		if mode == "once" {
			now = ids[:1]
		}
		var b bytes.Buffer
		for _, id := range now {
			fmt.Fprintln(&b, id)
		}
		if err := os.WriteFile(filepath.Join(r.work, list), b.Bytes(), 0o644); err != nil {
			return got, err.Error()
		}
		if err := os.WriteFile(filepath.Join(r.work, out), nil, 0o644); err != nil {
			return got, err.Error()
		}
		c := r.test(s, mode, out, []string{"FAULTS_LIST=" + filepath.Join(place, list), "FAULTS_LIMIT=" + limit.String()},
			"-test.run", "^"+test+"$", "-test.count", strconv.Itoa(2*len(now)+1))
		b.Reset()
		c.Stdout, c.Stderr = &b, &b
		_ = c.Run() // fails with every fault that is found; its own lines say more
		ls, err := r.lines(out)
		if err != nil {
			return got, err.Error()
		}
		done := map[int]bool{}
		begun, clean := 0, 0
		for _, l := range ls {
			switch {
			case l.ID <= 0 && l.Failed: // even without a fault it failed, or took too long this time
			case l.ID <= 0:
				clean++
			case l.How == "begins":
				begun = l.ID
			default:
				got, begun = append(got, l), 0
				done[l.ID] = true
			}
		}
		if begun != 0 { // it took the whole test with it
			got = append(got, line{ID: begun, Failed: true, How: "crashes"})
			done[begun] = true
		}
		ids = slices.DeleteFunc(ids, func(id int) bool { return done[id] })
		if len(done) == 0 {
			bad++
			switch {
			case mode == "run" && clean == 0 || bad > 2:
				return got, "fails alone, without a fault: " + string(tail(b.Bytes()))
			case mode == "run":
				mode = "once" // a second time in the same process is too much for it
			}
		}
	}
	if mode == "once" {
		odd = "runs only once per process"
	}
	return got, odd
}

// count sums up what each test found.
func (res *result) count(began time.Time) {
	for _, t := range res.Tests {
		t.Found, t.Only = 0, 0
	}
	for _, v := range res.Faults {
		slices.Sort(v.Found)
		for _, t := range v.Found {
			res.Tests[t].Found++
		}
		if len(v.Found) == 1 {
			res.Tests[v.Found[0]].Only++
		}
	}
	res.Minutes = time.Since(began).Minutes()
}

func (res *result) say() string {
	var b strings.Builder
	found, met := 0, 0
	for _, f := range res.Faults {
		if f.Reached > 0 {
			met++
		}
		if len(f.Found) > 0 {
			found++
		}
	}
	fmt.Fprintf(&b, "%s: %d faults, %d reached by a test, %d found (%d %%), %.1f min\n", res.Package, len(res.Faults), met, found, 100*found/max(1, len(res.Faults)), res.Minutes)
	unseen := slices.DeleteFunc(slices.Clone(res.Faults), func(v *verdict) bool { return len(v.Tried) == 0 || len(v.Found) > 0 })
	fmt.Fprintf(&b, "\nTests come by, and none notices (%d):\n", len(unseen))
	for _, v := range unseen[:min(len(unseen), shown)] {
		fmt.Fprintf(&b, "  %s:%d %s: %s %s\n", v.File, v.Line, v.Func, v.Code, words[v.Kind])
	}
	var spare []string
	for name, t := range res.Tests {
		if t.Tried > 0 && t.Only == 0 {
			spare = append(spare, name)
		}
	}
	slices.Sort(spare)
	fmt.Fprintf(&b, "\nNever the only test to notice (%d; what once broke for real keeps its test):\n", len(spare))
	for _, name := range spare[:min(len(spare), shown)] {
		fmt.Fprintf(&b, "  %s\n", name)
	}
	return b.String()
}

// shown is how much of a list is printed; the file has all of it.
const shown = 60

// words say what was wrong with a piece of code.
var words = map[string]string{
	"always": "always true", "never": "never true", "opposite": "the other way round", "left out": "left out",
	"empty": "answers nothing", "limit": "one off at its limit", "sum": "counted the other way",
}
