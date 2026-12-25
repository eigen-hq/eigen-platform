package cell

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Why a provider gives no answer (E-1138).
const (
	// NoKey: it does not take the key.
	NoKey = "key"
	// NoCredit: the account there has nothing to pay with, or reached the
	// limit its owner set there.
	NoCredit = "credit"
	// NoRights: it knows the key, which may not do this.
	NoRights = "rights"
	// NoModel: it has no such model for this account.
	NoModel = "model"
	// NoPlace: something answers at the address, and it is no such API.
	NoPlace = "address"
	// Busy: too many calls at once, which says nothing against the key.
	Busy = "busy"
	// Down: it has trouble of its own, or nothing answers.
	Down = "down"
	// NoReason: it refuses for a reason of its own.
	NoReason = "refused"
)

// ProviderRefusal is a provider that gave no answer. Its text holds the
// host, the status and the provider's short code alone: the words of the
// answer could hold the key.
type ProviderRefusal struct {
	Why  string
	Host string
	// Status is 0 where nothing answered.
	Status int
	Code   string
	// tokens is a refusal over how long the answer may be.
	tokens bool
	err    error
}

func (e *ProviderRefusal) Error() string {
	switch {
	case e.err != nil:
		return e.err.Error()
	case e.Why == NoKey:
		return fmt.Sprintf("%s refused the key (%d)", e.Host, e.Status)
	case e.Code != "":
		return fmt.Sprintf("%s answered %d (%s)", e.Host, e.Status, e.Code)
	}
	return fmt.Sprintf("%s answered %d", e.Host, e.Status)
}

func (e *ProviderRefusal) Unwrap() error { return e.err }

// WhyNot is why a provider gave no answer, from an error of List or Ask.
func WhyNot(err error) string {
	var no *ProviderRefusal
	if errors.As(err, &no) {
		return no.Why
	}
	return Down
}

// askFor is how long the first question may take.
const askFor = 30 * time.Second

// Ask puts one real question to a model, with an answer of one token
// (E-1138). A list of models comes for a key without credit too; only an
// answer proves that the account pays, that the key may ask and that the
// model is open to it. A provider that is only busy took the key.
func (p ModelProvider) Ask(ctx context.Context, model string) error {
	ctx, cancel := context.WithTimeout(ctx, askFor)
	defer cancel()
	path, limits := "/chat/completions", []string{"max_tokens", "max_completion_tokens"}
	if p.Provider == ProviderAnthropic {
		path, limits = "/v1/messages", limits[:1]
	}
	var no *ProviderRefusal
	for _, limit := range limits {
		body, err := json.Marshal(map[string]any{
			"model": model, limit: 1,
			"messages": []map[string]string{{"role": "user", "content": "Are you there? Answer with yes or no."}},
		})
		if err != nil {
			return err
		}
		raw, err := p.call(ctx, path, model, body)
		if err == nil {
			// Some say no inside an answer that went well.
			var in map[string]any
			if json.Unmarshal(raw, &in) != nil {
				return &ProviderRefusal{Why: NoPlace, Host: ProviderView{Provider: p.Provider, BaseURL: p.BaseURL}.Host(), Status: http.StatusOK}
			}
			if in["error"] == nil {
				return nil
			}
			err = refusal(ProviderView{Provider: p.Provider, BaseURL: p.BaseURL}.Host(), http.StatusOK, raw, model, p.APIKey)
		}
		if !errors.As(err, &no) {
			return err
		}
		if no.Why == Busy {
			return nil
		}
		// The standard has two names for the same limit: older servers know
		// only the first, OpenAI's newer models only the second.
		if !no.tokens && no.Status != http.StatusUnprocessableEntity {
			return no
		}
	}
	// A model that thinks first may find one token too short: it was there,
	// and it thought.
	if no.tokens {
		return nil
	}
	return no
}

// call asks the provider's API with its key, and reads its answer or why
// there is none. A body is a question to a model; without one it reads.
func (p ModelProvider) call(ctx context.Context, path, model string, body []byte) ([]byte, error) {
	method := http.MethodGet
	if body != nil {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, p.Address()+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	switch {
	case p.Provider == ProviderAnthropic:
		req.Header.Set("x-api-key", p.APIKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	case p.APIKey != "":
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}
	// The key goes nowhere else, so no redirect is followed.
	res, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		return nil, &ProviderRefusal{Why: Down, Host: req.URL.Host, err: err}
	}
	defer func() { _ = res.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if res.StatusCode/100 != 2 {
		return nil, refusal(req.URL.Host, res.StatusCode, raw, model, p.APIKey)
	}
	if err != nil {
		return nil, &ProviderRefusal{Why: Down, Host: req.URL.Host, Status: res.StatusCode, err: err}
	}
	return raw, nil
}

// What providers of the same standard write differs, so the status and their
// short code decide, and their words only where one status means several
// things.
var (
	saysCredit = regexp.MustCompile(`credit|billing|insufficient_(quota|balance|funds)|spend(ing)?_limit|usage_limit|payment`)
	inCredit   = regexp.MustCompile(`\b(credits?|billing|payment|balance|quota|spending limit|spend alert)\b`)
	inKey      = regexp.MustCompile(`(invalid|incorrect|not valid|unknown|expired|revoked).{0,12}\bapi[ _-]?key|\bapi[ _-]?key\b.{0,12}(invalid|incorrect|not valid|expired|revoked)`)
	inRights   = regexp.MustCompile(`\b(scopes?|permissions?|roles?|restricted)\b`)
	inTokens   = regexp.MustCompile(`max_(completion_|output_)?tokens|output limit`)
	shortCode  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,59}$`)
)

// refusal reads why the provider at host said no to a question to model, or
// to a look at its list.
func refusal(host string, status int, body []byte, model, key string) *ProviderRefusal {
	codes, param, words := saidNo(body)
	e := &ProviderRefusal{Host: host, Status: status, tokens: inTokens.MatchString(param + " " + words)}
	for _, c := range codes {
		if e.Code == "" && shortCode.MatchString(c) && (key == "" || !strings.Contains(c, key)) {
			e.Code = c
		}
	}
	code := strings.ToLower(strings.Join(codes, " "))
	mine := status == http.StatusBadRequest || status == http.StatusUnauthorized || status == http.StatusForbidden
	switch {
	case status == http.StatusPaymentRequired, status < 500 && saysCredit.MatchString(code),
		(mine || status == http.StatusPreconditionFailed) && inCredit.MatchString(words):
		e.Why = NoCredit
	case status == http.StatusTooManyRequests:
		e.Why = Busy
	case status >= 500, status == http.StatusRequestTimeout:
		e.Why = Down
	case e.tokens:
		e.Why = NoReason
	case strings.Contains(code, "api_key"), mine && inKey.MatchString(words):
		e.Why = NoKey
	case strings.Contains(code, "model"), param == "model", status == http.StatusNotFound && strings.Contains(words, "model"),
		mine && model != "" && strings.Contains(words, strings.ToLower(model)):
		e.Why = NoModel
	case status == http.StatusForbidden, status == http.StatusUnauthorized && inRights.MatchString(words):
		e.Why = NoRights
	case status == http.StatusUnauthorized:
		e.Why = NoKey
	case status == http.StatusNotFound, status == http.StatusMethodNotAllowed, status/100 == 3:
		e.Why = NoPlace
	default:
		e.Why = NoReason
	}
	return e
}

// saidNo takes what an error answer says out of the shapes providers give
// it: {"error": {...}}, {"error": "..."}, the fields bare, or a list with one
// of them.
func saidNo(body []byte) (codes []string, param, words string) {
	var all []json.RawMessage
	if json.Unmarshal(body, &all) == nil && len(all) > 0 {
		body = all[0]
	}
	var in map[string]any
	if json.Unmarshal(body, &in) != nil {
		return nil, "", ""
	}
	text := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }
	words = text(in, "error")
	if e, ok := in["error"].(map[string]any); ok {
		in = e
	}
	d, _ := in["details"].(map[string]any)
	for _, c := range []string{text(d, "error_code"), text(in, "code"), text(in, "type"), text(in, "status")} {
		if c != "" {
			codes = append(codes, c)
		}
	}
	return codes, text(in, "param"), strings.ToLower(strings.Join([]string{words, text(in, "message"), text(in, "detail")}, " "))
}
