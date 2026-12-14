package api

import (
	"testing"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// The inbox names an agent by its name, not its account's UID.
func TestByNameAgent(t *testing.T) {
	if got := byName(cell.AgentAccount("ops", "3f2a-uid")); got != (inboxBy{Kind: "agent", Name: "ops"}) {
		t.Errorf("agent: %+v", got)
	}
	if got := byName("admin-user"); got != (inboxBy{Kind: "person", Name: "admin-user"}) {
		t.Errorf("person: %+v", got)
	}
}
