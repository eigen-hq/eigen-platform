package cell

import (
	"fmt"
	"time"
)

// Preferences are how a person wants the platform to speak to them and
// when it may write them (E-554). The identity keeps them on the account,
// so they go with it and nobody else's account gets them.
type Preferences struct {
	// Length is how long the agents' answers are: short, normal or long.
	Length string `json:"length"`
	// Words is plain (technical terms explained) or technical.
	Words string `json:"words"`
	// QuietFrom and QuietUntil are whole hours in the cell's time zone:
	// in between, the platform mails the person nothing that can wait
	// (Quiet). The same hour twice means no quiet hours.
	QuietFrom  int `json:"quietFrom"`
	QuietUntil int `json:"quietUntil"`
}

// DefaultPreferences are a person's until they set their own: the
// design's evening from 18:00 until 08:00.
var DefaultPreferences = Preferences{Length: "normal", Words: "plain", QuietFrom: 18, QuietUntil: 8}

// Check says what is wrong with p, in the person's words.
func (p Preferences) Check() error {
	switch {
	case p.Length != "short" && p.Length != "normal" && p.Length != "long":
		return fmt.Errorf("length is short, normal or long")
	case p.Words != "plain" && p.Words != "technical":
		return fmt.Errorf("words are plain or technical")
	case p.QuietFrom < 0 || p.QuietFrom > 23 || p.QuietUntil < 0 || p.QuietUntil > 23:
		return fmt.Errorf("quiet hours are whole hours from 0 to 23")
	}
	return nil
}

// Quiet tells whether now falls into p's quiet hours in loc.
func (p Preferences) Quiet(now time.Time, loc *time.Location) bool {
	h := now.In(loc).Hour()
	if p.QuietFrom <= p.QuietUntil {
		return p.QuietFrom <= h && h < p.QuietUntil
	}
	return h >= p.QuietFrom || h < p.QuietUntil
}
