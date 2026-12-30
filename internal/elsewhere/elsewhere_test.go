package elsewhere

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"net"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/say"
)

var update = flag.Bool("update", false, "write testdata/steps.json")

// The console's mock shows the same words, from testdata/steps.json.
func TestStepsForTheMock(t *testing.T) {
	all := map[string]*Step{}
	for _, s := range All {
		all[s] = Of(s)
	}
	got, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	if *update {
		if err := os.WriteFile("testdata/steps.json", got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, _ := os.ReadFile("testdata/steps.json")
	if string(want) != string(got) {
		t.Error("the words changed: go test ./internal/elsewhere -update")
	}
}

// Every step says what it is for, where it is done and what to look for, and
// names no company: their pages change, and nobody here keeps up (E-1870).
func TestEveryStepLeadsAnyone(t *testing.T) {
	companies := regexp.MustCompile(`(?i)hetzner|ionos|netcup|strato|cloudflare|godaddy|namecheap|aws|amazon|azure|ovh|digitalocean|openai|anthropic|gandi|backblaze|wasabi`)
	for _, name := range All {
		s := Of(name)
		if s == nil {
			t.Fatalf("%s: no such step", name)
		}
		if s.Title == "" || s.Why == "" || s.Without == "" || s.Where == "" || s.Look == "" || len(s.Called) == 0 || s.Read == nil {
			t.Errorf("%s leaves something open: %+v", name, s)
		}
		b, _ := json.Marshal(s)
		if c := companies.FindString(string(b)); c != "" {
			t.Errorf("%s names a company: %s", name, c)
		}
	}
	if Of("nothing") != nil {
		t.Error("a step there is not")
	}
}

type ns map[string]string

func (n ns) LookupNS(_ context.Context, name string) ([]*net.NS, error) {
	if h, ok := n[name]; ok {
		return []*net.NS{{Host: h}}, nil
	}
	return nil, errors.New("no such host")
}

func TestKeeper(t *testing.T) {
	dns := ns{"example.com": "ns1.keeper.net.", "co.uk": "ns1.nic.uk.", "113.0.203.in-addr.arpa": "a.ns.host.co.uk."}
	for name, want := range map[string][2]string{
		"*.cell.example.com":         {"example.com", "keeper.net"},
		"example.com":                {"example.com", "keeper.net"},
		"shop.co.uk":                 {"", ""},
		Reverse("203.0.113.10"):      {"113.0.203.in-addr.arpa", "host.co.uk"},
		"nobody.answers.invalid.dev": {"", ""},
	} {
		if zone, keeper := Keeper(context.Background(), dns, name); zone != want[0] || keeper != want[1] {
			t.Errorf("%s: %q, %q", name, zone, keeper)
		}
	}
	if zone, _ := Keeper(context.Background(), nil, "example.com"); zone != "" {
		t.Error("a resolver that knows no name servers")
	}
}

func TestReverse(t *testing.T) {
	for in, want := range map[string]string{"203.0.113.10": "10.113.0.203.in-addr.arpa", "2001:db8::1": "", "": ""} {
		if got := Reverse(in); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
}

func TestRecord(t *testing.T) {
	for _, c := range []struct {
		kind, name, value, zone, want string
	}{
		{"A", "*.cell.example.com", "203.0.113.7", "example.com", "A|*.cell (*.cell.example.com)|203.0.113.7"},
		{"TXT", "example.com", "v=spf1 a -all", "example.com", "TXT|@ (example.com)|v=spf1 a -all"},
		{"MX", "example.com", "10 mail.example.com", "example.com", "MX|@ (example.com)|mail.example.com|10"},
		{"A", "example.com", "203.0.113.7", "", "A|example.com|203.0.113.7"},
	} {
		var got []string
		for _, f := range Record(c.kind, c.name, c.value, c.zone).Fields {
			v := f.Value
			if f.Whole != "" {
				v += " (" + f.Whole + ")"
			}
			got = append(got, v)
		}
		if !reflect.DeepEqual(got, strings.Split(c.want, "|")) {
			t.Errorf("%v: %v", c, got)
		}
	}
}

// The installer says the same words at the terminal, in both languages.
func TestTheInstallerSaysTheSame(t *testing.T) {
	lib, err := os.ReadFile("../../deploy/lib.sh")
	if err != nil {
		t.Fatal(err)
	}
	words, err := os.ReadFile("../../deploy/words.sh")
	if err != nil {
		t.Fatal(err)
	}
	s := Of(Address)
	for _, text := range []string{s.Why, s.Where, s.Look} {
		if !strings.Contains(string(lib), `"`+text+`"`) {
			t.Errorf("dns_help in deploy/lib.sh does not say: %s", text)
		}
		if de := say.In("de", text); de == text || !strings.Contains(string(words), text+"\n"+de+"\n") {
			t.Errorf("deploy/words.sh has other German for: %s", text)
		}
	}
}
