package world

import "testing"

// What the world deletes on somebody's computer is only ever its own, also
// when a name it was given is missing. Nothing is deleted to find out.
func TestDeletesOnlyItsOwn(t *testing.T) {
	for _, names := range [][]string{{"pods"}, {"pods", "6e2b9743-52f5"}, {"image", "console", ".vite"}} {
		if at, err := below(names...); err != nil {
			t.Errorf("%q is the world's own, but it refuses: %v", names, err)
		} else {
			t.Log(at)
		}
	}
	for _, names := range [][]string{nil, {""}, {"pods", ""}, {"."}, {".."}, {"pods", ".."}, {"/"}, {"/mnt"}, {"pods", "/mnt"}, {"pods/../.."}, {"pods", "../../.."}, {"pods/"}} {
		if at, err := below(names...); err == nil {
			t.Errorf("%q would delete %q", names, at)
		}
	}
}
