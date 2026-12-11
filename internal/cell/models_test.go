package cell

import (
	"slices"
	"testing"
)

// A budget checks every model that may answer (E-169, E-485).
func TestAnswering(t *testing.T) {
	v := ModelsView{Model: "a/big", Providers: []ProviderView{{Name: "a", Model: "big", Fast: "small"}, {Name: "b", Model: "only"}}}
	for name, want := range map[string][]string{
		"": {"big", "only"}, ModelAlias: {"big", "only"}, FastAlias: {"small", "only"}, "b/other": {"other"},
	} {
		if got := v.Answering(name); !slices.Equal(got, want) {
			t.Errorf("%q: %v, want %v", name, got, want)
		}
	}
	if got := (ModelsView{Model: "scripted"}).Answering(""); !slices.Equal(got, []string{"scripted"}) {
		t.Errorf("without a list of providers: %v", got)
	}
}
