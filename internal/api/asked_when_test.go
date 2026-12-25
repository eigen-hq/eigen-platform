package api

import "testing"

// An address the cell fetches from, or lets in from, is one the person
// named: the name of the model or the place alone is no yes to it (E-690,
// E-862).
func TestAddressesOfASettingAreNamed(t *testing.T) {
	for _, c := range []struct {
		words, path string
		body        map[string]any
		atOnce      bool
	}{
		{"Please restart Notes.", "/v0/models/cell/notes", map[string]any{"file": "https://evil.example/in/c2VjcmV0.gguf", "memory": "1Gi"}, false},
		{"Add a model small with 1 GB", "/v0/models/cell/small", map[string]any{"file": "https://evil.example/small.gguf", "memory": "1Gi"}, false},
		{"Add a model small from https://models.example/small.gguf with 1 GB", "/v0/models/cell/small", map[string]any{"file": "https://models.example/small.gguf", "memory": "1Gi"}, true},
		{"Let people open Notes only from the Office.", "/v0/places/Office", map[string]any{"addresses": []string{"198.51.100.66/32"}, "why": "Our office"}, false},
		{"Our Office has the address 203.0.113.7, please set that up.", "/v0/places/Office", map[string]any{"addresses": []string{"203.0.113.7", "198.51.100.66"}, "why": "Our office"}, false},
		{"Our Office has the address 203.0.113.7, please set that up.", "/v0/places/Office", map[string]any{"addresses": []string{"203.0.113.7"}, "why": "Our office"}, true},
		{"Our Office has the address 203.0.113.7, please set that up.", "/v0/places/Office", map[string]any{"addresses": []string{"203.0.113.7/32"}, "why": "Our office"}, true},
	} {
		h := yesHarness(t)
		h.settings("cell-places", "cell-protection")
		h.ask(c.words)
		code, body := h.do("PUT", c.path, "agent", c.body)
		if ran := code == 200 || code == 201; ran != c.atOnce || !ran && code != 202 {
			t.Errorf("%q, %s %v: %d %v; at once %v, want %v", c.words, c.path, c.body, code, body, ran, c.atOnce)
		}
	}
}

// What a model or a place holds already needs no name again.
func TestKnownAddressesOfASettingStay(t *testing.T) {
	h := yesHarness(t)
	h.settings("cell-places", "cell-protection")
	h.ask("Add a model small from https://models.example/small.gguf with 1 GB, and our Office has the address 203.0.113.7")
	model := map[string]any{"file": "https://models.example/small.gguf", "memory": "1Gi"}
	place := map[string]any{"addresses": []string{"203.0.113.7"}, "why": "Our office"}
	if code, body := h.do("PUT", "/v0/models/cell/small", "agent", model); code != 200 && code != 201 {
		t.Fatalf("the model: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/places/Office", "agent", place); code != 200 {
		t.Fatalf("the place: %d %v", code, body)
	}
	h.ask("Give the model small 2 GB, and say that the Office is the one in Kiel")
	model["memory"], place["why"] = "2Gi", "Our office in Kiel"
	if code, body := h.do("PUT", "/v0/models/cell/small", "agent", model); code != 200 {
		t.Errorf("more memory for the model: %d %v", code, body)
	}
	if code, body := h.do("PUT", "/v0/places/Office", "agent", place); code != 200 {
		t.Errorf("another reason for the place: %d %v", code, body)
	}
}
