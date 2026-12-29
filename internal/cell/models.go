package cell

import (
	"net/url"
	"regexp"
	"strconv"
	"strings"

	cellv1 "github.com/eigen-hq/eigen-platform/api/v1alpha1"
)

// ModelKeysStopped is the annotation on ConfigMap ModelKeys with the keys
// from outside that reached their budget, space separated (E-232): the
// gateway refuses them. Only the API sets it.
var ModelKeysStopped = cellv1.GroupVersion.Group + "/stopped"

// ModelAppsStopped is the annotation on ConfigMap ModelKeys with the apps
// that reached their model budget, space separated (E-283): the gateway
// refuses their key. Only the API sets it.
var ModelAppsStopped = cellv1.GroupVersion.Group + "/stopped-apps"

// ModelOwnAppsAllowed is the annotation on ConfigMap ModelKeys with the
// people's own apps that may call the models now, space separated
// (E-492): the gateway admits no other own app's key, so one the API has
// not looked at yet waits. Only the API sets it.
var ModelOwnAppsAllowed = cellv1.GroupVersion.Group + "/own-apps-allowed"

// The model gateway (E-80). Every agent reaches its model through one
// gateway in the cell; the provider's key stays there. Bootstrap or the API
// writes the provider into Secret ModelSettings; the operator renders the
// gateway's configuration into Secret ModelsSecret, which only the gateway
// mounts, and tells what is set, without the key, in ConfigMap ModelsStatus.
// The API never reads ModelSettings back. Each agent proves itself to the
// gateway with its own key (Secret of its account, key AgentModelKey); the
// gateway holds only its hash.
const (
	ModelSettings = "cell-agent-llm"
	ModelsSecret  = "cell-models"
	ModelsStatus  = "cell-models-status"
	// ModelsStatusKey holds a ModelsView as JSON.
	ModelsStatusKey = "models.json"
	// ModelsVersionKey holds the resourceVersion of ModelSettings the status
	// was made from: a kept key is written only on top of that version.
	ModelsVersionKey = "settingsVersion"
	AgentModelKey    = "modelKey"
	// AppModelsSecret holds an app's key to the gateway (key AppModelsKey)
	// in the app's namespace (E-81).
	AppModelsSecret = "cell-models"
	AppModelsKey    = "apiKey"
	// Budget holds what AI may cost a month (E-169, E-1351), as JSON in key
	// BudgetKey; only the API writes it.
	Budget    = "cell-budget"
	BudgetKey = "budget.json"
	// BudgetWarnedKey holds the warnings sent this month, space separated.
	BudgetWarnedKey = "warned"
	// ModelsMetricsURL is the gateway's Prometheus endpoint: tokens per
	// account since the gateway started.
	ModelsMetricsURL = "http://cell-models.cell-system.svc.cluster.local:15020/metrics"
	// ModelsURL is where agents reach the gateway; it speaks the Anthropic
	// Messages API and the OpenAI-compatible one.
	ModelsURL = "http://cell-models.cell-system.svc.cluster.local"
	// ModelKeys is the ConfigMap with the keys clients outside the cell
	// reach the gateway with, at ModelsSubdomain (E-231): per name the
	// key's sha256 hash, when it was made and by whom, space separated.
	// Only the API writes it; the key itself is shown once.
	ModelKeys = "cell-model-keys"
	// ClientPrefix starts the gateway account of a key from outside.
	ClientPrefix = "client-"
	// AppAccountPrefix starts the gateway account of an app (E-81).
	AppAccountPrefix = "app-"
	// OwnAccountPrefix starts the account the tokens of a person's own app
	// count in, own-<person>/<app> (E-492). The gateway knows the app's
	// account alone; the API's meter writes this one.
	OwnAccountPrefix = "own-"
	ModelsSubdomain  = "models"
	// ProviderHeader names the provider that gave an answer of the gateway, a
	// refusal too; the gateway's own answers have none (E-1055).
	ProviderHeader = "X-Cell-Provider"
	// ModelAlias is the model name agents ask for; the gateway sends the
	// configured model.
	ModelAlias = "default"
	// FastAlias is the name for short, simple work (E-485): the gateway
	// sends each provider's fast model, or its usual one where it has none.
	FastAlias = "fast"

	ProviderAnthropic = "anthropic"
	ProviderOpenAI    = "openai"
	// ProviderCell is a model the cell runs itself (E-211): one of its
	// Models, by its gateway name (E-1560).
	ProviderCell = "cell"
	// DefaultModel is the Anthropic model without one set (E-33, E-778).
	DefaultModel = "claude-sonnet-5-6"
)

// AppModelName is the gateway's name of an app's model (E-447): its own
// for each app, so two apps' "fast" are apart and none takes "default".
func AppModelName(app, name string) string { return app + "/" + name }

// The gateway's names of the cell's speech model and voice for apps
// (E-447), and the voice's OpenAI-compatible adapter in the API: only the
// gateway reaches its port.
const (
	TranscriptionModel = "speech-to-text"
	SpeechModel        = "text-to-speech"
	VoiceURL           = "http://cell-api.cell-system.svc.cluster.local:8081/v1"
	VoicePort          = 8081
	DoorPort           = 8082 // the page of an app that does not answer (E-1061)
	// ModelTracesHost and ModelTracesPath, on the same port, take the model
	// calls of the apps an admin wants to look into (E-777), as the gateway
	// tells them: OTLP with these attributes of its own.
	ModelTracesHost = "cell-api.cell-system.svc.cluster.local:8081"
	ModelTracesPath = "/v1/traces"
	// MailNewsURL and MailNewsPath, there too, are where the mail server says
	// that mail reached a mailbox (E-1654).
	MailNewsURL     = "http://" + ModelTracesHost + MailNewsPath
	MailNewsPath    = "/v1/mail-news"
	TraceAccount    = "cell.account"
	TracePrompt     = "cell.prompt"
	TraceCompletion = "cell.completion"
	TraceToolCalls  = "cell.toolCalls"
	// SpeechPerHour is how many recordings and texts an app may send in an
	// hour: far more than people dictate and listen to, and an end to an
	// app stuck in a loop.
	SpeechPerHour = 600
	// SpeechModelName is the model the speech server loads (E-162).
	SpeechModelName = "parakeet-tdt-0.6b-v3"
)

// ModelPrefix and a Model's name name the StatefulSet and the Service of
// its copies in the system namespace (E-230).
const ModelPrefix = "cell-model-"

// LocalModelPrefix starts the gateway's name of every model the cell runs:
// cell- and a Model's name. No such name reaches a hosted
// provider, even when no model of that name runs (E-230).
const LocalModelPrefix = "cell-"

// LocalModelContext is how many tokens a model the cell runs reads and
// writes in one call: agents fit their conversation into it (E-890).
const LocalModelContext = 32768

// LocalModelName matches a Model's name, as its resource checks it.
var LocalModelName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`)

// ModelURL is where the gateway reaches a Model's copies.
func ModelURL(name string) string {
	return "http://" + ModelPrefix + name + "." + SystemNamespace + ".svc.cluster.local/v1"
}

// ModelsView is what the cell tells about its model providers (E-280).
type ModelsView struct {
	Configured bool `json:"configured"`
	// Pending tells a provider is set that the gateway does not run yet
	// (E-211): agents take no task, and running tasks wait.
	Pending bool `json:"pending,omitempty"`
	// Model is the cell's model, the one agents get as ModelAlias: the
	// first provider's, by its gateway name.
	Model string `json:"model,omitempty"`
	// Providers in their order: the first serves the cell's model, the
	// others take over in turn while the ones before fail.
	Providers []ProviderView `json:"providers"`
	// TokensPerHour limits each agent and app; 0 means no limit.
	TokensPerHour int64 `json:"tokensPerHour,omitempty"`
	// LongContext takes an agent's conversation once it outgrows the
	// window of the model it calls.
	LongContext *LongContext `json:"longContext,omitempty"`
}

// ProviderView is a provider without its key.
type ProviderView struct {
	Name     string `json:"name"`
	Provider string `json:"provider"`
	BaseURL  string `json:"baseUrl,omitempty"`
	// Model is its usual model, Fast the one for FastAlias; empty, the
	// usual one does both.
	Model string `json:"model"`
	Fast  string `json:"fast,omitempty"`
	// Refused is why it refuses the cell, only to a person (E-1055).
	Refused *ProviderRefuses `json:"refused,omitempty"`
}

// ProviderRefuses is a Refusal in a person's words: what is wrong, what it
// means, and what to do.
type ProviderRefuses struct {
	Refusal
	Detail string `json:"detail" said:"platform"`
	Next   string `json:"next" said:"platform"`
}

// LongContext is the model for long conversations and how many tokens it
// takes.
type LongContext struct {
	Model  string `json:"model"`
	Tokens int64  `json:"tokens"`
}

// ModelProvider is one provider in ModelSettings: its models are
// <Name>/<model> in the gateway (E-280).
type ModelProvider struct {
	Name, Provider, BaseURL, APIKey, Model, Fast string
}

// Models is what Secret ModelSettings holds: one data key per field, so
// the API changes a field by merge patch without reading the Secret. Key
// ModelsOrder names the providers in their order; a provider's fields are
// <name>.provider, .baseUrl, .model, .fast and .apiKey.
type Models struct {
	Providers     []ModelProvider
	TokensPerHour int64
	LongContext   LongContext
	// AppTokensPerDay bounds each app's own key a day (E-541); it comes
	// from ProtectionConfig, not from these settings.
	AppTokensPerDay int64
}

const (
	ModelsOrder             = "order"
	ModelsTokensPerHour     = "tokensPerHour"
	ModelsLongContextModel  = "longContext.model"
	ModelsLongContextTokens = "longContext.tokens"
)

// ProviderName matches a provider's name: no slash, so a gateway name
// splits at its first one, and nothing a name of the cell's own starts
// with.
var ProviderName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,22}[a-z0-9])?$`)

// ReadModels reads Secret ModelSettings' data.
func ReadModels(data map[string][]byte) Models {
	var m Models
	for _, name := range strings.Fields(string(data[ModelsOrder])) {
		f := func(k string) string { return string(data[name+"."+k]) }
		p := ModelProvider{Name: name, Provider: f("provider"), BaseURL: f("baseUrl"), APIKey: f("apiKey"), Model: f("model"), Fast: f("fast")}
		m.Providers = append(m.Providers, p.WithDefaults())
	}
	// An unreadable number is caught by Check.
	number := func(k string) int64 {
		n, _ := strconv.ParseInt(string(data[k]), 10, 64)
		if len(data[k]) > 0 && n <= 0 {
			n = -1
		}
		return n
	}
	m.TokensPerHour = number(ModelsTokensPerHour)
	m.LongContext = LongContext{Model: string(data[ModelsLongContextModel]), Tokens: number(ModelsLongContextTokens)}
	return m
}

// WithDefaults fills in what a provider without it gets: Anthropic, and
// its type's model.
func (p ModelProvider) WithDefaults() ModelProvider {
	if p.Provider == "" {
		p.Provider = ProviderAnthropic
	}
	if p.Model == "" && p.Provider == ProviderAnthropic {
		p.Model = DefaultModel
	}
	if p.Model == "" && p.Provider == ProviderCell {
		p.Model = LocalModelPrefix + DefaultOpenModel
	}
	return p
}

// Check tells what is wrong with the provider, or nil.
func (p ModelProvider) Check() error {
	if !ProviderName.MatchString(p.Name) || p.Name == ModelAlias || p.Name == FastAlias || strings.HasPrefix(p.Name, "cell") {
		return Unfit("This name does not work | It takes small letters, digits and dashes, 24 at most, and does not start with cell. | Try one like the provider's own name. | raw: not %s or %s", ModelAlias, FastAlias)
	}
	switch p.Provider {
	case ProviderAnthropic, ProviderOpenAI:
		if strings.HasPrefix(p.Model, LocalModelPrefix) || strings.HasPrefix(p.Fast, LocalModelPrefix) {
			return Unfit("This model's name does not work | Names that start with %s belong to the models the cell runs itself. | Copy the name from the provider's list.", LocalModelPrefix)
		}
	case ProviderCell:
		if p.Fast != "" || p.BaseURL != "" || p.APIKey != "" {
			return Unfit("This model needs no address and no key | It runs in the cell itself. | Leave those fields empty. | raw: provider %s takes a model alone", ProviderCell)
		}
		if name, ok := strings.CutPrefix(p.Model, LocalModelPrefix); !ok || !LocalModelName.MatchString(name) {
			return Unfit("There is no model of this name | A model the cell runs itself starts with %s, then small letters, digits and dashes. | Pick one from the list.", LocalModelPrefix)
		}
	default:
		return Unfit("This kind of provider is not known | The cell cannot talk to it. | Choose one from the list. | raw: %s, %s or %s", ProviderAnthropic, ProviderOpenAI, ProviderCell)
	}
	if p.Model == "" {
		return Unfit("The model is missing | The cell has to know which one to use. | Choose one from the provider's list.")
	}
	if p.Provider == ProviderOpenAI && p.BaseURL == "" {
		return Unfit("The address is missing | The cell has to know where the provider is. | Copy it from the provider's page. It looks like https://api.openai.com/v1.")
	}
	if p.BaseURL != "" {
		u, err := url.Parse(p.BaseURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return Unfit("This address does not work | It is no web address of a provider. | Copy it from the provider's page. It looks like https://models.example.com/v1.")
		}
	}
	return nil
}

// Check tells what is wrong with the settings, or nil.
func (m Models) Check() error {
	seen := map[string]bool{}
	open := false
	for _, p := range m.Providers {
		if err := p.Check(); err != nil {
			return err
		}
		if seen[p.Name] {
			return Unfit("There are two providers named %s | Each needs a name of its own. | Give one of them another name.", p.Name)
		}
		if p.Provider == ProviderCell && open {
			return Unfit("Your cell already thinks with a model of its own | One of them answers for the whole cell. | Change that one instead of adding %s.", p.Name)
		}
		seen[p.Name], open = true, open || p.Provider == ProviderCell
	}
	if m.TokensPerHour < 0 {
		return Unfit("This limit does not work | It is a whole number above 0. | Change it, or leave it empty for no limit.")
	}
	lc := m.LongContext
	if lc.Tokens < 0 || (lc.Model == "") != (lc.Tokens == 0) {
		return Unfit("The model for long conversations is not complete | It needs the model and how much it can read. | Fill in both, or leave both empty.")
	}
	if lc.Model != "" && !m.Names(lc.Model) {
		return Unfit("The model for long conversations is gone | None of your providers has it. | Choose another one first. | raw: <provider>/<model> or %s<name>", LocalModelPrefix)
	}
	return nil
}

// Names tells whether name is a model the settings reach by name: one of a
// provider set (<provider>/<model>) or of the cell's own (cell-<name>).
func (m Models) Names(name string) bool {
	if strings.HasPrefix(name, LocalModelPrefix) {
		return LocalModelName.MatchString(strings.TrimPrefix(name, LocalModelPrefix))
	}
	p, model, ok := strings.Cut(name, "/")
	return ok && model != "" && m.Provider(p) != nil && m.Provider(p).Provider != ProviderCell
}

// Provider is the provider of that name, or nil.
func (m Models) Provider(name string) *ModelProvider {
	for i := range m.Providers {
		if m.Providers[i].Name == name {
			return &m.Providers[i]
		}
	}
	return nil
}

// StudioPort is where the model gateway passes on what the platform asks the
// provider that makes pictures and films (E-1720).
const StudioPort = 3001

// StudioURL is that address in the cell.
const StudioURL = "http://cell-models." + SystemNamespace + ".svc.cluster.local:3001/v1"

// MadePrefix starts the name a picture's or a film's model has in what the
// cell's AI spent: such a one costs what the provider said, not tokens. Each
// millionth of a dollar counts as one token written.
const MadePrefix = "made/"

// Studio is the first provider that makes pictures and films, or nil. Only
// one is known (internal/studio).
func (m Models) Studio() *ModelProvider {
	for i, p := range m.Providers {
		host := ProviderView{Provider: p.Provider, BaseURL: p.BaseURL}.Host()
		if p.Provider == ProviderOpenAI && (host == "openrouter.ai" || strings.HasSuffix(host, ".openrouter.ai")) {
			return &m.Providers[i]
		}
	}
	return nil
}

// Gateway is the gateway's name of the provider's model.
func (p ModelProvider) Gateway() string {
	if p.Provider == ProviderCell {
		return p.Model
	}
	return p.Name + "/" + p.Model
}

// Hosted tells a provider of the internet is set: it has a key, or an
// OpenAI-compatible address that may need none.
func (p ModelProvider) Hosted() bool {
	return p.Provider != ProviderCell && (p.APIKey != "" || p.Provider == ProviderOpenAI && p.BaseURL != "")
}

// ProviderModel is the provider's own name of a model the gateway names
// <provider>/<model>, which its prices go by; other names are their own.
// Only for names that start with a provider: some providers' model names
// hold a slash.
func ProviderModel(name string) string {
	if _, m, ok := strings.Cut(name, "/"); ok {
		return m
	}
	return name
}

// Chain is the gateway names of the providers' models in their order: the
// cell's model, then the ones that take over.
func (m Models) Chain() []string {
	out := make([]string, 0, len(m.Providers))
	for _, p := range m.Providers {
		out = append(out, p.Gateway())
	}
	return out
}

// View is the settings without keys. A hosted provider is configured once
// set, a model of the cell once it runs, which the operator tells.
func (m Models) View() ModelsView {
	v := ModelsView{Providers: []ProviderView{}, TokensPerHour: max(m.TokensPerHour, 0)}
	for i, p := range m.Providers {
		if i == 0 {
			v.Model = p.Gateway()
		}
		v.Configured = v.Configured || p.Hosted()
		v.Providers = append(v.Providers, ProviderView{Name: p.Name, Provider: p.Provider, BaseURL: p.BaseURL, Model: p.Model, Fast: p.Fast})
	}
	if m.LongContext.Model != "" {
		lc := m.LongContext
		v.LongContext = &lc
	}
	return v
}

// Answering is every model that may answer a call for name, by its
// provider's own name, the first in turn first: the providers' usual or
// fast ones for the aliases ("" is ModelAlias), else the one named.
func (v ModelsView) Answering(name string) []string {
	if name != "" && name != ModelAlias && name != FastAlias {
		return []string{ProviderModel(name)}
	}
	var out []string
	for _, p := range v.Providers {
		m := p.Model
		if name == FastAlias && p.Fast != "" {
			m = p.Fast
		}
		out = append(out, m)
	}
	// Never none while a model answers: a budget checks each of them.
	if out == nil && v.Model != "" {
		out = []string{ProviderModel(v.Model)}
	}
	return out
}

// Settings are the settings v tells, without keys.
func (v ModelsView) Settings() Models {
	m := Models{TokensPerHour: v.TokensPerHour}
	for _, p := range v.Providers {
		m.Providers = append(m.Providers, ModelProvider{Name: p.Name, Provider: p.Provider, BaseURL: p.BaseURL, Model: p.Model, Fast: p.Fast})
	}
	if v.LongContext != nil {
		m.LongContext = *v.LongContext
	}
	return m
}

// ModelsRoom is the ConfigMap in the system namespace where the operator
// tells what memory each machine has for new copies of a model (E-281),
// under ModelsRoomKey.
const (
	ModelsRoom    = "cell-models-room"
	ModelsRoomKey = "room.json"
)

// MachineRoom is the memory a machine offers pods and the memory the pods
// on it ask for: the scheduler places a copy where the difference holds
// it.
type MachineRoom struct {
	Name string `json:"name"`
	// Memory is what the machine offers pods, in bytes.
	Memory int64 `json:"memory"`
	// Requested is what the pods on it ask for, in bytes.
	Requested int64 `json:"requested"`
	// Used is what runs on it needs in all, in bytes: what is in use and what
	// the machine moved to its disk for lack of memory (swap). 0: nobody
	// measures it.
	Used int64 `json:"used,omitempty"`
	// Swapped is the part of Used that lies on the disk.
	Swapped int64 `json:"swapped,omitempty"`
	// Open: ready and taking new pods.
	Open bool `json:"open"`
	// Models are the bytes the copies of each model the cell runs ask for
	// there, by the name clients ask for (cell- and its name).
	Models map[string]int64 `json:"models,omitempty"`
	// Apps and Extras are the bytes each app and each extra (E-700) asks for
	// there.
	Apps   map[string]int64 `json:"apps,omitempty"`
	Extras map[string]int64 `json:"extras,omitempty"`
}
