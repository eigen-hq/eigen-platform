package cell

import (
	"slices"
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
	// Emergency is how an emergency reaches the person (E-568): by mail
	// (and the cell's channels, which are the cell's), or by the cell's
	// warning channels alone, where an incident service can call or text.
	// With no channel set, mail goes anyway.
	Emergency string `json:"emergency"`
	// Morning is MorningOn or MorningOff: whether the person hears once in the morning
	// what waits for them (E-1140), on the phone they connected or by mail.
	// "" is on: whoever never said so is told.
	Morning string `json:"morning,omitempty"`
	// Language is the one of Languages the person reads (E-1130): the
	// pages, the mails and the agents speak it. "" until they came by once,
	// when their browser says it, or chose one.
	Language string `json:"language,omitempty"`
}

// DefaultPreferences are a person's until they set their own: no quiet
// hours, so nothing is held back from somebody who never asked (E-568).
var DefaultPreferences = Preferences{Length: "normal", Words: "plain", Emergency: "mail", Morning: MorningOn}

// What Preferences.Morning holds.
const (
	MorningOn  = "on"
	MorningOff = "off"
)

// Check says what is wrong with p, in the person's words.
func (p Preferences) Check() error {
	switch {
	case p.Length != "short" && p.Length != "normal" && p.Length != "long":
		return Unfit("This length is not known | Answers can be short, normal or long. | Choose one.")
	case p.Words != "plain" && p.Words != "technical":
		return Unfit("This way of speaking is not known | The words can be plain or technical. | Choose one.")
	case p.Emergency != "mail" && p.Emergency != "channels":
		return Unfit("This way to reach you is not known | An emergency comes by mail or by the cell's channels. | Choose one.")
	case p.Morning != "" && p.Morning != MorningOn && p.Morning != MorningOff:
		return Unfit("This does not go for the word in the morning | It is on or off. | Choose one of the two.")
	case p.QuietFrom < 0 || p.QuietFrom > 23 || p.QuietUntil < 0 || p.QuietUntil > 23:
		return Unfit("These quiet hours do not work | They are whole hours from 0 to 23. | Choose them again.")
	case p.Language != "" && !slices.Contains(Languages, p.Language):
		return Unfit("I do not speak this language yet | I speak English and German. | Choose one of the two. | raw: language %q", p.Language)
	}
	return nil
}

// Quiet tells whether now falls into p's quiet hours in loc.
func (p Preferences) Quiet(now time.Time, loc *time.Location) bool {
	return p.QuietAt(now.In(loc).Hour())
}

// QuietAt tells whether an hour of the day is one of p's quiet ones.
func (p Preferences) QuietAt(h int) bool {
	if p.QuietFrom <= p.QuietUntil {
		return p.QuietFrom <= h && h < p.QuietUntil
	}
	return h >= p.QuietFrom || h < p.QuietUntil
}
