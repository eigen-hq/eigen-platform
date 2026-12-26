package modelprices

import "testing"

func TestCacheOff(t *testing.T) {
	if off := CacheOff("claude-sonnet-5-5"); off < 0.5 || off >= 1 {
		t.Errorf("a cached token of Claude costs %v less", off)
	}
	if a, b := CacheOff("claude-sonnet-5-5-20260901"), CacheOff("claude-sonnet-5-5"); a != b {
		t.Errorf("a dated name: %v, want %v", a, b)
	}
	if off := CacheOff("nobody-knows-this"); off != 0 {
		t.Errorf("an unknown model: %v", off)
	}
}

// Each provider has its own price for what it puts into its cache, and a
// version newer than the list costs what the one before it did (E-1350).
func TestCacheMoreAndNewVersions(t *testing.T) {
	if more := CacheMore("claude-sonnet-5-5"); more != 0.25 {
		t.Errorf("written for Claude: %v", more)
	}
	if more := CacheMore("nobody-knows-this"); more != writeMore {
		t.Errorf("written for an unknown model: %v", more)
	}
	was, _ := Named("claude-sonnet-5-6")
	p, ok := Named("claude-sonnet-99-1-20301231")
	if !ok || p != was || CacheOff("claude-sonnet-99-1") != CacheOff("claude-sonnet-5-6") {
		t.Errorf("a newer version: %+v %v, want %+v", p, ok, was)
	}
	if _, ok := Named("claude-sonnet-1-1"); ok {
		t.Error("a price for a version older than the list")
	}
}
