package cell

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What the providers have (E-483): the operator, which holds their keys,
// asks each for its list of models and tells it in ConfigMap ModelsOffered,
// one key per provider. The API suggests from it and never needs a key.
const ModelsOffered = "cell-models-offered"

// Offered is what one provider listed.
type Offered struct {
	// From is the API and address asked: a list of another one says nothing.
	From string    `json:"from"`
	At   time.Time `json:"at"`
	// Problem is why there is no list.
	Problem string         `json:"problem,omitempty"`
	Models  []OfferedModel `json:"models"`
}

// What a model is for, as far as its provider says.
const (
	ModelChats  = "chat"
	ModelEmbeds = "embedding"
	ModelOther  = "other"
)

// OfferedModel is one model of a provider's list.
type OfferedModel struct {
	Name string `json:"name"`
	// Kind is ModelChats, ModelEmbeds, ModelOther or, where the list does
	// not say, empty.
	Kind    string `json:"kind,omitempty"`
	Created int64  `json:"created,omitempty"`
	// Input and Output are US dollars per million tokens, where the list
	// says them.
	Input  *float64 `json:"input,omitempty"`
	Output *float64 `json:"output,omitempty"`
	// Tools says that it calls tools, as an agent needs it to.
	Tools bool `json:"tools,omitempty"`
}

// anthropicURL is where the Anthropic API answers without an address.
const anthropicURL = "https://api.anthropic.com"

// Address is where the provider's API answers.
func (p ModelProvider) Address() string {
	if p.BaseURL == "" && p.Provider == ProviderAnthropic {
		return anthropicURL
	}
	return p.BaseURL
}

// Host is the host of the provider's API, or its address if it has none.
func (p ProviderView) Host() string {
	a := ModelProvider{Provider: p.Provider, BaseURL: p.BaseURL}.Address()
	if u, err := url.Parse(a); err == nil && u.Host != "" {
		return u.Host
	}
	return a
}

// Near tells whether the provider is a server of the company's own: one at
// a private address, or at a name only its network knows. It costs nothing
// per token (E-935).
func (p ProviderView) Near() bool {
	if p.Provider == ProviderCell {
		return true
	}
	u, err := url.Parse(ModelProvider{Provider: p.Provider, BaseURL: p.BaseURL}.Address())
	if err != nil || u.Hostname() == "" {
		return false
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if ip, err := netip.ParseAddr(host); err == nil {
		return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() || cgnat.Contains(ip)
	}
	_, top, dotted := cutLast(host)
	return !dotted || slices.Contains([]string{"local", "internal", "lan", "home", "arpa", "localhost", "svc"}, top)
}

// cgnat is the shared address space (RFC 6598), which networks such as
// Tailscale's give their machines.
var cgnat = netip.MustParsePrefix("100.64.0.0/10")

func cutLast(host string) (before, last string, found bool) {
	i := strings.LastIndexByte(host, '.')
	if i < 0 {
		return "", host, false
	}
	return host[:i], host[i+1:], true
}

// From is what Offered.From holds for the provider's list.
func (p ProviderView) From() string {
	return p.Provider + " " + ModelProvider{Provider: p.Provider, BaseURL: p.BaseURL}.Address()
}

// List asks the provider for its models, which proves its key too. An
// error tells the status alone: the answer could hold the key.
func (p ModelProvider) List(ctx context.Context) ([]OfferedModel, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	path := "/models"
	if p.Provider == ProviderAnthropic {
		path = "/v1/models?limit=1000" // 20 without
	}
	out, kinds, err := p.list(ctx, path)
	if err != nil {
		return nil, err
	}
	// A server that says what its models answer with may leave out the ones
	// of vectors until asked for them (OpenRouter). One that does not know the
	// question has proven its key all the same.
	if kinds && !slices.ContainsFunc(out, func(m OfferedModel) bool { return m.Kind == ModelEmbeds }) {
		more, _, _ := p.list(ctx, path+"?output_modalities=embeddings")
		for _, m := range more {
			if m.Kind == ModelEmbeds {
				out = append(out, m)
			}
		}
	}
	return out, nil
}

// ErrModelKey is a provider that answers and does not take the key.
var ErrModelKey = errors.New("refused the key")

// list asks for one list; kinds says that it tells what models answer with.
func (p ModelProvider) list(ctx context.Context, path string) (out []OfferedModel, kinds bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.Address()+path, nil)
	if err != nil {
		return nil, false, err
	}
	switch {
	case p.Provider == ProviderAnthropic:
		req.Header.Set("x-api-key", p.APIKey)
		req.Header.Set("anthropic-version", "2023-06-01")
	case p.APIKey != "":
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}
	res, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = res.Body.Close() }()
	switch {
	case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
		return nil, false, fmt.Errorf("%s %w (%d)", req.URL.Host, ErrModelKey, res.StatusCode)
	case res.StatusCode/100 != 2:
		return nil, false, fmt.Errorf("%s answered %d", req.URL.Host, res.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return nil, false, err
	}
	out, kinds = listed(raw)
	return out, kinds, nil
}

// listed reads a list of models: {"data": [...]} or the bare list. Only id
// is in every one; what else a provider says of its models is taken where
// it is there and has the usual shape.
func listed(raw []byte) (out []OfferedModel, kinds bool) {
	var all struct {
		Data []json.RawMessage `json:"data"`
	}
	if json.Unmarshal(raw, &all) != nil {
		_ = json.Unmarshal(raw, &all.Data)
	}
	out = []OfferedModel{}
	for _, r := range all.Data {
		var m struct {
			ID           string  `json:"id"`
			Created      float64 `json:"created"`
			CreatedAt    string  `json:"created_at"`
			Type         string  `json:"type"`
			Capabilities struct {
				Chat      bool `json:"completion_chat"`
				Embedding bool `json:"embedding"`
				Tools     bool `json:"function_calling"`
			} `json:"capabilities"`
			Architecture struct {
				Out []string `json:"output_modalities"`
			} `json:"architecture"`
			Parameters []string `json:"supported_parameters"`
			Pricing    struct {
				Prompt     string `json:"prompt"`
				Completion string `json:"completion"`
			} `json:"pricing"`
		}
		// A field of another shape stays empty, and the others are read.
		if err, odd := json.Unmarshal(r, &m), (*json.UnmarshalTypeError)(nil); err != nil && !errors.As(err, &odd) || m.ID == "" {
			continue
		}
		o := OfferedModel{Name: m.ID, Created: int64(m.Created), Input: perMillion(m.Pricing.Prompt), Output: perMillion(m.Pricing.Completion),
			Tools: m.Capabilities.Tools || slices.Contains(m.Parameters, "tools")}
		if t, err := time.Parse(time.RFC3339, m.CreatedAt); err == nil {
			o.Created = t.Unix()
		}
		says := m.Architecture.Out
		kinds = kinds || len(says) > 0
		switch {
		case slices.Contains(says, "embeddings"), m.Capabilities.Embedding, m.Type == ModelEmbeds:
			o.Kind = ModelEmbeds
		case slices.Equal(says, []string{"text"}), m.Capabilities.Chat, m.Type == ModelChats:
			o.Kind = ModelChats
		case len(says) > 0:
			o.Kind = ModelOther
		}
		out = append(out, o)
	}
	slices.SortFunc(out, func(a, b OfferedModel) int { return cmp.Compare(a.Name, b.Name) })
	return slices.CompactFunc(out, func(a, b OfferedModel) bool { return a.Name == b.Name }), kinds
}

// perMillion is a price per token, as a list says it, per million tokens.
func perMillion(s string) *float64 {
	v, err := strconv.ParseFloat(s, 64)
	// Nor is it a price above a dollar per token, or no number at all.
	if err != nil || !(v >= 0 && v <= 1) {
		return nil
	}
	v = math.Round(v*1e12) / 1e6
	return &v
}
