package api

import (
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// A setting whose call names nothing, and that gives everyone less
// protection or ends something for good, waits for a person: a request about
// something else is no yes to it. A word for it is.
func TestNamelessSettingsWaitWithoutARequest(t *testing.T) {
	const other = "Please restart Notes."
	body := func(kv ...any) map[string]any {
		b := map[string]any{}
		for i := 0; i < len(kv); i += 2 {
			b[kv[i].(string)] = kv[i+1]
		}
		return map[string]any{"body": b}
	}
	for id, c := range map[string]struct {
		in    map[string]any
		asked []string
	}{
		// All computers go without updates and a lock: always a click.
		"setDeviceSettings": {in: body("updates", false, "keepOut", false, "screen", 0)},
		// "hold" stays past security fixes, until a person takes it back.
		"setPlatformUpdate": {body("do", "hold"), []string{"Hold the platform at this release.", "Halte die Plattform auf diesem Stand."}},
		"setUpdateSettings": {body("start", 2, "hours", 1), []string{"Install updates at night.", "Aktualisierungen bitte nachts um 2."}},
		"setRounds":         {body("every", "off"), []string{"Stop the weekly round.", "Bitte eine Runde im Monat."}},
		"setExportSchedule": {body("every", ""), []string{"Make an export every quarter."}},
		"startSwitchover":   {body("provider", "google"), []string{"We move from Google to here.", "Wir ziehen von Google um."}},
		"stopSwitchover":    {map[string]any{}, []string{"Stop the move from Google.", "Brich den Umzug von Google ab."}},
		"finishSwitchover":  {map[string]any{}, []string{"Finish the move from Google.", "Schließe den Umzug ab."}},
		"signOutAssistants": {map[string]any{}, []string{"Sign out all my assistants.", "Melde meine Assistenten ab."}},
		"endMachineBudget":  {map[string]any{}, []string{"End the budget for machines."}},
		"endDuty":           {map[string]any{}, []string{"End the duty of my assistant."}},
	} {
		waits := func(words string) bool {
			h := noFenceHarness(t, "")
			h.settings("cell-devices", "cell-updates", "cell-rounds")
			if err := h.kube.Create(t.Context(), &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: "cell-release"}}); err != nil {
				t.Fatal(err)
			}
			h.ask(words)
			h.server.Actions = nil
			code, out := h.do("POST", "/v0/operations/"+id, "agent", c.in)
			if code != 200 && code != 202 && code != 409 {
				t.Fatalf("%s on %q: %d %v", id, words, code, out)
			}
			return code == 202
		}
		if !waits(other) {
			t.Errorf("%s runs on %q", id, other)
		}
		for _, words := range c.asked {
			if waits(words) {
				t.Errorf("%s waits on %q", id, words)
			}
		}
	}
}
