package cell

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strconv"
	"strings"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// Assistants is the ConfigMap in SystemNamespace with the cell's settings
// for people's assistants (E-502, E-506); the API writes it, the operator
// and the API read it.
const Assistants = "cell-assistants"

// AssistantRests is the reason of an assistant's Ready while nothing of it
// runs and nothing has to: its person or an admin stopped it, or nobody
// reads its mail (E-506, E-953).
const AssistantRests = "Resting"

// AssistantAccountPrefix books an assistant's model spend on its person
// (E-506): "assistant-<username>", apart from their own apps.
const AssistantAccountPrefix = "assistant-"

// AssistantSettings are what an admin set for everyone's assistants.
type AssistantSettings struct {
	// Off stops every assistant and lets nobody switch one on.
	Off bool `json:"off"`
	// Limit is what each assistant may spend on the AI models a month, in
	// the budget's currency; a person may set theirs lower.
	Limit float64 `json:"limit"`
	// QuietFrom and QuietTo are the default quiet hours, "20:00" and
	// "07:00", in the cell's time zone.
	QuietFrom string `json:"quietFrom"`
	QuietTo   string `json:"quietTo"`
}

// DefaultAssistants are the settings of a cell whose admin set none.
var DefaultAssistants = AssistantSettings{Limit: 30, QuietFrom: "20:00", QuietTo: "07:00"}

var clock = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// Check says what is wrong with s, in an admin's words.
func (s AssistantSettings) Check() error {
	if s.Limit < 0 || s.Limit > 1e6 {
		return Unfit("This limit does not work | It is an amount from 0 to 1000000 a month. | Change it.")
	}
	if !clock.MatchString(s.QuietFrom) || !clock.MatchString(s.QuietTo) {
		return Unfit("These quiet hours do not work | They are times like 20:00 and 07:00. | Type them again.")
	}
	return nil
}

// LoadAssistants reads the cell's assistant settings, the defaults for
// what is not set.
func LoadAssistants(ctx context.Context, c client.Reader) (AssistantSettings, error) {
	s := DefaultAssistants
	var cm corev1.ConfigMap
	err := c.Get(ctx, client.ObjectKey{Namespace: SystemNamespace, Name: Assistants}, &cm)
	if apierrors.IsNotFound(err) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	s.Off = cm.Data["off"] == "true"
	if v, err := strconv.ParseFloat(cm.Data["limit"], 64); err == nil {
		s.Limit = v
	}
	if v := cm.Data["quietFrom"]; clock.MatchString(v) {
		s.QuietFrom = v
	}
	if v := cm.Data["quietTo"]; clock.MatchString(v) {
		s.QuietTo = v
	}
	return s, nil
}

// Data is s as the ConfigMap holds it.
func (s AssistantSettings) Data() map[string]string {
	return map[string]string{"off": strconv.FormatBool(s.Off), "limit": strconv.FormatFloat(s.Limit, 'f', -1, 64),
		"quietFrom": s.QuietFrom, "quietTo": s.QuietTo}
}

// AssistantApp is the name of username's assistant app (E-503): letters
// and digits of the username, others as "-", at most 24; taken is told
// whether a name belongs to another person, who gets a hash added.
func AssistantApp(username string, taken func(string) bool) string {
	var b strings.Builder
	for _, r := range strings.ToLower(username) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	slug := strings.Trim(b.String(), "-")
	slug = strings.Trim(slug[:min(len(slug), 24)], "-")
	name := "assistant"
	if slug != "" {
		name += "-" + slug
	}
	if slug == "" || taken(name) {
		name += "-" + ShortHash(username)
	}
	return name
}

// ShortHash is 6 hex characters of s's SHA-256.
func ShortHash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:3])
}
