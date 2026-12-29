package v1alpha1

import (
	"slices"
	"testing"

	corev1 "k8s.io/api/core/v1"
	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"k8s.io/apimachinery/pkg/api/resource"
)

// An own app's owner is asked once for each thing outside its walls; what
// they chose themselves, refused, or the app reaches already is decided
// (E-491).
func TestAsks(t *testing.T) {
	yes := true
	spec := func() *AppSpec {
		return &AppSpec{Owner: "ada", Needs: Needs{Internet: &yes, Outbound: []Outbound{{Port: 993, Purpose: "the mailbox"}}}}
	}
	for name, c := range map[string]struct {
		st   DeploySpec
		cur  *AppSpec
		want int
	}{
		"first":        {want: 1}, // the internet comes with it (E-1670)
		"was closed":   {cur: &AppSpec{Owner: "ada"}, want: 2},
		"switched on":  {cur: &AppSpec{Owner: "ada"}, st: DeploySpec{Start: &DeployStart{Setup: &DeploySetup{Internet: &SetupBlock{Use: true}}}}, want: 1},
		"one allowed":  {cur: &AppSpec{Owner: "ada"}, st: DeploySpec{Answers: Answers{Allowed: []string{"outbound:993/TCP"}}}, want: 1},
		"both decided": {st: DeploySpec{Answers: Answers{Allowed: []string{"internet"}, Refused: []string{"outbound:993/TCP"}}}},
		"has it":       {cur: spec()},
		"assistant":    {cur: &AppSpec{Owner: "ada"}, st: DeploySpec{Start: &DeployStart{Assistant: true, Setup: &DeploySetup{Internet: &SetupBlock{Use: true}}}}, want: 2},
	} {
		s := spec()
		if got := c.st.Asks(s, c.cur); len(got) != c.want {
			t.Errorf("%s: asks %v", name, got)
		}
		if len(c.st.Answers.Refused) > 0 && len(s.Needs.Outbound) != 0 {
			t.Errorf("%s: what they refused stays: %+v", name, s.Needs.Outbound)
		}
	}
	if s := spec(); (&DeploySpec{Answers: Answers{Refused: []string{"internet"}}}).Asks(s, nil) == nil || s.Internet() {
		t.Error("the internet stays though refused")
	}
	company := spec()
	company.Owner = ""
	if got := (&DeploySpec{}).Asks(company, nil); len(got) != 0 {
		t.Errorf("a company app asks its starter: %v", got)
	}
}

// A new own app has the internet and the AI models without a question; one
// that holds company data asks, and one that was closed stays closed (E-1670).
func TestNewOwnAppIsOnline(t *testing.T) {
	on, off := true, false
	copied := Needs{Database: &Database{CopyOf: &DataCopy{App: "shop", Backup: "b1"}}}
	for name, c := range map[string]struct {
		spec   AppSpec
		cur    *AppSpec
		st     DeploySpec
		asks   int
		online bool
	}{
		"new":              {spec: AppSpec{Owner: "ada", Needs: Needs{Models: []AppModel{{Name: "default"}}}}, online: true},
		"its manifest no":  {spec: AppSpec{Owner: "ada", Needs: Needs{Internet: &off}}},
		"its owner no":     {spec: AppSpec{Owner: "ada"}, st: DeploySpec{Answers: Answers{Refused: []string{WishInternet}}}},
		"assistant":        {spec: AppSpec{Owner: "ada", Assistant: &AssistantSettings{}}},
		"closed before":    {spec: AppSpec{Owner: "ada"}, cur: &AppSpec{Owner: "ada"}},
		"open before":      {spec: AppSpec{Owner: "ada"}, cur: &AppSpec{Owner: "ada", Needs: Needs{Internet: &on}}, online: true},
		"holds a copy":     {spec: AppSpec{Owner: "ada", Needs: copied}},
		"a copy and wants": {spec: AppSpec{Owner: "ada", Needs: Needs{Internet: &on, Database: copied.Database}}, cur: &AppSpec{Owner: "ada", Needs: copied}, asks: 1, online: true},
	} {
		if got := c.st.Asks(&c.spec, c.cur); len(got) != c.asks || c.spec.Internet() != c.online {
			t.Errorf("%s: asks %v, online %v", name, got, c.spec.Internet())
		}
	}
}

// An own app keeps what is its own and what it shares within limits;
// everything else of the cell is left out and named (E-492).
func TestSettleOwn(t *testing.T) {
	s := &AppSpec{Needs: Needs{Database: &Database{}, SharedDatabase: "erp", Models: []AppModel{{Name: "default"}}, Turn: true, Context: true}}
	left := (&DeployStart{Owner: "ada", Name: "tool"}).Settle(s)
	if want := []string{"the cell's relay for calls", "the company's database erp", "writing to the cell's knowledge"}; !slices.Equal(left, want) {
		t.Errorf("left out %v, want %v", left, want)
	}
	if n := s.Needs; n.Database == nil || len(n.Models) != 1 || n.SharedDatabase != "" || n.Turn || n.Context {
		t.Errorf("it needs %+v", n)
	}
	if w := s.Wishes(); len(w) != 1 || w[0].Key != WishModels {
		t.Errorf("it asks for %v", w)
	}
	// Its manifest opens it to nobody and lets it out nowhere (E-1075).
	open := &AppSpec{Rules: []Rule{{Name: "all", Effect: RuleAllow}, {Name: "office", Direction: RuleOut, Effect: RuleAllow}}}
	if (&DeployStart{Owner: "ada", Name: "tool"}).Settle(open); len(open.Rules) != 0 {
		t.Errorf("rules of its manifest hold: %v", open.Rules)
	}
	// No volume or database of an own app holds more than OwnRoom (E-500).
	big := &AppSpec{Needs: Needs{Database: &Database{Size: resource.MustParse("50Gi")}, Volumes: []Volume{{Name: "data", Size: resource.MustParse("200Gi")}, {Name: "small", Size: resource.MustParse("1Gi")}}}}
	left = (&DeployStart{Owner: "ada", Name: "tool"}).Settle(big)
	if v := big.Needs.Volumes; v[0].Size.Cmp(OwnRoom) != 0 || v[1].Size.String() != "1Gi" || big.Needs.Database.Size.Cmp(OwnRoom) != 0 || len(left) != 2 {
		t.Errorf("sizes %v %v, left out %v", v, big.Needs.Database.Size, left)
	}
	// The question tells the port the network opens, not only what the app says.
	if got := (Outbound{Port: 993, Purpose: "the mailbox"}).text(); got != `any server on the internet on port 993 (it says: "the mailbox")` {
		t.Error(got)
	}
}

// A copy of company data comes in only by an admin's yes and stays over
// what a deploy or a rollback writes; a company app starts without one
// (E-493).
func TestDataCopyStays(t *testing.T) {
	copyOf := &DataCopy{App: "shop", Backup: "b1"}
	cur := AppSpec{Owner: "ada", Needs: Needs{Database: &Database{Engine: "postgres", CopyOf: copyOf}}}
	manifest := &AppSpec{Needs: Needs{Database: &Database{Engine: "postgres", CopyOf: &DataCopy{App: "hr", Backup: "x"}}}}
	(&DeployStart{Owner: "ada", Name: "tool"}).Settle(manifest)
	if manifest.Needs.Database.CopyOf != nil {
		t.Error("a manifest brought a copy in")
	}
	company := &AppSpec{Needs: Needs{Database: &Database{Engine: "postgres", CopyOf: copyOf}}}
	(&DeployStart{Name: "tool"}).Settle(company)
	if company.Needs.Database.CopyOf != nil {
		t.Error("a company app keeps the copy")
	}
	prev := AppSpec{Needs: Needs{Database: &Database{Engine: "postgres"}}}
	prev.KeepSizes(cur)
	if prev.Needs.Database.CopyOf != copyOf {
		t.Error("a rollback drops the copy")
	}
	// A setup or a deploy of the app keeps the copy with its room and memory.
	cur.Needs.Database.Size, cur.Needs.Database.Memory = resource.MustParse("50Gi"), ptrTo(resource.MustParse("4Gi"))
	next := cur.DeepCopy()
	(&DeployStart{Owner: "ada", Name: "tool"}).Settle(next)
	next.KeepCopy(&cur)
	if d := next.Needs.Database; d.CopyOf != copyOf || d.Size.String() != "50Gi" || d.Memory.String() != "4Gi" {
		t.Errorf("after a setup %+v", d)
	}
	patch := []byte(`{"needs":{"database":{"engine":"postgres","copyOf":{"app":"shop","backup":"b1"}}}}`)
	if why := (ChangeRequestSpec{Action: "update", Patch: &apiextensionsv1.JSON{Raw: patch}}).ForAdmin(&App{Spec: AppSpec{Owner: "ada"}}); why == "" {
		t.Error("the owner decides a copy of company data alone")
	}
}

func ptrTo[T any](v T) *T { return &v }

// An app without TURN must not keep turn among its optional needs: the
// CRD refuses an optional need the app does not declare.
func TestTurnLeavesOptional(t *testing.T) {
	n := Needs{Turn: true, Mail: true, Optional: []string{"mail", "turn"}}
	n.Own()
	if !slices.Equal(n.Optional, []string{"mail"}) {
		t.Errorf("own app keeps optional %v", n.Optional)
	}
	spec := AppSpec{Needs: Needs{Turn: true, Optional: []string{"turn"}}}
	(&DeploySetup{Turn: &SetupBlock{}}).Apply(&spec)
	if len(spec.Needs.Optional) != 0 {
		t.Errorf("setup without TURN keeps optional %v", spec.Needs.Optional)
	}
}

// An own app whose owner says no to the company's AI models installs
// without them: nothing is left that reads {{ .models.* }}.
func TestRefusedModelsLeaveNoPlaceholder(t *testing.T) {
	spec := AppSpec{Owner: "ann", Needs: Needs{Models: []AppModel{{Name: "default"}}}, Source: Source{Image: &ImageSource{
		Env: []corev1.EnvVar{{Name: "OPENAI_BASE_URL", Value: "{{ .models.openaiUrl }}"}, {Name: "TZ", Value: "UTC"},
			{Name: "OPENAI_API_KEY", ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
				LocalObjectReference: corev1.LocalObjectReference{Name: "{{ .models.secretName }}"}, Key: "apiKey"}}}},
		Containers: []Container{{Name: "worker", Env: []corev1.EnvVar{{Name: "OPENAI_BASE_URL", Value: "{{ .models.openaiUrl }}"}}}},
	}}}
	spec.Refuse([]string{WishModels})
	img := spec.Source.Image
	if len(img.Env) != 1 || img.Env[0].Name != "TZ" || len(img.Containers[0].Env) != 0 {
		t.Errorf("env left: %+v, %+v", img.Env, img.Containers[0].Env)
	}
}

// A computer that names no size gets the disk the operator gives it, and a
// copy of the app gets no computer.
func TestDisksCountTheComputer(t *testing.T) {
	s := &AppSpec{Needs: Needs{Computer: &Computer{}}}
	if got := s.Disks(); !slices.Equal(got, []int64{5 << 30}) {
		t.Errorf("a computer without a size takes %v", got)
	}
	s.CopyOf = &CopyOf{}
	if got := s.Disks(); len(got) != 0 {
		t.Errorf("a copy takes %v for a computer it does not get", got)
	}
}
