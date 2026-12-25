package api

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"sync"

	"github.com/eigen-hq/eigen-platform/internal/cell"
)

// accountPages is a known AI provider by the name people know, and where in
// their account there a key is made, credit added and the models it has
// shown.
type accountPages struct{ Name, Keys, Credit, Models string }

// providerPages are the known providers by their API host (E-1138): display
// data, so a refusal leads to the page that ends it. The first setup leads
// to the same ones (console/src/lib/keyhelp.ts, a test holds them together).
var providerPages = map[string]accountPages{
	"api.anthropic.com": {Name: "Anthropic", Keys: "https://platform.claude.com/keys/api-keys", Credit: "https://platform.claude.com/settings/billing"},
	"api.openai.com":    {Name: "OpenAI", Keys: "https://platform.openai.com/api-keys", Credit: "https://platform.openai.com/settings/organization/billing", Models: "https://platform.openai.com/settings/organization/limits"},
	"api.mistral.ai":    {Name: "Mistral", Keys: "https://console.mistral.ai/api-keys", Credit: "https://admin.mistral.ai/organization/billing"},
	"openrouter.ai":     {Name: "OpenRouter", Keys: "https://openrouter.ai/settings/keys", Credit: "https://openrouter.ai/settings/credits"},
}

// firstQuestion has each model of a new provider answer once before its key
// is taken (E-1138): its list comes for an account without credit too, and
// the person would read that all is well and get no answer to their first
// question.
func (s *Server) firstQuestion(ctx context.Context, p cell.ModelProvider) error {
	// A server of the company's own may load a model for minutes before it
	// answers: that it is there is enough then.
	near := cell.ProviderView{Provider: p.Provider, BaseURL: p.BaseURL}.Near()
	if near {
		if _, err := s.listModels(ctx, p); err != nil {
			return providerSaidNo(p, "", err)
		}
	}
	models := []string{p.Model}
	if p.Fast != "" && p.Fast != p.Model {
		models = append(models, p.Fast)
	}
	no := make([]error, len(models))
	var all sync.WaitGroup
	for i, m := range models {
		all.Go(func() { no[i] = s.askProvider(ctx, p, m) })
	}
	all.Wait()
	for i, err := range no {
		if err != nil && (!near || !errors.Is(err, context.DeadlineExceeded)) {
			return providerSaidNo(p, models[i], err)
		}
	}
	return nil
}

func (s *Server) askProvider(ctx context.Context, p cell.ModelProvider, model string) error {
	if s.AskModel != nil {
		return s.AskModel(ctx, p, model)
	}
	return p.Ask(ctx, model)
}

// providerSaidNo is why an AI provider cannot be used, with the one step
// that ends it and the page in the account there where it is done. model is
// the one asked, empty for the list. A provider with too much to do or with
// trouble of its own says nothing against the key.
func providerSaidNo(p cell.ModelProvider, model string, err error) *Error {
	host := cell.ProviderView{Provider: p.Provider, BaseURL: p.BaseURL}.Host()
	known := providerPages[host]
	name, there := cmp.Or(known.Name, "The AI provider"), cmp.Or(known.Name, "the provider")
	on := func(page string) string {
		if page == "" {
			return there + "."
		}
		return there + " (" + page + ")"
	}
	why := cell.WhyNot(err)
	if model == "" && (why == cell.NoModel || why == cell.NoReason) {
		why = cell.NoPlace
	}
	var e *Error
	switch why {
	case cell.NoKey:
		e = errorf(http.StatusBadRequest, "%s does not take this key | Often a part is missing at the start or the end, or the key was deleted there. Nothing was saved. | Make a new key at %s | Or copy the one you have once more, all of it. | raw: %v", name, on(known.Keys), err)
	case cell.NoCredit:
		e = errorf(http.StatusBadRequest, "Your account at %s has no credit | The key is right, but nobody answers there without credit. A spending limit you set there does the same once it is reached. Nothing was saved. | Add credit at %s | It can take a few minutes until the credit counts. Then try again. | raw: %v", there, on(known.Credit), err)
	case cell.NoRights:
		e = errorf(http.StatusBadRequest, "This key has too few rights | %s knows it, but it may not list the models or ask them. Nothing was saved. | Make a key with all rights at %s | raw: %v", name, on(known.Keys), err)
	case cell.NoModel:
		e = errorf(http.StatusBadRequest, "%s does not answer with %s | The key is right. Your account there cannot use this model, or it ended. Nothing was saved. | Choose another model (askOfferedModels) | raw: %v", name, model, err)
		if known.Models != "" {
			e.Next = append(e.Next, stepOf("See which ones you have at "+on(known.Models)))
		}
	case cell.NoReason:
		e = errorf(http.StatusBadRequest, "%s does not answer with %s | It refused even a short question to this model and does not say why in words I know. Nothing was saved. | Choose another model (askOfferedModels) | raw: %v", name, model, err)
	case cell.NoPlace:
		e = errorf(http.StatusBadRequest, "There is no AI at this address | Something answers at %s, but not the way an AI provider does. Nothing was saved. | Compare the address with the one your provider names. | raw: %v", host, err)
		if p.Provider == cell.ProviderOpenAI {
			e.Next = append(e.Next, Step{Text: "For most providers it ends in /v1."})
		}
	case cell.Busy:
		e = errorf(http.StatusBadGateway, "%s has too much to do right now | Your key is not the reason. Nothing was saved. | Try again in a minute. | raw: %v", name, err)
	default:
		why = cell.Down
		if known.Name != "" {
			e = errorf(http.StatusBadGateway, "%s does not answer right now | The trouble is on their side or on the way there. Your key is not the reason, and nothing was saved. | Try again in a few minutes. | raw: %v", name, err)
		} else {
			e = errorf(http.StatusBadGateway, "The AI provider does not answer | I asked at %s and nothing came back. Your key is not the reason, and nothing was saved. | Check the address for a typo, or try again in a few minutes. | raw: %v", host, err)
		}
	}
	e.Code = "ai-" + why
	return e
}
