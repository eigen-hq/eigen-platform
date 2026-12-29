package api

import (
	"fmt"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// Two people's browsers open side by side where there is memory for both; the
// one that would bring the machine to where it stops pods waits, also when the
// other one is only just opening and no figure shows it yet (E-1655).
func TestBrowserRoom(t *testing.T) {
	const mib = 1 << 20
	for what, c := range map[string]struct {
		used, other, mine int // MiB: the machine, the other's computer, one's own
		otherAsks         bool
		here              browserRoom
		away              int // MiB in use on the second machine, 0: there is none
	}{
		"alone":                         {used: 6000, here: browserRoom{Room: true}},
		"beside one that is open":       {used: 6500, other: 800, here: browserRoom{Room: true, Open: 1}},
		"one is open and will grow":     {used: 6500, other: 300, here: browserRoom{Open: 1}},
		"one is just opening":           {used: 6200, otherAsks: true, here: browserRoom{Open: 1}},
		"its own holds some already":    {used: 7000, mine: 500, here: browserRoom{Room: true}},
		"the apps take it all":          {used: 7300, here: browserRoom{}},
		"another machine has the room":  {used: 7300, away: 3000, here: browserRoom{Elsewhere: true}},
		"and no other machine has more": {used: 7300, away: 7300, here: browserRoom{}},
	} {
		t.Run(what, func(t *testing.T) {
			pod := func(app string) *corev1.Pod {
				return &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Namespace: "app-" + app, Name: "cell-computer-1"}, Spec: corev1.PodSpec{NodeName: "one"}, Status: corev1.PodStatus{Phase: corev1.PodRunning}}
			}
			mine, other := installed("mine", "oidc"), installed("other", "oidc")
			mine.Spec.Owner, mine.Spec.Assistant = "none-user", &cellv1.AssistantSettings{}
			h := newHarness(t, node("one", true, true, "203.0.113.1"), mine, other, pod("mine"), pod("other"))
			nodes := fmt.Sprintf(`{"metric":{"node":"one"},"value":[1795000000,"%d"]}`, c.used*mib)
			if c.away > 0 {
				if err := h.kube.Create(t.Context(), node("two", false, true, "203.0.113.2")); err != nil {
					t.Fatal(err)
				}
				nodes += fmt.Sprintf(`,{"metric":{"node":"two"},"value":[1795000000,"%d"]}`, c.away*mib)
			}
			_, h.server.Metrics = newFakeStore(t, map[string]string{
				"node_memory_working_set_bytes": "[" + nodes + "]",
				"container_memory_working_set_bytes": fmt.Sprintf(`[{"metric":{"namespace":"app-other"},"value":[1795000000,"%d"]},{"metric":{"namespace":"app-mine"},"value":[1795000000,"%d"]}]`,
					max(c.other, 50)*mib, max(c.mine, 50)*mib),
			})
			if c.otherAsks {
				if got, err := h.server.roomForBrowser(t.Context(), other); err != nil || !got.Room {
					t.Fatalf("the other one: %+v %v", got, err)
				}
			}
			code, body := h.do("POST", "/v0/me/assistant/browser", "none", nil)
			if want := fmt.Sprint(map[string]any{"room": c.here.Room, "open": float64(c.here.Open), "elsewhere": c.here.Elsewhere}); code != 200 || fmt.Sprint(body) != want {
				t.Errorf("%d %v, want %s", code, body, want)
			}
			if c.otherAsks {
				// Its browser is there by now, or never came.
				h.server.Now = func() time.Time { return time.Now().Add(time.Hour) }
				if got, err := h.server.roomForBrowser(t.Context(), mine); err != nil || !got.Room {
					t.Errorf("an hour later: %+v %v", got, err)
				}
			}
		})
	}
	h := newHarness(t, node("one", true, true, "203.0.113.1"))
	if code, _ := h.do("POST", "/v0/me/assistant/browser", "none", nil); code != 404 {
		t.Errorf("without an assistant: %d", code)
	}
}

// What it last tried at its browser was refused, because they had the screen.
func TestKeptOut(t *testing.T) {
	msg := func(role, content string, calls ...string) talkMessage {
		m := talkMessage{Role: role, Content: content}
		for _, c := range calls {
			m.Calls = append(m.Calls, struct {
				ID       string `json:"id"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			}{ID: c})
			m.Calls[len(m.Calls)-1].Function.Name = "browser_exec"
		}
		if role == "tool" {
			m.CallID, m.Content = content[:2], content[2:]
		}
		return m
	}
	out := msg("tool", `c1{"code": "human_has_control"}`)
	for want, talks := range map[bool][][]talkMessage{
		true: {{msg("user", "Go"), msg("assistant", "", "c1"), out, msg("assistant", "Give it back, please.")}},
		false: {
			{msg("user", "Go"), msg("assistant", "", "c1"), out, msg("assistant", "", "c2"), msg("tool", "c2done"), msg("assistant", "Done.")},
			{msg("user", "Go"), msg("assistant", "", "c1"), out, msg("user", "Go on"), msg("assistant", "Done.")},
			{msg("user", "Go"), msg("assistant", "Done.")},
		},
	} {
		for i, ms := range talks {
			if keptOut(ms) != want {
				t.Errorf("%v %d: %v", want, i, !want)
			}
		}
	}
}
