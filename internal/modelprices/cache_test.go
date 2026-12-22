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
