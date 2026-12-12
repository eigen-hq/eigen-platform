package controller

import "testing"

func TestPlainManifestErrors(t *testing.T) {
	for text, want := range map[string]string{
		"needs:\n  models: llama\n": "the field needs.models holds a text, where a list belongs",
		"titel: x\n":                "the field \"titel\" is not part of an app manifest; check its spelling and indentation",
	} {
		if _, _, err := parseManifest(text); err == nil || err.Error() != want {
			t.Errorf("%q: %v, want %q", text, err, want)
		}
	}
}
