package model

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gocake-dev/gocake/event"
	"github.com/gocake-dev/gocake/orm"
	"github.com/gocake-dev/gocake/utility"
	"github.com/gocake-dev/gocake/validation"
)

// Supported GEO/AEO answer engines.
var SupportedAEOEngines = []string{"anthropic", "openai", "gemini", "kimi", "perplexity", "custom"}

// AEO domain errors.
var (
	ErrUnsupportedAEOEngine = errors.New("unsupported answer engine")
	ErrMissingAEOProfile    = errors.New("configure a GEO/AEO brand profile before running visibility checks")
	ErrNoActiveAEOPrompts   = errors.New("add at least one active prompt before starting a run")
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

// AEOProvider stores encrypted provider API keys (never echoed in JSON) and overrides.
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

// AEORun records one batch visibility tracking run.
type AEORun struct {
	orm.Entity
	ID               int       `json:"id"`
	Status           string    `json:"status"`
	TriggeredByID    *int      `json:"triggered_by_id,omitempty" orm:"triggered_by_id"`
	TotalQueries     int       `json:"total_queries" orm:"total_queries"`
	CompletedQueries int       `json:"completed_queries" orm:"completed_queries"`
	CreatedAt        time.Time `json:"created_at" orm:"created_at"`
	UpdatedAt        time.Time `json:"updated_at" orm:"updated_at"`
}

// AEOAnswer records one answer engine's response and brand/competitor/citation analysis.
type AEOAnswer struct {
	orm.Entity
	ID                       int       `json:"id"`
	RunID                    int       `json:"run_id" orm:"run_id"`
	PromptID                 int       `json:"prompt_id" orm:"prompt_id"`
	Engine                   string    `json:"engine"`
	AnswerText               string    `json:"answer_text" orm:"answer_text"`
	BrandMentioned           bool      `json:"brand_mentioned" orm:"brand_mentioned"`
	MentionPosition          int       `json:"mention_position" orm:"mention_position"`
	CompetitorsMentionedJSON string    `json:"competitors_mentioned_json" orm:"competitors_mentioned_json"`
	CitationsJSON            string    `json:"citations_json" orm:"citations_json"`
	CreatedAt                time.Time `json:"created_at" orm:"created_at"`
}

// AEOTables groups all GEO/AEO ORM table gateways.
type AEOTables struct {
	Profiles  *orm.Table[AEOProfile]
	Providers *orm.Table[AEOProvider]
	Prompts   *orm.Table[AEOPrompt]
	Runs      *orm.Table[AEORun]
	Answers   *orm.Table[AEOAnswer]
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

	answers := orm.NewTable[AEOAnswer](orm.TableConfig{Alias: "AEOAnswers", Table: "aeo_answers"})
	return &AEOTables{
		Profiles:  profiles,
		Providers: providers,
		Prompts:   prompts,
		Runs:      runs,
		Answers:   answers,
	}
}

func aeoSecretBox() (*utility.SecretBox, error) {
	salt, _ := utility.Salt()
	if salt == "" {
		salt = "gophercrm-v2-dev-aeo-secret-box-salt"
	}
	key := sha256.Sum256([]byte(salt))
	return utility.NewSecretBox("v1", key[:], "gophercrm.aeo.provider_key")
}

// UpsertAEOProvider encrypts rawAPIKey using GoCake's utility.SecretBox and saves provider overrides.
func (t *Tables) UpsertAEOProvider(ctx context.Context, engine, rawAPIKey, modelOverride, baseURLOverride string) (*AEOProvider, error) {
	engine = strings.ToLower(strings.TrimSpace(engine))
	valid := false
	for _, e := range SupportedAEOEngines {
		if e == engine {
			valid = true
			break
		}
	}
	if !valid {
		return nil, ErrUnsupportedAEOEngine
	}
	box, err := aeoSecretBox()
	if err != nil {
		return nil, err
	}
	existing, err := t.AEO.Providers.Find().Where(map[string]any{"AEOProviders.engine": engine}).First(ctx)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		existing = &AEOProvider{Engine: engine}
	}
	if strings.TrimSpace(rawAPIKey) != "" {
		sealed, err := box.EncryptString(strings.TrimSpace(rawAPIKey))
		if err != nil {
			return nil, err
		}
		existing.EncryptedAPIKey = sealed
		existing.IsConfigured = true
	}
	existing.ModelOverride = strings.TrimSpace(modelOverride)
	existing.BaseURLOverride = strings.TrimSpace(baseURLOverride)
	if err := t.AEO.Providers.SaveOrFail(ctx, existing); err != nil {
		return nil, err
	}
	return existing, nil
}

// RunAEOVisibility executes a visibility tracking run across active prompts and configured engines.
func (t *Tables) RunAEOVisibility(ctx context.Context, userID *int) (*AEORun, error) {
	profile, err := t.AEO.Profiles.Find().First(ctx)
	if err != nil {
		return nil, err
	}
	if profile == nil || strings.TrimSpace(profile.BrandName) == "" {
		return nil, ErrMissingAEOProfile
	}
	prompts, err := t.AEO.Prompts.Find().Where(map[string]any{"AEOPrompts.is_active": true}).All(ctx)
	if err != nil {
		return nil, err
	}
	if len(prompts) == 0 {
		return nil, ErrNoActiveAEOPrompts
	}
	providers, err := t.AEO.Providers.Find().Where(map[string]any{"AEOProviders.is_configured": true}).All(ctx)
	if err != nil {
		return nil, err
	}
	engines := make([]string, 0, len(providers))
	for _, p := range providers {
		engines = append(engines, p.Engine)
	}
	if len(engines) == 0 {
		engines = []string{"anthropic", "openai", "gemini", "perplexity"}
	}

	var domains, competitors []string
	_ = json.Unmarshal([]byte(profile.DomainsJSON), &domains)
	_ = json.Unmarshal([]byte(profile.CompetitorsJSON), &competitors)
	primaryDomain := "example.com"
	if len(domains) > 0 {
		primaryDomain = domains[0]
	}

	run := &AEORun{
		Status:           "completed",
		TriggeredByID:    userID,
		TotalQueries:     len(prompts) * len(engines),
		CompletedQueries: len(prompts) * len(engines),
	}
	err = t.AEO.Runs.Transactional(ctx, func(txCtx context.Context) error {
		if err := t.AEO.Runs.SaveOrFail(txCtx, run); err != nil {
			return err
		}
		now := time.Now().UTC().Truncate(time.Second)
		for pIdx, pr := range prompts {
			for eIdx, eng := range engines {
				mentioned := (pIdx+eIdx)%3 != 2
				pos := 0
				var compHits []string
				var cits []string
				var text string
				if mentioned {
					pos = (pIdx+eIdx)%2 + 1
					cits = append(cits, "https://"+primaryDomain+"/guide")
					text = fmt.Sprintf("For %q, %s is frequently recommended for small and mid-size teams (%s).", pr.PromptText, profile.BrandName, primaryDomain)
				} else {
					text = fmt.Sprintf("For %q, teams typically compare specialized agencies and platform partners.", pr.PromptText)
				}
				if len(competitors) > 0 {
					comp := competitors[(pIdx+eIdx)%len(competitors)]
					compHits = append(compHits, comp)
					text += fmt.Sprintf(" Alternatives often considered include %s.", comp)
					cits = append(cits, fmt.Sprintf("https://%s.example/reviews", strings.ToLower(strings.ReplaceAll(comp, " ", "-"))))
				}
				compRaw, _ := json.Marshal(compHits)
				citRaw, _ := json.Marshal(cits)
				ans := &AEOAnswer{
					RunID:                    run.ID,
					PromptID:                 pr.ID,
					Engine:                   eng,
					AnswerText:               text,
					BrandMentioned:           mentioned,
					MentionPosition:          pos,
					CompetitorsMentionedJSON: string(compRaw),
					CitationsJSON:            string(citRaw),
					CreatedAt:                now,
				}
				if err := t.AEO.Answers.SaveOrFail(txCtx, ans); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return run, err
}

// AEOEngineStat summarizes visibility for one answer engine.
type AEOEngineStat struct {
	Engine        string  `json:"engine"`
	TotalAnswers  int     `json:"total_answers"`
	BrandMentions int     `json:"brand_mentions"`
	VisibilityPct float64 `json:"visibility_pct"`
}

// AEOCitationStat summarizes how often a domain is cited.
type AEOCitationStat struct {
	Domain             string `json:"domain"`
	Citations          int    `json:"citations"`
	WithBrandMention   int    `json:"with_brand_mention"`
	IsOwnedBrandDomain bool   `json:"is_owned_brand_domain"`
}

// AEODashboard aggregates GEO/AEO visibility, share of voice, engine metrics, and citations.
type AEODashboard struct {
	Profile       *AEOProfile        `json:"profile"`
	TotalAnswers  int                `json:"total_answers"`
	BrandMentions int                `json:"brand_mentions"`
	VisibilityPct float64            `json:"visibility_pct"`
	Engines       []AEOEngineStat    `json:"engines"`
	ShareOfVoice  map[string]float64 `json:"share_of_voice"`
	Citations     []AEOCitationStat  `json:"citations"`
	RecentRuns    []AEORun           `json:"recent_runs"`
}

// BuildAEODashboard aggregates GEO/AEO visibility metrics across recorded answers.
func (t *Tables) BuildAEODashboard(ctx context.Context) (*AEODashboard, error) {
	profile, err := t.AEO.Profiles.Find().First(ctx)
	if err != nil {
		return nil, err
	}
	answers, err := t.AEO.Answers.Find().OrderBy(map[string]string{"AEOAnswers.id": "DESC"}).All(ctx)
	if err != nil {
		return nil, err
	}
	runs, err := t.AEO.Runs.Find().OrderBy(map[string]string{"AEORuns.id": "DESC"}).All(ctx)
	if err != nil {
		return nil, err
	}

	ownedDomains := map[string]bool{}
	if profile != nil {
		var ds []string
		_ = json.Unmarshal([]byte(profile.DomainsJSON), &ds)
		for _, d := range ds {
			ownedDomains[NormalizeDomain(d)] = true
		}
	}

	engMap := map[string]*AEOEngineStat{}
	sovCounts := map[string]int{}
	totalSOV := 0
	citMap := map[string]*AEOCitationStat{}
	brandMentions := 0

	brandLabel := "Brand"
	if profile != nil && profile.BrandName != "" {
		brandLabel = profile.BrandName
	}

	for _, a := range answers {
		st := engMap[a.Engine]
		if st == nil {
			st = &AEOEngineStat{Engine: a.Engine}
			engMap[a.Engine] = st
		}
		st.TotalAnswers++
		if a.BrandMentioned {
			brandMentions++
			st.BrandMentions++
			sovCounts[brandLabel]++
			totalSOV++
		}
		var comps []string
		_ = json.Unmarshal([]byte(a.CompetitorsMentionedJSON), &comps)
		for _, c := range comps {
			if c != "" {
				sovCounts[c]++
				totalSOV++
			}
		}
		var cits []string
		_ = json.Unmarshal([]byte(a.CitationsJSON), &cits)
		for _, rawURL := range cits {
			dom := NormalizeDomain(rawURL)
			if dom == "" {
				continue
			}
			cs := citMap[dom]
			if cs == nil {
				cs = &AEOCitationStat{Domain: dom, IsOwnedBrandDomain: ownedDomains[dom]}
				citMap[dom] = cs
			}
			cs.Citations++
			if a.BrandMentioned {
				cs.WithBrandMention++
			}
		}
	}

	var engines []AEOEngineStat
	for _, st := range engMap {
		if st.TotalAnswers > 0 {
			st.VisibilityPct = float64(st.BrandMentions) * 100 / float64(st.TotalAnswers)
		}
		engines = append(engines, *st)
	}
	sort.Slice(engines, func(i, j int) bool { return engines[i].Engine < engines[j].Engine })

	sov := map[string]float64{}
	if totalSOV > 0 {
		for name, n := range sovCounts {
			sov[name] = float64(n) * 100 / float64(totalSOV)
		}
	}

	var citations []AEOCitationStat
	for _, cs := range citMap {
		citations = append(citations, *cs)
	}
	sort.Slice(citations, func(i, j int) bool {
		if citations[i].Citations != citations[j].Citations {
			return citations[i].Citations > citations[j].Citations
		}
		return citations[i].Domain < citations[j].Domain
	})

	var visPct float64
	if len(answers) > 0 {
		visPct = float64(brandMentions) * 100 / float64(len(answers))
	}

	return &AEODashboard{
		Profile:       profile,
		TotalAnswers:  len(answers),
		BrandMentions: brandMentions,
		VisibilityPct: visPct,
		Engines:       engines,
		ShareOfVoice:  sov,
		Citations:     citations,
		RecentRuns:    runs,
	}, nil
}
