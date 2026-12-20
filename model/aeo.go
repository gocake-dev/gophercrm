package model

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/utility"
	"github.com/gocake-dev/gocake/validation"
)

// Answer engine identifiers. They are persisted verbatim in
// aeo_providers.engine and aeo_answers.engine.
const (
	AEOEngineAnthropic  = "anthropic"
	AEOEngineOpenAI     = "openai"
	AEOEngineGemini     = "gemini"
	AEOEngineKimi       = "kimi"
	AEOEnginePerplexity = "perplexity"
	AEOEngineCustom     = "custom"
)

// SupportedAEOEngines lists the supported GEO/AEO answer engines in display order.
var SupportedAEOEngines = []string{
	AEOEngineAnthropic, AEOEngineOpenAI, AEOEngineGemini, AEOEngineKimi, AEOEnginePerplexity, AEOEngineCustom,
}

// AEO run statuses.
const (
	AEORunQueued    = "queued"
	AEORunRunning   = "running"
	AEORunCompleted = "completed"
	AEORunPartial   = "partial"
	AEORunFailed    = "failed"
)

// AEO domain errors.
var (
	ErrUnsupportedAEOEngine = errors.New("unsupported answer engine")
	ErrMissingAEOProfile    = errors.New("configure a GEO/AEO brand profile before running visibility checks")
	ErrNoActiveAEOPrompts   = errors.New("add at least one active prompt before starting a run")
	ErrNoAEOProviders       = errors.New("configure at least one answer engine provider before starting a run")
	ErrAEORunInProgress     = errors.New("a visibility run is already in progress")
	ErrAEORunNotQueued      = errors.New("visibility run is not queued")
	ErrAEOSecretKeyMissing  = errors.New("security salt is not configured; provider keys cannot be encrypted")
)

// AEOProfile describes the tracked brand, aliases, owned domains, and competitors.
type AEOProfile struct {
	orm.Entity
	ID               int       `json:"id"`
	BrandName        string    `json:"brand_name" orm:"brand_name"`
	Description      string    `json:"description"`
	AliasesJSON      string    `json:"aliases_json" orm:"aliases_json"`
	DomainsJSON      string    `json:"domains_json" orm:"domains_json"`
	CompetitorsJSON  string    `json:"competitors_json" orm:"competitors_json"`
	GenerationEngine string    `json:"generation_engine" orm:"generation_engine"`
	CreatedAt        time.Time `json:"created_at" orm:"created_at"`
	UpdatedAt        time.Time `json:"updated_at" orm:"updated_at"`
}

// Aliases returns the brand's alternative names.
func (p *AEOProfile) Aliases() []string { return decodeAEOList(p.AliasesJSON) }

// Domains returns the brand's owned domains.
func (p *AEOProfile) Domains() []string { return decodeAEOList(p.DomainsJSON) }

// Competitors returns the tracked competitor names.
func (p *AEOProfile) Competitors() []string { return decodeAEOList(p.CompetitorsJSON) }

// AEOProvider stores one answer engine's encrypted API key (never serialized)
// and its model / base URL overrides.
type AEOProvider struct {
	orm.Entity
	ID              int       `json:"id"`
	Engine          string    `json:"engine"`
	EncryptedAPIKey string    `json:"-" orm:"encrypted_api_key"`
	ModelOverride   string    `json:"model_override" orm:"model_override"`
	BaseURLOverride string    `json:"base_url_override" orm:"base_url_override"`
	IsConfigured    bool      `json:"is_configured" orm:"is_configured"`
	CreatedAt       time.Time `json:"created_at" orm:"created_at"`
	UpdatedAt       time.Time `json:"updated_at" orm:"updated_at"`
}

// Model returns the model the engine is queried with: the provider's
// override when set, else the deployment's AEO_MODEL_<ENGINE>, else the
// engine's built-in default.
func (p *AEOProvider) Model() string {
	if p.ModelOverride != "" {
		return p.ModelOverride
	}
	return aeoDefaultModel(p.Engine)
}

// AEOProviderStatus is the API view of one supported engine. It reports whether
// a key is stored but never the key itself.
type AEOProviderStatus struct {
	Engine          string `json:"engine"`
	IsConfigured    bool   `json:"is_configured"`
	HasAPIKey       bool   `json:"has_api_key"`
	Model           string `json:"model"`
	DefaultModel    string `json:"default_model"`
	ModelOverride   string `json:"model_override"`
	BaseURLOverride string `json:"base_url_override"`
}

// Status returns the provider's API view.
func (p *AEOProvider) Status() AEOProviderStatus {
	return AEOProviderStatus{
		Engine:          p.Engine,
		IsConfigured:    p.IsConfigured,
		HasAPIKey:       p.EncryptedAPIKey != "",
		Model:           p.Model(),
		DefaultModel:    aeoDefaultModel(p.Engine),
		ModelOverride:   p.ModelOverride,
		BaseURLOverride: p.BaseURLOverride,
	}
}

// AEOPrompt is a buyer question tracked across answer engines.
type AEOPrompt struct {
	orm.Entity
	ID         int       `json:"id"`
	PromptText string    `json:"prompt_text" orm:"prompt_text"`
	Category   string    `json:"category"`
	IsActive   bool      `json:"is_active" orm:"is_active"`
	CreatedAt  time.Time `json:"created_at" orm:"created_at"`
	UpdatedAt  time.Time `json:"updated_at" orm:"updated_at"`
}

// Accessible restricts mass-assignable fields on AEOPrompt.
func (AEOPrompt) Accessible() map[string]bool {
	return map[string]bool{"prompt_text": true, "category": true, "is_active": true}
}

// AEORun records one visibility run: every active prompt asked on every
// configured engine. CompletedQueries counts recorded answers (successful or
// failed); FailedQueries counts the failed ones.
type AEORun struct {
	orm.Entity
	ID               int        `json:"id"`
	Status           string     `json:"status"`
	TriggeredByID    *int       `json:"triggered_by_id,omitempty" orm:"triggered_by_id"`
	TotalQueries     int        `json:"total_queries" orm:"total_queries"`
	CompletedQueries int        `json:"completed_queries" orm:"completed_queries"`
	FailedQueries    int        `json:"failed_queries" orm:"failed_queries"`
	Error            string     `json:"error"`
	StartedAt        *time.Time `json:"started_at,omitempty" orm:"started_at"`
	CompletedAt      *time.Time `json:"completed_at,omitempty" orm:"completed_at"`
	CreatedAt        time.Time  `json:"created_at" orm:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at" orm:"updated_at"`
}

// AEOAnswer records one engine call for one prompt. A failed call has Error
// set and no answer text; MentionPosition is the rune offset of the first
// brand mention, -1 when the brand is absent.
type AEOAnswer struct {
	orm.Entity
	ID                       int       `json:"id"`
	RunID                    int       `json:"run_id" orm:"run_id"`
	PromptID                 int       `json:"prompt_id" orm:"prompt_id"`
	Engine                   string    `json:"engine"`
	Model                    string    `json:"model"`
	AnswerText               string    `json:"answer_text" orm:"answer_text"`
	Error                    string    `json:"error"`
	LatencyMs                int       `json:"latency_ms" orm:"latency_ms"`
	BrandMentioned           bool      `json:"brand_mentioned" orm:"brand_mentioned"`
	MentionPosition          int       `json:"mention_position" orm:"mention_position"`
	CompetitorsMentionedJSON string    `json:"competitors_mentioned_json" orm:"competitors_mentioned_json"`
	CitationsJSON            string    `json:"citations_json" orm:"citations_json"`
	CreatedAt                time.Time `json:"created_at" orm:"created_at"`
}

// AEOCitation is one source URL an answer pointed at.
type AEOCitation struct {
	orm.Entity
	ID             int    `json:"id"`
	AnswerID       int    `json:"answer_id" orm:"answer_id"`
	RunID          int    `json:"run_id" orm:"run_id"`
	URL            string `json:"url" orm:"url"`
	Domain         string `json:"domain"`
	BrandMentioned bool   `json:"brand_mentioned" orm:"brand_mentioned"`
}

// AEOMention records that an answer named a competitor, and how often.
type AEOMention struct {
	orm.Entity
	ID          int    `json:"id"`
	AnswerID    int    `json:"answer_id" orm:"answer_id"`
	RunID       int    `json:"run_id" orm:"run_id"`
	Competitor  string `json:"competitor"`
	Occurrences int    `json:"occurrences"`
}

// AEOTables groups all GEO/AEO ORM table gateways.
type AEOTables struct {
	Profiles  *orm.Table[AEOProfile]
	Providers *orm.Table[AEOProvider]
	Prompts   *orm.Table[AEOPrompt]
	Runs      *orm.Table[AEORun]
	Answers   *orm.Table[AEOAnswer]
	Citations *orm.Table[AEOCitation]
	Mentions  *orm.Table[AEOMention]

	// NewEngine builds the answer-engine client of a configured provider;
	// NewAnswerEngine by default.
	NewEngine AEOEngineFactory
}

// NewAEOTables constructs all GEO/AEO ORM tables.
func NewAEOTables() *AEOTables {
	profiles := orm.NewTable[AEOProfile](orm.TableConfig{Alias: "AEOProfiles", Table: "aeo_profiles", DisplayField: []string{"brand_name"}})
	profiles.AddBehavior("Timestamp", orm.TimestampsAt())

	providers := orm.NewTable[AEOProvider](orm.TableConfig{Alias: "AEOProviders", Table: "aeo_providers", DisplayField: []string{"engine"}})
	providers.AddBehavior("Timestamp", orm.TimestampsAt())

	prompts := orm.NewTable[AEOPrompt](orm.TableConfig{Alias: "AEOPrompts", Table: "aeo_prompts", DisplayField: []string{"prompt_text"}})
	prompts.OnBeforeMarshal(func(_ context.Context, _ *event.Event, data map[string]any, opts *orm.MarshalEventOptions) error {
		if opts.IsNew {
			orm.ApplyStringDefault(data, "category", "buying")
			if _, ok := data["is_active"]; !ok {
				data["is_active"] = true
			}
		}
		return nil
	})
	prompts.SetValidator(orm.DefaultValidator, validation.NewValidator().
		RequirePresence("prompt_text", validation.On(validation.OnCreate)).
		NotEmptyString("prompt_text", validation.Message("prompt_text is required")).
		MaxLength("prompt_text", 1000).
		MaxLength("category", 64))
	prompts.AddBehavior("Timestamp", orm.TimestampsAt())

	runs := orm.NewTable[AEORun](orm.TableConfig{Alias: "AEORuns", Table: "aeo_runs"})
	runs.AddBehavior("Timestamp", orm.TimestampsAt())

	return &AEOTables{
		Profiles:  profiles,
		Providers: providers,
		Prompts:   prompts,
		Runs:      runs,
		Answers:   orm.NewTable[AEOAnswer](orm.TableConfig{Alias: "AEOAnswers", Table: "aeo_answers"}),
		Citations: orm.NewTable[AEOCitation](orm.TableConfig{Alias: "AEOCitations", Table: "aeo_citations"}),
		Mentions:  orm.NewTable[AEOMention](orm.TableConfig{Alias: "AEOMentions", Table: "aeo_mentions"}),
		NewEngine: NewAnswerEngine,
	}
}

// AEOProfileInput is the editable part of the brand profile.
type AEOProfileInput struct {
	BrandName        string
	Description      string
	Aliases          []string
	Domains          []string
	Competitors      []string
	GenerationEngine string
}

// SaveAEOProfile creates or updates the single brand profile. List entries are
// trimmed, blank and duplicate entries dropped.
func (t *Tables) SaveAEOProfile(ctx context.Context, in AEOProfileInput) (*AEOProfile, error) {
	brand := strings.TrimSpace(in.BrandName)
	if brand == "" {
		return nil, ErrMissingAEOProfile
	}
	engine := strings.ToLower(strings.TrimSpace(in.GenerationEngine))
	if engine != "" && !slices.Contains(SupportedAEOEngines, engine) {
		return nil, ErrUnsupportedAEOEngine
	}
	p, err := t.AEO.Profiles.Find().First(ctx)
	if err != nil {
		return nil, err
	}
	if p == nil {
		p = &AEOProfile{GenerationEngine: AEOEngineAnthropic}
	}
	p.BrandName = brand
	p.Description = strings.TrimSpace(in.Description)
	p.AliasesJSON = encodeAEOList(in.Aliases)
	p.DomainsJSON = encodeAEOList(in.Domains)
	p.CompetitorsJSON = encodeAEOList(in.Competitors)
	if engine != "" {
		p.GenerationEngine = engine
	}
	if err := t.AEO.Profiles.SaveOrFail(ctx, p); err != nil {
		return nil, err
	}
	return p, nil
}

// AEOProviderInput carries a provider settings change. A blank APIKey keeps the
// stored key and ClearAPIKey removes it; a nil override keeps the stored value.
type AEOProviderInput struct {
	APIKey          string
	ClearAPIKey     bool
	ModelOverride   *string
	BaseURLOverride *string
}

// UpsertAEOProvider stores one engine's settings, sealing the API key with
// GoCake's utility.SecretBox. An engine is configured once it has a key; the
// custom (self-hosted, OpenAI-compatible) engine is configured once it has a
// base URL, since such servers often need no key.
func (t *Tables) UpsertAEOProvider(ctx context.Context, engine string, in AEOProviderInput) (*AEOProvider, error) {
	engine = strings.ToLower(strings.TrimSpace(engine))
	if !slices.Contains(SupportedAEOEngines, engine) {
		return nil, ErrUnsupportedAEOEngine
	}
	provider, err := t.AEO.Providers.Find().Where(map[string]any{"AEOProviders.engine": engine}).First(ctx)
	if err != nil {
		return nil, err
	}
	if provider == nil {
		provider = &AEOProvider{Engine: engine}
	}
	if in.ModelOverride != nil {
		provider.ModelOverride = strings.TrimSpace(*in.ModelOverride)
		if len(provider.ModelOverride) > aeoModelMaxLength {
			return nil, validation.NewFieldError("model_override", "maxLength", "is longer than 120 characters")
		}
	}
	if in.BaseURLOverride != nil {
		provider.BaseURLOverride = strings.TrimSpace(*in.BaseURLOverride)
		if err := validateAEOBaseURL(provider.BaseURLOverride); err != nil {
			return nil, err
		}
	}
	if in.ClearAPIKey {
		provider.EncryptedAPIKey = ""
	} else if key := strings.TrimSpace(in.APIKey); key != "" {
		box, err := aeoSecretBox()
		if err != nil {
			return nil, err
		}
		if provider.EncryptedAPIKey, err = box.EncryptString(key); err != nil {
			return nil, err
		}
	}
	if engine == AEOEngineCustom {
		provider.IsConfigured = provider.BaseURLOverride != ""
	} else {
		provider.IsConfigured = provider.EncryptedAPIKey != ""
	}
	if err := t.AEO.Providers.SaveOrFail(ctx, provider); err != nil {
		return nil, err
	}
	return provider, nil
}

// AEOProviderStatuses reports every supported engine, configured or not.
func (t *Tables) AEOProviderStatuses(ctx context.Context) ([]AEOProviderStatus, error) {
	rows, err := t.AEO.Providers.Find().All(ctx)
	if err != nil {
		return nil, err
	}
	byEngine := make(map[string]*AEOProvider, len(rows))
	for i := range rows {
		byEngine[rows[i].Engine] = &rows[i]
	}
	out := make([]AEOProviderStatus, 0, len(SupportedAEOEngines))
	for _, engine := range SupportedAEOEngines {
		p := byEngine[engine]
		if p == nil {
			p = &AEOProvider{Engine: engine}
		}
		out = append(out, p.Status())
	}
	return out, nil
}

// validateAEOBaseURL accepts a blank value or an absolute http(s) URL without
// credentials, query or fragment.
func validateAEOBaseURL(raw string) error {
	if raw == "" {
		return nil
	}
	invalid := func(reason string) error {
		return validation.NewFieldError("base_url_override", "url", reason)
	}
	if len(raw) > 255 {
		return invalid("is longer than 255 characters")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return invalid("must be an absolute http(s) URL")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return invalid("must not carry credentials, a query string or a fragment")
	}
	return nil
}

// aeoSecretBox derives the provider-key encryption box from the application
// security salt.
func aeoSecretBox() (*utility.SecretBox, error) {
	salt, err := utility.Salt()
	if err != nil || salt == "" {
		return nil, ErrAEOSecretKeyMissing
	}
	key := sha256.Sum256([]byte(salt))
	return utility.NewSecretBox("v1", key[:], "gophercrm.aeo.provider_key")
}

func decodeAEOList(raw string) []string {
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

func encodeAEOList(values []string) string {
	clean := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" && !slices.ContainsFunc(clean, func(seen string) bool { return strings.EqualFold(seen, v) }) {
			clean = append(clean, v)
		}
	}
	raw, _ := json.Marshal(clean)
	return string(raw)
}
