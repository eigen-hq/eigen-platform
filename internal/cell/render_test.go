package cell

import "testing"

func TestRenderRunsOnlyPlaceholders(t *testing.T) {
	if _, err := Render(map[string]string{"x": "{{range 3}}a{{end}}"}, nil); err == nil {
		t.Fatal("a loop in a manifest was run")
	}
	got, err := Render(map[string]string{"x": "{{ .app.name }}"}, map[string]any{"app": map[string]any{"name": "memos"}})
	if err != nil || got["x"] != "memos" {
		t.Fatalf("got %v, %v", got, err)
	}
}
