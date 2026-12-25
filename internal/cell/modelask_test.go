package cell

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// One question of one token tells what is wrong with a new key, however its
// provider says it (E-1138).
func TestAskProvider(t *testing.T) {
	const key, model = "sk-secret-1", "big-1"
	type answer struct {
		status int
		body   string
	}
	for name, c := range map[string]struct {
		provider string
		// answers are the provider's, call after call; the last one stays.
		answers []answer
		// why is empty where the key is taken.
		why  string
		asks int
	}{
		"it answers":                    {ProviderOpenAI, []answer{{200, `{"choices":[{"message":{"content":"Yes"},"finish_reason":"length"}]}`}}, "", 1},
		"it answers with nothing said":  {ProviderOpenAI, []answer{{200, `{"choices":[],"usage":{"completion_tokens":1}}`}}, "", 1},
		"the other standard answers":    {ProviderAnthropic, []answer{{200, `{"type":"message","content":[],"stop_reason":"max_tokens"}`}}, "", 1},
		"too many calls prove the key":  {ProviderOpenAI, []answer{{429, `{"error":{"message":"Rate limit reached for requests","type":"requests","code":"rate_limit_exceeded"}}`}}, "", 1},
		"too many calls there too":      {ProviderAnthropic, []answer{{429, `{"type":"error","error":{"type":"rate_limit_error","message":"This request would exceed your organization's rate limit"}}`}}, "", 1},
		"a newer name for the limit":    {ProviderOpenAI, []answer{{400, `{"error":{"message":"Unsupported parameter: 'max_tokens' is not supported with this model. Use 'max_completion_tokens' instead.","type":"invalid_request_error","param":"max_tokens","code":"unsupported_parameter"}}`}, {200, `{"choices":[{}]}`}}, "", 2},
		"one token too short to think":  {ProviderOpenAI, []answer{{400, `{"error":{"message":"Unsupported parameter: 'max_tokens'","param":"max_tokens"}}`}, {400, `{"error":{"message":"Could not finish the message because max_tokens or model output limit was reached.","type":"invalid_request_error","param":null,"code":null}}`}}, "", 2},
		"no credit after the new name":  {ProviderOpenAI, []answer{{400, `{"error":{"message":"Unsupported parameter: 'max_tokens'","param":"max_tokens"}}`}, {429, `{"error":{"message":"You exceeded your current quota, please check your plan and billing details.","type":"insufficient_quota","param":null,"code":"insufficient_quota"}}`}}, NoCredit, 2},
		"no credit":                     {ProviderOpenAI, []answer{{429, `{"error":{"message":"You exceeded your current quota","type":"insufficient_quota","code":"insufficient_quota"}}`}}, NoCredit, 1},
		"no credit, by the status":      {ProviderOpenAI, []answer{{402, `{"error":{"code":402,"message":"Insufficient credits"}}`}}, NoCredit, 1},
		"no credit, in its words":       {ProviderAnthropic, []answer{{400, `{"type":"error","error":{"type":"invalid_request_error","message":"Your credit balance is too low to access the API. Please go to Plans & Billing."}}`}}, NoCredit, 1},
		"no credit, by its limit":       {ProviderAnthropic, []answer{{429, `{"type":"error","error":{"type":"rate_limit_error","message":"x","details":{"error_code":"enforced_spend_limit_reached"}}}`}}, NoCredit, 1},
		"a suspended account":           {ProviderOpenAI, []answer{{412, `{"error":"Account is suspended, please go to account/billing"}`}}, NoCredit, 1},
		"a wrong key":                   {ProviderOpenAI, []answer{{401, `{"error":{"message":"Incorrect API key provided: sk-secret-1.","type":"invalid_request_error","code":"invalid_api_key"}}`}}, NoKey, 1},
		"a wrong key at the other":      {ProviderAnthropic, []answer{{401, `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key"}}`}}, NoKey, 1},
		"a wrong key without words":     {ProviderOpenAI, []answer{{401, `Unauthorized`}}, NoKey, 1},
		"a wrong key as a bad request":  {ProviderOpenAI, []answer{{400, `[{"error":{"code":400,"message":"API key not valid. Please pass a valid API key.","status":"INVALID_ARGUMENT"}}]`}}, NoKey, 1},
		"a key without rights":          {ProviderOpenAI, []answer{{401, `{"error":{"message":"You have insufficient permissions for this operation. Missing scopes: model.request.","type":"invalid_request_error","param":null,"code":null}}`}}, NoRights, 1},
		"rights at the other":           {ProviderAnthropic, []answer{{403, `{"type":"error","error":{"type":"permission_error","message":"Your API key does not have permission to use the specified resource."}}`}}, NoRights, 1},
		"a model that is not there":     {ProviderOpenAI, []answer{{404, "{\"error\":{\"message\":\"The model `big-1` does not exist or you do not have access to it.\",\"type\":\"invalid_request_error\",\"param\":null,\"code\":\"model_not_found\"}}"}}, NoModel, 1},
		"a model not for this project":  {ProviderOpenAI, []answer{{403, `{"error":{"message":"Project does not have access to model","type":"invalid_request_error","param":null,"code":"model_not_found"}}`}}, NoModel, 1},
		"a model not for the workspace": {ProviderAnthropic, []answer{{403, `{"type":"error","error":{"type":"permission_error","message":"This workspace may not use Big-1"}}`}}, NoModel, 1},
		"a model gone at the other":     {ProviderAnthropic, []answer{{404, `{"type":"error","error":{"type":"not_found_error","message":"model: big-1"}}`}}, NoModel, 1},
		"a model by a bare word":        {ProviderOpenAI, []answer{{404, `{"error":"model 'big-1' not found"}`}}, NoModel, 1},
		"fields it does not take":       {ProviderOpenAI, []answer{{422, `{"detail":[{"type":"extra_forbidden","loc":["body","max_completion_tokens"]}]}`}}, NoReason, 2},
		"an address of something else":  {ProviderOpenAI, []answer{{404, `404 page not found`}}, NoPlace, 1},
		"a web page":                    {ProviderOpenAI, []answer{{200, `<html></html>`}}, NoPlace, 1},
		"an address that moved":         {ProviderOpenAI, []answer{{301, ``}}, NoPlace, 1},
		"an outage":                     {ProviderOpenAI, []answer{{503, `{"error":{"message":"The server is overloaded","type":"server_error","code":"model_overloaded"}}`}}, Down, 1},
		"an outage of its own kind":     {ProviderAnthropic, []answer{{529, `{"type":"error","error":{"type":"overloaded_error","message":"Overloaded"}}`}}, Down, 1},
		"a no inside a good answer":     {ProviderOpenAI, []answer{{200, `{"error":{"message":"No payment method","code":"payment_required"}}`}}, NoCredit, 1},
	} {
		t.Run(name, func(t *testing.T) {
			asks := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				want, sent := "/v1/chat/completions", r.Header.Get("Authorization")
				if c.provider == ProviderAnthropic {
					want, sent = "/v1/messages", "Bearer "+r.Header.Get("x-api-key")
				}
				var body map[string]any
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil || r.Method != http.MethodPost || r.URL.Path != want || sent != "Bearer "+key || body["model"] != model {
					t.Errorf("asked %s %s with %q: %v, %v", r.Method, r.URL.Path, sent, body, err)
				}
				// One token of answer, whatever the limit is called.
				if limit := []any{body["max_tokens"], body["max_completion_tokens"]}[min(asks, 1)]; limit != 1.0 {
					t.Errorf("call %d may answer %v tokens", asks+1, limit)
				}
				a := c.answers[min(asks, len(c.answers)-1)]
				asks++
				w.WriteHeader(a.status)
				_, _ = w.Write([]byte(a.body))
			}))
			defer srv.Close()
			p := ModelProvider{Provider: c.provider, BaseURL: srv.URL, APIKey: key}
			if c.provider == ProviderOpenAI {
				p.BaseURL += "/v1"
			}
			err := p.Ask(context.Background(), model)
			var no *ProviderRefusal
			switch {
			case c.why == "" && err != nil, c.why != "" && (!errors.As(err, &no) || WhyNot(err) != c.why):
				t.Fatalf("%v (%v), want %q", err, no, c.why)
			case err != nil && strings.Contains(err.Error(), key):
				t.Errorf("the key is in the error: %v", err)
			}
			if asks != c.asks {
				t.Errorf("asked %d times, want %d", asks, c.asks)
			}
		})
	}
	if err := (ModelProvider{Provider: ProviderOpenAI, BaseURL: "http://127.0.0.1:1/v1", APIKey: key}).Ask(context.Background(), model); WhyNot(err) != Down {
		t.Errorf("nothing there: %v", err)
	}
}
