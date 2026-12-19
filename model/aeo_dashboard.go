package model

import (
	"context"
	"fmt"
	"sort"
	"strconv"

	"github.com/gocake-dev/gocake/orm"
)

const (
	// aeoDashboardRecentRuns is how many runs the dashboard lists.
	aeoDashboardRecentRuns = 10
	// aeoDashboardCitedDomains is how many cited domains the dashboard lists,
	// most cited first.
	aeoDashboardCitedDomains = 100
	// AEOAnswersPageMax caps how many answers one request returns.
	AEOAnswersPageMax = 200
)

// AEOEngineStat summarizes visibility for one answer engine. TotalAnswers
// counts real answers only; calls that failed are in FailedAnswers.
type AEOEngineStat struct {
	Engine        string  `json:"engine"`
	TotalAnswers  int     `json:"total_answers"`
	FailedAnswers int     `json:"failed_answers"`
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

// AEODashboard aggregates GEO/AEO visibility, share of voice, engine metrics,
// and citations over every recorded answer.
type AEODashboard struct {
	Profile             *AEOProfile        `json:"profile"`
	ActivePrompts       int                `json:"active_prompts"`
	ConfiguredProviders int                `json:"configured_providers"`
	TotalAnswers        int                `json:"total_answers"`
	FailedAnswers       int                `json:"failed_answers"`
	BrandMentions       int                `json:"brand_mentions"`
	VisibilityPct       float64            `json:"visibility_pct"`
	Engines             []AEOEngineStat    `json:"engines"`
	ShareOfVoice        map[string]float64 `json:"share_of_voice"`
	Citations           []AEOCitationStat  `json:"citations"`
	RecentRuns          []AEORun           `json:"recent_runs"`
}

// BuildAEODashboard aggregates the visibility metrics. Every figure is counted
// by the database; no answer row is loaded.
func (t *Tables) BuildAEODashboard(ctx context.Context) (*AEODashboard, error) {
	dash := &AEODashboard{Engines: []AEOEngineStat{}, ShareOfVoice: map[string]float64{}, Citations: []AEOCitationStat{}}
	var err error
	if dash.Profile, err = t.AEO.Profiles.Find().First(ctx); err != nil {
		return nil, err
	}
	if dash.ActivePrompts, err = t.AEO.Prompts.Find().Where(map[string]any{"AEOPrompts.is_active": true}).Count(ctx); err != nil {
		return nil, err
	}
	if dash.ConfiguredProviders, err = t.AEO.Providers.Find().Where(map[string]any{"AEOProviders.is_configured": true}).Count(ctx); err != nil {
		return nil, err
	}
	if dash.RecentRuns, err = t.AEO.Runs.Find().OrderBy(map[string]string{"AEORuns.id": "DESC"}).Limit(aeoDashboardRecentRuns).All(ctx); err != nil {
		return nil, err
	}

	answered, err := aeoCountBy(ctx, t.AEO.Answers, "engine", map[string]any{"AEOAnswers.error": ""}, 0)
	if err != nil {
		return nil, err
	}
	failed, err := aeoCountBy(ctx, t.AEO.Answers, "engine", map[string]any{"AEOAnswers.error !=": ""}, 0)
	if err != nil {
		return nil, err
	}
	mentioned, err := aeoCountBy(ctx, t.AEO.Answers, "engine", map[string]any{"AEOAnswers.brand_mentioned": true}, 0)
	if err != nil {
		return nil, err
	}
	engines := map[string]bool{}
	for _, counts := range []map[string]int{answered, failed} {
		for engine := range counts {
			engines[engine] = true
		}
	}
	for engine := range engines {
		stat := AEOEngineStat{Engine: engine, TotalAnswers: answered[engine], FailedAnswers: failed[engine], BrandMentions: mentioned[engine]}
		stat.VisibilityPct = aeoPercent(stat.BrandMentions, stat.TotalAnswers)
		dash.Engines = append(dash.Engines, stat)
		dash.TotalAnswers += stat.TotalAnswers
		dash.FailedAnswers += stat.FailedAnswers
		dash.BrandMentions += stat.BrandMentions
	}
	sort.Slice(dash.Engines, func(i, j int) bool { return dash.Engines[i].Engine < dash.Engines[j].Engine })
	dash.VisibilityPct = aeoPercent(dash.BrandMentions, dash.TotalAnswers)

	// Share of voice: of all the answers that named the brand or a competitor,
	// the share that named each of them.
	voices, err := aeoCountBy(ctx, t.AEO.Mentions, "competitor", nil, 0)
	if err != nil {
		return nil, err
	}
	if dash.BrandMentions > 0 {
		brand := "Brand"
		if dash.Profile != nil {
			brand = dash.Profile.BrandName
		}
		voices[brand] += dash.BrandMentions
	}
	totalVoices := 0
	for _, n := range voices {
		totalVoices += n
	}
	for name, n := range voices {
		dash.ShareOfVoice[name] = aeoPercent(n, totalVoices)
	}

	cited, err := aeoCountBy(ctx, t.AEO.Citations, "domain", nil, aeoDashboardCitedDomains)
	if err != nil {
		return nil, err
	}
	if len(cited) > 0 {
		domains := make([]any, 0, len(cited))
		for domain := range cited {
			domains = append(domains, domain)
		}
		withBrand, err := aeoCountBy(ctx, t.AEO.Citations, "domain", map[string]any{"AEOCitations.brand_mentioned": true, "AEOCitations.domain IN": domains}, 0)
		if err != nil {
			return nil, err
		}
		var owned []string
		if dash.Profile != nil {
			owned = dash.Profile.Domains()
		}
		for domain, n := range cited {
			dash.Citations = append(dash.Citations, AEOCitationStat{
				Domain: domain, Citations: n, WithBrandMention: withBrand[domain], IsOwnedBrandDomain: aeoDomainOwned(domain, owned),
			})
		}
		sort.Slice(dash.Citations, func(i, j int) bool {
			if dash.Citations[i].Citations != dash.Citations[j].Citations {
				return dash.Citations[i].Citations > dash.Citations[j].Citations
			}
			return dash.Citations[i].Domain < dash.Citations[j].Domain
		})
	}
	return dash, nil
}

// aeoCountBy counts a table's rows per value of field (GROUP BY), optionally
// filtered, and optionally keeping only the limit largest groups.
func aeoCountBy[E any](ctx context.Context, table *orm.Table[E], field string, conditions map[string]any, limit int) (map[string]int, error) {
	column := table.AliasField(field)
	q := table.Find()
	q = q.Select(column).SelectAs("total", q.Func().Count("*")).GroupBy(column)
	if conditions != nil {
		q = q.Where(conditions)
	}
	if limit > 0 {
		q = q.OrderBy(map[string]string{"total": "DESC", column: "ASC"}).Limit(limit)
	}
	rows, err := q.AllRows(ctx)
	if err != nil {
		return nil, err
	}
	counts := make(map[string]int, len(rows))
	for _, row := range rows {
		counts[rowString(row[field])] = rowInt(row["total"])
	}
	return counts, nil
}

func rowString(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	case nil:
		return ""
	default:
		return fmt.Sprint(x)
	}
}

func rowInt(v any) int {
	switch x := v.(type) {
	case int64:
		return int(x)
	case int:
		return x
	case uint64:
		return int(x)
	case []byte:
		n, _ := strconv.Atoi(string(x))
		return n
	case string:
		n, _ := strconv.Atoi(x)
		return n
	default:
		return 0
	}
}

func aeoPercent(part, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(part) * 100 / float64(total)
}

// AEOPromptAnswers returns the newest recorded answers of one prompt, at most
// limit (capped at AEOAnswersPageMax), optionally of a single run. The second
// result is false when the prompt does not exist.
func (t *Tables) AEOPromptAnswers(ctx context.Context, promptID, runID, limit int) ([]AEOAnswer, bool, error) {
	exists, err := t.AEO.Prompts.Exists(ctx, map[string]any{"id": promptID})
	if err != nil || !exists {
		return nil, false, err
	}
	conditions := map[string]any{"AEOAnswers.prompt_id": promptID}
	if runID > 0 {
		conditions["AEOAnswers.run_id"] = runID
	}
	rows, err := t.AEO.Answers.Find().
		Where(conditions).
		OrderBy(map[string]string{"AEOAnswers.id": "DESC"}).
		Limit(AEOPageLimit(limit)).
		All(ctx)
	return rows, true, err
}

// AEORunAnswers returns the answers of one run, oldest first, at most limit
// (capped at AEOAnswersPageMax) starting after the answer id afterID.
func (t *Tables) AEORunAnswers(ctx context.Context, runID, afterID, limit int) ([]AEOAnswer, error) {
	return t.AEO.Answers.Find().
		Where(map[string]any{"AEOAnswers.run_id": runID, "AEOAnswers.id >": afterID}).
		OrderBy(map[string]string{"AEOAnswers.id": "ASC"}).
		Limit(AEOPageLimit(limit)).
		All(ctx)
}

// AEOPageLimit clamps a requested page size to (0, AEOAnswersPageMax].
func AEOPageLimit(limit int) int {
	if limit <= 0 || limit > AEOAnswersPageMax {
		return AEOAnswersPageMax
	}
	return limit
}
