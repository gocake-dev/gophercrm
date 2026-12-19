package model

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/gocake-dev/gocake/jobs"
	"github.com/gocake-dev/gocake/orm"
)

const (
	// aeoRunConcurrency bounds how many engine calls are in flight at once. It
	// is deliberately modest so a run stays inside every engine's rate limit.
	aeoRunConcurrency = 4
	// aeoQueryTimeout is the deadline of one engine call. Engines that search
	// the web or think before answering are routinely slow.
	aeoQueryTimeout = 2 * time.Minute
	// aeoRunStaleAfter is how long a queued or running run may go without
	// progress before it is considered abandoned (its worker died) and no
	// longer blocks new runs.
	aeoRunStaleAfter = 15 * time.Minute
	// aeoRunCleanupTimeout bounds the writes that finalize a run whose context
	// was cancelled.
	aeoRunCleanupTimeout = 5 * time.Second
)

// JobAEORun is the background job that executes a queued visibility run.
const JobAEORun = "crm.aeo.run"

// AEORunJob is the payload of JobAEORun.
type AEORunJob struct {
	RunID int `json:"run_id"`
}

// QueueAEORun records a new visibility run (see StartAEORun) and queues the
// job that executes it, in one transaction.
func (t *Tables) QueueAEORun(ctx context.Context, userID *int) (*AEORun, error) {
	var run *AEORun
	err := t.AEO.Runs.Transactional(ctx, func(txCtx context.Context) error {
		var err error
		if run, err = t.StartAEORun(txCtx, userID); err != nil {
			return err
		}
		queue, err := t.Queue()
		if err != nil {
			return err
		}
		_, err = queue.Enqueue(txCtx, JobAEORun, AEORunJob{RunID: run.ID})
		return err
	})
	if err != nil {
		return nil, err
	}
	return run, nil
}

// HandleAEORunJob is the JobAEORun handler. A run executes at most once: it is
// claimed before any engine is asked, so a redelivered job finds it no longer
// queued and is discarded rather than asking the engines again.
func (t *Tables) HandleAEORunJob(ctx context.Context, p AEORunJob) error {
	_, err := t.ProcessAEORun(ctx, p.RunID)
	if errors.Is(err, ErrAEORunNotQueued) {
		return jobs.Discard(err)
	}
	return err
}

var aeoActiveRunStatuses = []any{AEORunQueued, AEORunRunning}

// StartAEORun records a new visibility run in the queued state. It fails,
// writing nothing, when the brand profile, active prompts or configured
// providers are missing, or while another run is still in progress. The run is
// executed by ProcessAEORun.
func (t *Tables) StartAEORun(ctx context.Context, userID *int) (*AEORun, error) {
	profile, err := t.AEO.Profiles.Find().First(ctx)
	if err != nil {
		return nil, err
	}
	if profile == nil {
		return nil, ErrMissingAEOProfile
	}
	prompts, err := t.AEO.Prompts.Find().Where(map[string]any{"AEOPrompts.is_active": true}).Count(ctx)
	if err != nil {
		return nil, err
	}
	if prompts == 0 {
		return nil, ErrNoActiveAEOPrompts
	}
	providers, err := t.AEO.Providers.Find().Where(map[string]any{"AEOProviders.is_configured": true}).Count(ctx)
	if err != nil {
		return nil, err
	}
	if providers == 0 {
		return nil, ErrNoAEOProviders
	}

	run := &AEORun{Status: AEORunQueued, TriggeredByID: userID, TotalQueries: prompts * providers}
	err = t.AEO.Runs.Transactional(ctx, func(txCtx context.Context) error {
		now := time.Now().UTC()
		if _, err := t.AEO.Runs.UpdateAll(txCtx,
			map[string]any{"status": AEORunFailed, "error": "abandoned: no progress was recorded", "completed_at": now, "updated_at": now},
			map[string]any{"status IN": aeoActiveRunStatuses, "updated_at <": now.Add(-aeoRunStaleAfter)},
		); err != nil {
			return err
		}
		active, err := t.AEO.Runs.Exists(txCtx, map[string]any{"status IN": aeoActiveRunStatuses})
		if err != nil {
			return err
		}
		if active {
			return ErrAEORunInProgress
		}
		return t.AEO.Runs.SaveOrFail(txCtx, run)
	})
	if err != nil {
		return nil, err
	}
	return run, nil
}

// aeoTask is one (prompt × engine) pair of a run.
type aeoTask struct {
	prompt AEOPrompt
	engine AnswerEngine
}

// aeoTaskResult is the outcome of one engine call.
type aeoTaskResult struct {
	task      aeoTask
	answer    EngineAnswer
	err       error
	latencyMs int
}

// ProcessAEORun executes a queued run: it asks every active prompt on every
// configured engine, records one answer per pair (a failed call is recorded
// with its error and no text), keeps the run's progress counters current and
// finally marks the run completed, partial or failed. It returns the finished
// run.
//
// The run is claimed atomically, so a second call for the same run returns
// ErrAEORunNotQueued. Cancelling ctx interrupts the run: no further call is
// dispatched, calls cut short are counted as failed without an answer row, and
// the run is still finalized.
func (t *Tables) ProcessAEORun(ctx context.Context, runID int) (*AEORun, error) {
	now := time.Now().UTC()
	claimed, err := t.AEO.Runs.UpdateAll(ctx,
		map[string]any{"status": AEORunRunning, "started_at": now, "updated_at": now},
		map[string]any{"id": runID, "status": AEORunQueued},
	)
	if err != nil {
		return nil, err
	}
	if claimed == 0 {
		if _, err := t.AEO.Runs.Get(ctx, runID); err != nil {
			return nil, err
		}
		return nil, ErrAEORunNotQueued
	}

	// Finalization must outlive a cancelled run context.
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), aeoRunCleanupTimeout)
	defer cancel()

	plan, blocked, err := t.planAEORun(ctx)
	if err != nil {
		return nil, errors.Join(err, t.finishAEORun(cleanupCtx, runID, 0, 0, 0, "could not load the run's prompts and providers"))
	}
	if blocked != "" {
		if err := t.finishAEORun(cleanupCtx, runID, 0, 0, 0, blocked); err != nil {
			return nil, err
		}
		return t.AEO.Runs.Get(cleanupCtx, runID)
	}
	defer plan.egress.close()

	brandTerms := append([]string{plan.profile.BrandName}, plan.profile.Aliases()...)
	competitors := plan.profile.Competitors()
	total := len(plan.tasks)

	results := make(chan aeoTaskResult)
	go dispatchAEOTasks(ctx, plan.tasks, results)

	// Engine calls run concurrently; every database write happens here, on
	// one goroutine. recorded counts answer rows, succeeded the ones that
	// carry a real answer.
	recorded, succeeded := 0, 0
	var storeErr error
	for result := range results {
		if result.err != nil && ctx.Err() != nil {
			// Interrupted, not answered: a cancelled call is no evidence about
			// the brand, so it counts as failed but is not recorded.
			continue
		}
		if err := t.recordAEOAnswer(ctx, runID, result, brandTerms, competitors); err != nil {
			storeErr = err
			continue
		}
		recorded++
		if result.err == nil {
			succeeded++
		}
		// A lost progress write only delays the counters; the terminal write
		// below is the one that must succeed.
		_, _ = t.AEO.Runs.UpdateAll(ctx,
			map[string]any{"total_queries": total, "completed_queries": recorded, "failed_queries": recorded - succeeded, "updated_at": time.Now().UTC()},
			map[string]any{"id": runID},
		)
	}

	message := ""
	switch {
	case ctx.Err() != nil:
		message = "interrupted before every engine was asked"
	case storeErr != nil:
		message = "some answers could not be stored"
	}
	// Every query without a recorded real answer is a failed one: a failed
	// call, a lost write, or a call the interruption never let happen.
	if err := t.finishAEORun(cleanupCtx, runID, total, recorded, total-succeeded, message); err != nil {
		return nil, err
	}
	if storeErr != nil && ctx.Err() == nil {
		return nil, storeErr
	}
	return t.AEO.Runs.Get(cleanupCtx, runID)
}

// aeoRunPlan is what a run asks: every active prompt on every engine.
type aeoRunPlan struct {
	profile *AEOProfile
	tasks   []aeoTask
	egress  *AEOEgress
}

// planAEORun loads the profile, the active prompts and the configured
// providers as they are when the run executes, and builds the engines. When
// the run has nothing it can ask, it returns the reason as blocked instead of
// a plan: the run is then finished as failed with that message.
func (t *Tables) planAEORun(ctx context.Context) (plan *aeoRunPlan, blocked string, err error) {
	profile, err := t.AEO.Profiles.Find().First(ctx)
	if err != nil {
		return nil, "", err
	}
	if profile == nil {
		return nil, ErrMissingAEOProfile.Error(), nil
	}
	prompts, err := t.AEO.Prompts.Find().
		Where(map[string]any{"AEOPrompts.is_active": true}).
		OrderBy(map[string]string{"AEOPrompts.id": "ASC"}).
		All(ctx)
	if err != nil {
		return nil, "", err
	}
	if len(prompts) == 0 {
		return nil, ErrNoActiveAEOPrompts.Error(), nil
	}
	providers, err := t.AEO.Providers.Find().
		Where(map[string]any{"AEOProviders.is_configured": true}).
		OrderBy(map[string]string{"AEOProviders.engine": "ASC"}).
		All(ctx)
	if err != nil {
		return nil, "", err
	}
	if len(providers) == 0 {
		return nil, ErrNoAEOProviders.Error(), nil
	}
	egress := NewAEOEgress(t.Outbound.Egress)

	engines := make([]AnswerEngine, 0, len(providers))
	for i := range providers {
		engines = append(engines, t.buildAEOEngine(&providers[i], egress))
	}
	plan = &aeoRunPlan{profile: profile, egress: egress, tasks: make([]aeoTask, 0, len(prompts)*len(engines))}
	for _, prompt := range prompts {
		for _, engine := range engines {
			plan.tasks = append(plan.tasks, aeoTask{prompt: prompt, engine: engine})
		}
	}
	return plan, "", nil
}

// buildAEOEngine decrypts the provider's key and builds its client. A provider
// that cannot be built still takes part in the run: every one of its answers
// is recorded as failed with the reason.
func (t *Tables) buildAEOEngine(p *AEOProvider, egress *AEOEgress) AnswerEngine {
	unusable := func(category string) AnswerEngine {
		return &unusableEngine{name: p.Engine, model: p.Model(), err: &AnswerEngineError{Engine: p.Engine, Category: category}}
	}
	apiKey := ""
	if p.EncryptedAPIKey != "" {
		box, err := aeoSecretBox()
		if err != nil {
			return unusable(aeoFailureCredential)
		}
		if apiKey, err = box.DecryptString(p.EncryptedAPIKey); err != nil {
			return unusable(aeoFailureCredential)
		}
	}
	engine, err := t.AEO.NewEngine(p, apiKey, egress)
	if err != nil {
		return &unusableEngine{name: p.Engine, model: p.Model(), err: classifyAEOEngineError(p.Engine, err)}
	}
	return engine
}

// unusableEngine stands in for a provider whose client could not be built.
type unusableEngine struct {
	name  string
	model string
	err   error
}

func (e *unusableEngine) Name() string  { return e.name }
func (e *unusableEngine) Model() string { return e.model }
func (e *unusableEngine) Ask(context.Context, string) (EngineAnswer, error) {
	return EngineAnswer{}, e.err
}

// dispatchAEOTasks asks every task with bounded concurrency and closes results
// once all dispatched calls have reported. Tasks not yet dispatched when ctx is
// cancelled are dropped.
func dispatchAEOTasks(ctx context.Context, tasks []aeoTask, results chan<- aeoTaskResult) {
	var wg sync.WaitGroup
	slots := make(chan struct{}, aeoRunConcurrency)
	for _, task := range tasks {
		if ctx.Err() != nil {
			break
		}
		slots <- struct{}{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() { <-slots }()
			results <- askAEOEngine(ctx, task)
		}()
	}
	wg.Wait()
	close(results)
}

// askAEOEngine performs one engine call under the per-query deadline. Any
// failure, a panicking engine included, comes back as an *AnswerEngineError.
func askAEOEngine(ctx context.Context, task aeoTask) (result aeoTaskResult) {
	result.task = task
	queryCtx, cancel := context.WithTimeout(ctx, aeoQueryTimeout)
	defer cancel()
	started := time.Now()
	defer func() {
		result.latencyMs = int(time.Since(started).Milliseconds())
		// The panic value may be engine-controlled; it is dropped.
		if recover() != nil {
			result.answer = EngineAnswer{}
			result.err = &AnswerEngineError{Engine: task.engine.Name(), Category: aeoFailureUnknown}
		}
	}()
	answer, err := task.engine.Ask(queryCtx, task.prompt.PromptText)
	if err != nil {
		result.err = classifyAEOEngineError(task.engine.Name(), err)
		return result
	}
	result.answer = answer
	return result
}

// recordAEOAnswer persists one answer with its citations and competitor
// mentions. A failed call is stored with its error and no analysis.
func (t *Tables) recordAEOAnswer(ctx context.Context, runID int, result aeoTaskResult, brandTerms, competitors []string) error {
	row := &AEOAnswer{
		RunID:                    runID,
		PromptID:                 result.task.prompt.ID,
		Engine:                   result.task.engine.Name(),
		Model:                    result.task.engine.Model(),
		LatencyMs:                result.latencyMs,
		MentionPosition:          -1,
		CompetitorsMentionedJSON: "{}",
		CitationsJSON:            "[]",
		CreatedAt:                time.Now().UTC().Truncate(time.Second),
	}
	var sources []AEOSource
	var mentions AEOMentions
	if result.err != nil {
		row.Error = result.err.Error()
	} else {
		mentions = DetectAEOMentions(result.answer.Text, brandTerms, competitors)
		sources = ExtractAEOCitations(result.answer.Text, result.answer.Citations)
		urls := make([]string, 0, len(sources))
		for _, s := range sources {
			urls = append(urls, s.URL)
		}
		competitorsRaw, _ := json.Marshal(mentions.Competitors)
		citationsRaw, _ := json.Marshal(urls)
		row.AnswerText = result.answer.Text
		row.BrandMentioned = mentions.BrandMentioned
		row.MentionPosition = mentions.FirstMentionPos
		row.CompetitorsMentionedJSON = string(competitorsRaw)
		row.CitationsJSON = string(citationsRaw)
	}
	return t.AEO.Answers.Transactional(ctx, func(txCtx context.Context) error {
		if err := t.AEO.Answers.SaveOrFail(txCtx, row, orm.WriteZero("answer_text", "error", "latency_ms")); err != nil {
			return err
		}
		for _, s := range sources {
			citation := &AEOCitation{AnswerID: row.ID, RunID: runID, URL: s.URL, Domain: s.Domain, BrandMentioned: row.BrandMentioned}
			if err := t.AEO.Citations.SaveOrFail(txCtx, citation); err != nil {
				return err
			}
		}
		for name, occurrences := range mentions.Competitors {
			mention := &AEOMention{AnswerID: row.ID, RunID: runID, Competitor: name, Occurrences: occurrences}
			if err := t.AEO.Mentions.SaveOrFail(txCtx, mention); err != nil {
				return err
			}
		}
		return nil
	})
}

// finishAEORun writes a run's terminal status and counters. A run with a
// message that asked nothing is failed whatever its counters say.
func (t *Tables) finishAEORun(ctx context.Context, runID, total, recorded, failed int, message string) error {
	status := aeoRunStatus(total, failed)
	if total == 0 {
		status = AEORunFailed
	}
	now := time.Now().UTC()
	_, err := t.AEO.Runs.UpdateAll(ctx,
		map[string]any{
			"status": status, "error": message, "total_queries": total,
			"completed_queries": recorded, "failed_queries": failed,
			"completed_at": now, "updated_at": now,
		},
		map[string]any{"id": runID},
	)
	return err
}

// aeoRunStatus classifies a finished run by how many of its queries failed.
func aeoRunStatus(total, failed int) string {
	switch {
	case failed == 0:
		return AEORunCompleted
	case failed >= total:
		return AEORunFailed
	default:
		return AEORunPartial
	}
}
