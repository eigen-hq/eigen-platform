package api

import (
	"cmp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// trouble is what is wrong with an app, as a person reads it (E-870): the
// conditions beside it are the operator's own words.
type trouble struct {
	Error  string `json:"error" said:"platform"`
	Detail string `json:"detail" said:"platform"`
	// Change is the change that did not go through, where one is the cause.
	Change string `json:"change,omitempty" said:"platform"`
	Raw    string `json:"raw,omitempty"`
	// Since is when it stopped working; absent while it still runs.
	Since *time.Time `json:"since,omitempty"`
}

// isDown says that the operator gave up waiting for an app and nobody can use
// it. NeedsAttention alone can be a failed change on an app that runs, and a
// missing certificate comes by itself (E-477).
func isDown(a *cellv1.App) bool {
	ready := apimeta.FindStatusCondition(a.Status.Conditions, "Ready")
	return a.Status.Phase == cellv1.PhaseNeedsAttention &&
		(ready == nil || ready.Status != metav1.ConditionTrue && !strings.HasPrefix(ready.Reason, "Certificate"))
}

// troubleOf says what an app the operator gave up waiting for is missing.
// A certificate that is not there yet has its own words.
func troubleOf(a *cellv1.App) *trouble {
	if a.Status.Phase != cellv1.PhaseNeedsAttention {
		return nil
	}
	title := cmp.Or(a.Spec.Title, a.Name)
	if c := apimeta.FindStatusCondition(a.Status.Conditions, "Ready"); c != nil && c.Status == metav1.ConditionFalse {
		if strings.HasPrefix(c.Reason, "Certificate") {
			return nil
		}
		why, raw := cell.PlainCause(c.Message)
		t := &trouble{Error: title + " is down", Detail: asSentence(why) + " Its data stays where it is, and the cell keeps trying by itself.", Raw: raw}
		if at := c.LastTransitionTime; !at.IsZero() {
			t.Since = &at.Time
		}
		if a.Status.Version == "" {
			t.Error = title + " did not start"
			t.Detail = asSentence(why) + " The cell keeps trying by itself, and " + title + " opens as soon as that works."
		}
		return t
	}
	if c := apimeta.FindStatusCondition(a.Status.Conditions, "PartsReady"); c != nil && c.Status == metav1.ConditionFalse {
		// It answers all the while (E-1258).
		why, raw := cell.PlainCause(c.Message)
		return &trouble{Error: title + " runs, but a part of it is missing", Detail: asSentence(why) + " " + title + " still runs, and the cell keeps trying by itself.", Raw: raw}
	}
	if c := apimeta.FindStatusCondition(a.Status.Conditions, "LastChangeSucceeded"); c != nil && c.Status == metav1.ConditionFalse {
		t := &trouble{Error: "The last change to " + title + " did not go through", Detail: "It still runs."}
		// "change <name>: <phase> (<what the change says>)".
		if head, said, ok := strings.Cut(c.Message, " ("); ok {
			t.Change, _, _ = strings.Cut(strings.TrimPrefix(head, "change "), ":")
			said, t.Raw, _ = strings.Cut(strings.TrimSuffix(said, ")"), " Details: ")
			if said != "" {
				t.Detail = asSentence(said) + " It still runs."
			}
		}
		return t
	}
	return nil
}

// asSentence starts s with a capital letter and ends it with a full stop.
func asSentence(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + strings.TrimRight(s[n:], ".") + "."
}
