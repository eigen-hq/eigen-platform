package notify

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/textproto"
	"slices"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/eigen-hq/eigen-platform/internal/cell"
	"github.com/eigen-hq/eigen-platform/internal/keycloak"
)

// What Secret cell.Warnings holds beside the refused addresses: the admins the
// identity named last, since when the cell does not look after itself, and
// each message some way has not taken yet.
const (
	adminsKey  = "admins"
	stoppedKey = "stopped"
	// keepFor is how long a way that is away gets what it missed: after a
	// week the console tells it better.
	keepFor = 7 * 24 * time.Hour
	// lateAfter: a message this old says so when it comes.
	lateAfter = 15 * time.Minute
	// keepMost messages of at most keepLong bytes wait, the newest: the Secret
	// takes 1 MiB, and what else it holds must fit too.
	keepMost = 100
	keepLong = 6000
)

// Sender is cell.Mail.Send; tests replace it.
type Sender func(ctx context.Context, m cell.Mail, to []string, subject, body string) error

// Mail sends a letter to the admins that is no warning. It counts as sent once
// anyone has it, and an address the server refuses is noted as with a warning.
func (s Sender) Mail(ctx context.Context, c client.Client, m cell.Mail, to []cell.Reader, l cell.Letter) error {
	_, _, err := s.mail(ctx, c, m, to, l)
	return err
}

// mail sends l to the admins, each in their language, and notes which
// addresses the server refuses, for the finding that says so (health), until
// it takes one again. again are those that have it later: the server put them
// off, or it went away before their language was up. err says why nobody has
// it.
func (s Sender) mail(ctx context.Context, c client.Client, m cell.Mail, to []cell.Reader, l cell.Letter) (reached int, again []string, err error) {
	refused, away := &cell.Refused{By: map[string]error{}}, []error(nil)
	company, zone := reads(ctx, c)
	for _, copied := range l.Copies(to, company, zone) {
		if m.Language, m.Page = copied.Language, copied.Page; s != nil {
			err = s(ctx, m, copied.To, copied.Subject, copied.Body)
		} else {
			err = m.Send(ctx, copied.To, copied.Subject, copied.Body)
		}
		some := &cell.Refused{}
		if err != nil && !errors.As(err, &some) {
			away, again = append(away, err), append(again, copied.To...)
			continue
		}
		maps.Copy(refused.By, some.By)
		reached += len(copied.To) - len(some.By)
	}
	if reached == 0 && len(away) > 0 {
		return 0, nil, errors.Join(away...)
	}
	err = nil
	if refused.Nobody = reached == 0; len(refused.By) > 0 {
		err = refused
	}
	state, stateErr := recall(ctx, c)
	if stateErr != nil {
		return reached, again, cell.Reached(err)
	}
	note := map[string]any{}
	var admins []Admin
	_ = json.Unmarshal(state[adminsKey], &admins)
	for _, r := range to {
		a := r.Address
		if slices.Contains(again, a) {
			continue
		}
		key, answer := cell.RefusedKey(a), refused.By[a]
		said := (*textproto.Error)(nil)
		switch {
		case answer == nil:
			if state[key] != nil {
				note[key] = nil
			}
		case errors.As(answer, &said) && said.Code < 500:
			again = append(again, a)
		// A letter to somebody else says nothing about the warnings.
		case len(admins) == 0 || slices.ContainsFunc(admins, func(ad Admin) bool { return ad.Email == a }):
			note[key] = cell.RefusedAddress{Address: a, Answer: answer.Error()}
		}
	}
	if len(note) > 0 {
		// Not kept, the next mail notes it.
		_ = remember(ctx, c, note)
	}
	return reached, again, cell.Reached(err)
}

// Message is a warning to the cell's admins.
type Message struct {
	Letter cell.Letter
	// To are the admins; Unknown is why nobody could name them.
	To      []cell.Reader
	Unknown error
	// Waits: it can wait for the morning (E-568), so with every admin in
	// their quiet hours it goes nowhere.
	Waits bool
	// Alone: it is only for To, who need be no admins, so no channel gets it.
	Alone bool
}

// Told is what became of a message: how many admins it was mailed to and how
// many channels took it.
type Told struct {
	Admins, Channels int
	// Nowhere: the cell has neither a mail server nor a channel.
	Nowhere bool
	// Missed is why some way did not take it; that way gets it later.
	Missed error
}

// Tell sends m by mail and to every channel (E-267). A way that fails keeps
// no other from it: what it missed waits in Secret cell.Warnings for Later, so nobody who
// has the message gets it again. An error means that nothing went out and
// nothing was kept: only then the caller tries again.
func Tell(ctx context.Context, c client.Client, send Sender, m Message, now time.Time) (Told, error) {
	channels, err := Read(ctx, c)
	if err != nil {
		return Told{}, err
	}
	if m.Alone {
		channels = nil
	}
	server, broken := cell.LoadMail(ctx, c)
	if server == nil && broken == nil && len(channels) == 0 {
		return Told{Nowhere: true}, nil
	}
	if m.Waits && m.Unknown == nil && len(m.To) == 0 {
		return Told{}, nil
	}
	subject, body := m.Letter.In(reads(ctx, c))
	var told Told
	var missed []error
	wait := cell.Undelivered{Letter: m.Letter, At: now.UTC(), Tried: now.UTC(), Waits: m.Waits, Said: map[string]string{}}
	if m.Alone {
		wait.Alone = m.To
	}
	for _, name := range slices.Sorted(maps.Keys(channels)) {
		if err := Send(ctx, channels[name], subject, body); err != nil {
			missed, wait.Left = append(missed, fmt.Errorf("channel %s: %w", name, err)), append(wait.Left, cell.ToChannel+name)
			wait.Said[cell.ToChannel+name] = said(err)
			continue
		}
		told.Channels++
	}
	if told.Channels == 0 && len(channels) > 0 && !m.Waits && m.Unknown == nil {
		// Who wants emergencies by the channels alone (E-568) gets mail while
		// none of them works.
		if all := known(ctx, c); len(all) > len(m.To) {
			m.To = all
		}
	}
	if server != nil || broken != nil {
		var again []string
		err := cmp.Or(broken, m.Unknown)
		if err == nil && len(m.To) > 0 {
			told.Admins, again, err = send.mail(ctx, c, *server, m.To, m.Letter)
		}
		if err != nil {
			left := []string{cell.ByMail}
			if m.Alone {
				left = nil
				for _, r := range m.To {
					left = append(left, cell.ByMail+" "+r.Address)
				}
			}
			missed, wait.Left = append(missed, fmt.Errorf("mail: %w", err)), append(wait.Left, left...)
			for _, way := range left {
				wait.Said[way] = said(err)
			}
		} else {
			for _, a := range again {
				missed, wait.Left = append(missed, fmt.Errorf("mail: %s has it later", a)), append(wait.Left, cell.ByMail+" "+a)
			}
		}
	}
	if len(missed) == 0 {
		return told, nil
	}
	nobody := told.Admins+told.Channels == 0
	told.Missed, wait.Nobody = errors.Join(missed...), nobody && !m.Alone
	wait.Letter = short(wait.Letter)
	note := map[string]any{fmt.Sprintf("%s%d", cell.UndeliveredKey, time.Now().UnixNano()): wait}
	if state, err := recall(ctx, c); err == nil {
		kept := slices.Sorted(maps.Keys(state))
		kept = slices.DeleteFunc(kept, func(key string) bool { return !strings.HasPrefix(key, cell.UndeliveredKey) })
		for _, key := range kept[:max(0, len(kept)+1-keepMost)] {
			note[key] = nil
		}
	}
	if err := remember(ctx, c, note); err != nil {
		told.Missed = errors.Join(told.Missed, err)
		if nobody {
			return told, told.Missed
		}
	}
	return told, nil
}

// said is what is kept of why a way did not take a message: "" when the mail
// server answered for the addresses, which is their trouble and not its own.
func said(err error) string {
	if r := (*cell.Refused)(nil); errors.As(err, &r) {
		return ""
	}
	text := err.Error()
	return strings.ToValidUTF8(text[:min(len(text), 300)], "")
}

// reads is how the channels, and admins who never chose a language, read: in
// the company's language, with the times in its zone and UTC beside them
// (E-426). While nobody can say, it is English with the times as they are.
func reads(ctx context.Context, rd client.Reader) (company string, zone *time.Location) {
	company, zone, err := cell.Reads(ctx, rd)
	if err != nil {
		return "", nil
	}
	return company, zone
}

// short is a letter as it is kept: one that is too long loses what only
// technicians need first.
func short(l cell.Letter) cell.Letter {
	over := len(l.Text()) - keepLong
	if over <= 0 {
		return l
	}
	l.Say, l.More = slices.Clone(l.Say), slices.Clone(l.More)
	parts := []*string{&l.Raw, &l.Quoted}
	for i := range slices.Backward(l.More) {
		parts = append(parts, &l.More[i])
	}
	for i := range slices.Backward(l.Say) {
		parts = append(parts, &l.Say[i])
	}
	for _, p := range parts {
		if over > 0 && *p != "" {
			keep := max(0, len(*p)-over)
			over -= len(*p) - keep
			*p = strings.ToValidUTF8((*p)[:keep], "") + " ..."
		}
	}
	l.Say = append(l.Say, "The rest was too long to keep. The console has it.")
	return l
}

// later is a message some way has not taken yet, and its key.
type later struct {
	cell.Undelivered
	key string
}

// due: a way that is away is tried again after a minute, then after twice as
// long each time, up to a day: a service may show a message and answer with an
// error all the same.
func (l later) due(now time.Time) bool {
	return !now.Before(l.Tried.Add(min(max(l.Tried.Sub(l.At), time.Minute), 24*time.Hour)))
}

// Retry makes what waits for way (cell.ByMail, or cell.ToChannel and its name)
// due at once: a test just reached it, or its settings are new.
func Retry(ctx context.Context, c client.Client, way string) error {
	state, err := recall(ctx, c)
	if err != nil {
		return err
	}
	note := map[string]any{}
	for key, raw := range state {
		var l cell.Undelivered
		if strings.HasPrefix(key, cell.UndeliveredKey) && json.Unmarshal(raw, &l) == nil &&
			slices.ContainsFunc(l.Left, func(left string) bool { return left == way || strings.HasPrefix(left, way+" ") }) {
			l.Tried = l.At
			note[key] = l
		}
	}
	if len(note) == 0 {
		return nil
	}
	return remember(ctx, c, note)
}

// Later brings each way what it missed, once it takes messages again: several
// at once as one, so nobody finds a flood. What nobody has yet goes every way
// there is by now. awake are the admins outside their quiet hours, urgent all
// an emergency reaches.
func Later(ctx context.Context, c client.Client, send Sender, awake, urgent func(context.Context) ([]cell.Reader, error), now time.Time) error {
	state, err := recall(ctx, c)
	if err != nil {
		return err
	}
	maps.DeleteFunc(state, func(key string, _ []byte) bool { return !strings.HasPrefix(key, cell.UndeliveredKey) })
	if len(state) == 0 {
		return nil
	}
	channels, err := Read(ctx, c)
	if err != nil {
		return err
	}
	server, broken := cell.LoadMail(ctx, c)
	var ways []string
	for _, name := range slices.Sorted(maps.Keys(channels)) {
		ways = append(ways, cell.ToChannel+name)
	}
	if server != nil || broken != nil {
		ways = append(ways, cell.ByMail)
	}
	// What waits for a way, those that can wait for the morning apart.
	waiting := map[string][]*later{}
	due := map[string]bool{}
	note := map[string]any{}
	for _, key := range slices.Sorted(maps.Keys(state)) {
		l := &later{key: key}
		if json.Unmarshal(state[key], l) != nil || l.Letter.Subject == "" || now.Sub(l.At) > keepFor {
			note[key] = nil
			continue
		}
		had := l.Left
		switch {
		case !l.Nobody:
			// Who has it misses nothing in a channel that was removed.
			l.Left = slices.DeleteFunc(slices.Clone(had), func(way string) bool {
				one := strings.HasPrefix(way, cell.ByMail+" ") && slices.Contains(ways, cell.ByMail)
				return !one && !slices.Contains(ways, way)
			})
		case len(ways) > 0:
			l.Left = slices.Clone(ways)
		}
		if len(l.Left) == 0 {
			note[key] = nil
			continue
		}
		if !slices.Equal(had, l.Left) {
			note[key] = l
		}
		for _, way := range l.Left {
			ready := l.due(now) || !slices.Contains(had, way)
			if l.Waits {
				way = "waits " + way
			}
			waiting[way], due[way] = append(waiting[way], l), due[way] || ready
		}
	}
	var errs []error
	if len(note) > 0 {
		errs = append(errs, remember(ctx, c, note))
	}
	if len(ways) == 0 {
		return errors.Join(errs...)
	}
	for _, key := range slices.Sorted(maps.Keys(waiting)) {
		if !due[key] {
			continue
		}
		way, waits := strings.CutPrefix(key, "waits ")
		who := urgent
		if waits {
			who = awake
		}
		var to []cell.Reader
		var unknown error
		name, inChannel := strings.CutPrefix(way, cell.ToChannel)
		if waits || !inChannel {
			to, unknown = who(ctx)
			nobody := slices.ContainsFunc(waiting[key], func(l *later) bool { return l.Nobody })
			if nobody && !waits {
				// As in Tell: also who wants emergencies by the channels alone.
				if all := known(ctx, c); len(all) > len(to) {
					to, unknown = all, nil
				}
			}
			if unknown == nil && len(to) == 0 && (waits || nobody) {
				continue
			}
		}
		// Noted before it goes out: while the Secret takes nothing, the way would
		// get the same message every minute.
		note := map[string]any{}
		for _, l := range waiting[key] {
			l.Tried = now.UTC()
			note[l.key] = l
		}
		if err := remember(ctx, c, note); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", way, err))
			continue
		}
		letter := catchUp(ctx, c, waiting[key], now)
		var err error
		var again []string
		if inChannel {
			subject, body := letter.In(reads(ctx, c))
			err = Send(ctx, channels[name], subject, body)
		} else {
			if one, ok := strings.CutPrefix(way, cell.ByMail+" "); ok {
				other := func(r cell.Reader) bool { return r.Address != one }
				to = slices.DeleteFunc(to, other)
				for _, l := range waiting[key] {
					if alone := slices.DeleteFunc(slices.Clone(l.Alone), other); len(alone) > 0 {
						to, unknown = alone, nil
					}
				}
			}
			if err = cmp.Or(broken, unknown); err == nil && len(to) > 0 {
				_, again, err = send.mail(ctx, c, *server, to, letter)
			}
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", way, err))
		}
		// Noted for each way at once: what one has it never gets again.
		refused := &cell.Refused{}
		errors.As(err, &refused)
		for _, l := range waiting[key] {
			if delete(l.Said, way); err == nil {
				l.Nobody = false
				l.Left = slices.DeleteFunc(l.Left, func(w string) bool { return w == way })
				for _, a := range again {
					l.Left = append(l.Left, cell.ByMail+" "+a)
				}
			} else {
				if l.Said == nil {
					l.Said = map[string]string{}
				}
				l.Said[way] = said(err)
			}
			if now.Sub(l.At) >= cell.AwayAfter {
				// Put off for a day, an address is wrong like a refused one.
				for a, answer := range refused.By {
					note[cell.RefusedKey(a)] = cell.RefusedAddress{Address: a, Answer: answer.Error()}
				}
			}
			if note[l.key] = l; len(l.Left) == 0 {
				note[l.key] = nil
			}
		}
		errs = append(errs, remember(ctx, c, note))
	}
	return errors.Join(errs...)
}

// mostListed is how many messages a way that was away reads by name.
const mostListed = 20

// catchUp is what a way gets of the messages it missed: one as it was, saying
// that it comes late, several as one list.
func catchUp(ctx context.Context, rd client.Reader, missed []*later, now time.Time) cell.Letter {
	first := missed[0]
	if letter := first.Letter; len(missed) == 1 {
		if now.Sub(first.At) >= lateAfter {
			letter.Say = append([]string{"This comes late: it is from " + first.At.Format(cell.Stamp) + ", and nothing got through here until now. It may be over already."}, letter.Say...)
		}
		return letter
	}
	list := missed[max(0, len(missed)-mostListed):]
	var lines []string
	if more := len(missed) - len(list); more > 0 {
		lines = append(lines, fmt.Sprintf("%d more before that", more))
	}
	for _, l := range list {
		lines = append(lines, l.At.Format(cell.Stamp)+": "+l.Letter.Subject)
	}
	letter := cell.Letter{Subject: fmt.Sprintf("%d messages from your cell that you missed", len(missed)),
		Say: []string{"Nothing got through here for a while, so this comes late. Some of it may be over already:", "- " + strings.Join(lines, "\n- ")}}
	if cfg, err := cell.LoadConfig(ctx, rd); err == nil {
		letter.See, letter.Link, letter.Domain = "See how your cell is now", "https://"+cfg.Host("console")+"/", cfg.Domain
	}
	return letter
}

// Admin is one of the cell's admins, as far as a warning needs them.
type Admin struct {
	Email       string           `json:"email"`
	Preferences cell.Preferences `json:"preferences"`
	Username    string           `json:"username,omitempty"`
}

// Reader is them as the cell writes to them.
func (a Admin) Reader() cell.Reader {
	return cell.Reader{Address: a.Email, Language: a.Preferences.Language}
}

// Urgent: an emergency is mailed to them, also in their quiet hours, unless
// they chose the cell's channels for it (E-568) and it has some.
func (a Admin) Urgent(channels int) bool {
	return channels == 0 || a.Preferences.Emergency != "channels"
}

// Admins are the active admins with a mail address, from list, the identity.
// While it does not answer they are those it named last: the sign-in may be
// the very thing to warn of (E-1054).
func Admins(ctx context.Context, c client.Client, list func(context.Context) ([]keycloak.User, error)) ([]Admin, error) {
	users, listErr := list(ctx)
	state, err := recall(ctx, c)
	if listErr != nil {
		var known []Admin
		if err != nil || json.Unmarshal(state[adminsKey], &known) != nil {
			return nil, listErr
		}
		return known, nil
	}
	admins := []Admin{}
	for _, u := range users {
		// A locked or removed admin gets no warnings (E-271).
		if u.Active && u.Email != "" && slices.Contains(u.Groups, cell.AdminGroup) {
			admins = append(admins, Admin{u.Email, u.Preferences, u.Username})
		}
	}
	slices.SortFunc(admins, func(a, b Admin) int { return cmp.Compare(a.Email, b.Email) })
	if raw, _ := json.Marshal(admins); err == nil && string(raw) != string(state[adminsKey]) {
		note := map[string]any{adminsKey: admins}
		for key, raw := range state {
			if r, ok := cell.ReadRefused(key, raw); ok && !slices.ContainsFunc(admins, func(a Admin) bool { return a.Email == r.Address }) {
				note[key] = nil // corrected, or no admin any more
			}
		}
		// Not kept, they are kept the next time somebody asks.
		_ = remember(ctx, c, note)
	}
	return admins, nil
}

// known are the admins the identity named last.
func known(ctx context.Context, rd client.Reader) (to []cell.Reader) {
	var admins []Admin
	if state, err := recall(ctx, rd); err == nil && json.Unmarshal(state[adminsKey], &admins) == nil {
		for _, a := range admins {
			to = append(to, a.Reader())
		}
	}
	return to
}

// Stopped is since when the cell does not look after itself, and when the
// admins were last told so.
type Stopped struct {
	Since time.Time `json:"since"`
	Told  time.Time `json:"told"`
}

// ReadStopped is what the admins were told, nil for nothing or that it is over.
func ReadStopped(ctx context.Context, rd client.Reader) (st *Stopped, err error) {
	state, err := recall(ctx, rd)
	if raw := state[stoppedKey]; raw != nil {
		err = json.Unmarshal(raw, &st)
	}
	return st, err
}

// SetStopped notes what the admins were told, nil that it is over.
func SetStopped(ctx context.Context, c client.Client, st *Stopped) error {
	if st == nil {
		return remember(ctx, c, map[string]any{stoppedKey: nil})
	}
	return remember(ctx, c, map[string]any{stoppedKey: st})
}

// recall reads Secret cell.Warnings, nothing without it.
func recall(ctx context.Context, rd client.Reader) (map[string][]byte, error) {
	var s corev1.Secret
	err := rd.Get(ctx, client.ObjectKey{Namespace: cell.SystemNamespace, Name: cell.Warnings}, &s)
	return s.Data, client.IgnoreNotFound(err)
}

// remember writes each key's value as JSON into Secret cell.Warnings and takes the nil ones
// away; the others stay as they are.
func remember(ctx context.Context, c client.Client, values map[string]any) error {
	data := map[string][]byte{}
	for key, v := range values {
		if data[key] = nil; v != nil {
			raw, err := json.Marshal(v)
			if err != nil {
				return err
			}
			data[key] = raw
		}
	}
	patch, err := json.Marshal(map[string]any{"data": data})
	if err != nil {
		return err
	}
	write := func() error {
		return c.Patch(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Warnings}}, client.RawPatch(types.MergePatchType, patch))
	}
	if err = write(); !apierrors.IsNotFound(err) {
		return err
	}
	err = c.Create(ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: cell.SystemNamespace, Name: cell.Warnings}, Type: corev1.SecretTypeOpaque})
	if err != nil && !apierrors.IsAlreadyExists(err) {
		return err
	}
	return write()
}
