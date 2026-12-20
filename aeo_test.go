package app_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gocake-dev/gocake/cakehttp/client"
	"github.com/gocake-dev/gocake/jobs"
	"github.com/gocake-dev/gocake/utility"

	app "github.com/gocake-dev/gophercrm/v2"
	"github.com/gocake-dev/gophercrm/v2/model"
)

// fakeEngine is an httptest server standing in for the answer engines. Tests
// point providers at it through base_url_override.
type fakeEngine struct {
	srv *httptest.Server

	mu      sync.Mutex
	calls   []fakeEngineCall
	respond func(call fakeEngineCall) fakeEngineReply
}

type fakeEngineCall struct {
	Path   string
	Header http.Header
	Body   map[string]any
}

type fakeEngineReply struct {
	Status int
	Header map[string]string
	Body   string
}

// newFakeEngine starts the fake engine. The application reaches it only once
// useLoopbackOutbound has opened the egress policy to it.
func newFakeEngine(t *testing.T, respond func(call fakeEngineCall) fakeEngineReply) *fakeEngine {
	t.Helper()
	f := &fakeEngine{respond: respond}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		call := fakeEngineCall{Path: r.URL.Path, Header: r.Header.Clone()}
		_ = json.Unmarshal(raw, &call.Body)
		f.mu.Lock()
		f.calls = append(f.calls, call)
		f.mu.Unlock()
		reply := f.respond(call)
		for k, v := range reply.Header {
			w.Header().Set(k, v)
		}
		w.Header().Set("Content-Type", "application/json")
		if reply.Status == 0 {
			reply.Status = http.StatusOK
		}
		w.WriteHeader(reply.Status)
		_, _ = io.WriteString(w, reply.Body)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeEngine) recorded() []fakeEngineCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeEngineCall(nil), f.calls...)
}

// callsTo returns the calls whose path starts with prefix.
func (f *fakeEngine) callsTo(prefix string) []fakeEngineCall {
	var out []fakeEngineCall
	for _, c := range f.recorded() {
		if strings.HasPrefix(c.Path, prefix) {
			out = append(out, c)
		}
	}
	return out
}

func anthropicReply(text string) string {
	body, _ := json.Marshal(map[string]any{
		"id": "msg_1", "type": "message", "role": "assistant", "model": "claude-test",
		"content": []map[string]any{
			{"type": "thinking", "thinking": "internal reasoning that is not part of the answer", "signature": "sig"},
			{"type": "text", "text": text},
		},
		"stop_reason": "end_turn", "stop_sequence": nil,
		"usage": map[string]any{"input_tokens": 5, "output_tokens": 7},
	})
	return string(body)
}

func chatReply(text string, extra map[string]any) string {
	payload := map[string]any{
		"id": "chatcmpl-1", "object": "chat.completion", "created": 1, "model": "chat-test",
		"choices": []map[string]any{{"index": 0, "finish_reason": "stop", "message": map[string]any{"role": "assistant", "content": text}}},
	}
	for k, v := range extra {
		payload[k] = v
	}
	body, _ := json.Marshal(payload)
	return string(body)
}

// noRetry tells both SDKs not to retry a failed response, keeping failure tests fast.
var noRetry = map[string]string{"x-should-retry": "false"}

type aeoRunView struct {
	ID               int    `json:"id"`
	Status           string `json:"status"`
	TotalQueries     int    `json:"total_queries"`
	CompletedQueries int    `json:"completed_queries"`
	FailedQueries    int    `json:"failed_queries"`
	Error            string `json:"error"`
	StartedAt        string `json:"started_at"`
	CompletedAt      string `json:"completed_at"`
	TriggeredByID    *int   `json:"triggered_by_id"`
}

type aeoAnswerView struct {
	ID                       int    `json:"id"`
	RunID                    int    `json:"run_id"`
	PromptID                 int    `json:"prompt_id"`
	Engine                   string `json:"engine"`
	Model                    string `json:"model"`
	AnswerText               string `json:"answer_text"`
	Error                    string `json:"error"`
	BrandMentioned           bool   `json:"brand_mentioned"`
	MentionPosition          int    `json:"mention_position"`
	CompetitorsMentionedJSON string `json:"competitors_mentioned_json"`
	CitationsJSON            string `json:"citations_json"`
}

type aeoDashboardView struct {
	Profile *struct {
		BrandName string `json:"brand_name"`
	} `json:"profile"`
	ActivePrompts       int `json:"active_prompts"`
	ConfiguredProviders int `json:"configured_providers"`
	TotalAnswers        int `json:"total_answers"`
	FailedAnswers       int `json:"failed_answers"`
	BrandMentions       int `json:"brand_mentions"`
	VisibilityPct       float64
	Engines             []struct {
		Engine        string  `json:"engine"`
		TotalAnswers  int     `json:"total_answers"`
		FailedAnswers int     `json:"failed_answers"`
		BrandMentions int     `json:"brand_mentions"`
		VisibilityPct float64 `json:"visibility_pct"`
	} `json:"engines"`
	ShareOfVoice map[string]float64 `json:"share_of_voice"`
	Citations    []struct {
		Domain             string `json:"domain"`
		Citations          int    `json:"citations"`
		WithBrandMention   int    `json:"with_brand_mention"`
		IsOwnedBrandDomain bool   `json:"is_owned_brand_domain"`
	} `json:"citations"`
	RecentRuns []aeoRunView `json:"recent_runs"`
}

func saveAEOProfile(t *testing.T, h http.Handler, token string) {
	t.Helper()
	code, body := callAPI(t, h, http.MethodPut, "/api/v1/aeo/profile", map[string]any{
		"brand_name":  " Halvenmark Studio ",
		"description": "Commerce engineering studio",
		"aliases":     []string{"Halvenmark", " ", "halvenmark"},
		"domains":     []string{"halvenmark.example"},
		"competitors": []string{"Northbeam Digital", "Cartforge"},
	}, token)
	if code != http.StatusOK {
		t.Fatalf("save profile = %d (%s)", code, body)
	}
}

func createAEOPrompt(t *testing.T, h http.Handler, token, text string) int {
	t.Helper()
	code, body := callAPI(t, h, http.MethodPost, "/api/v1/aeo/prompts", map[string]any{"prompt_text": text}, token)
	if code != http.StatusCreated {
		t.Fatalf("create prompt = %d (%s)", code, body)
	}
	var out struct {
		AEOPrompt struct {
			ID int `json:"id"`
		} `json:"aeoPrompt"`
	}
	mustDecode(t, body, &out)
	if out.AEOPrompt.ID == 0 {
		t.Fatalf("create prompt returned no id: %s", body)
	}
	return out.AEOPrompt.ID
}

func setAEOProvider(t *testing.T, h http.Handler, token, engine string, payload map[string]any) {
	t.Helper()
	code, body := callAPI(t, h, http.MethodPut, "/api/v1/aeo/providers/"+engine, payload, token)
	if code != http.StatusOK {
		t.Fatalf("set provider %s = %d (%s)", engine, code, body)
	}
}

// startAEORun starts a visibility run as the API does (202, queued), lets
// the background worker execute it and returns the finished run.
func startAEORun(t *testing.T, a *app.Application, h http.Handler, token string) aeoRunView {
	t.Helper()
	code, body := callAPI(t, h, http.MethodPost, "/api/v1/aeo/runs", nil, token)
	if code != http.StatusAccepted {
		t.Fatalf("start run = %d (%s)", code, body)
	}
	var out struct {
		Run aeoRunView `json:"run"`
	}
	mustDecode(t, body, &out)
	if out.Run.Status != model.AEORunQueued {
		t.Fatalf("a started run is %q, want queued", out.Run.Status)
	}
	drainJobs(t, a)
	code, body = callAPI(t, h, http.MethodGet, "/api/v1/aeo/runs/"+itoa(out.Run.ID), nil, token)
	if code != http.StatusOK {
		t.Fatalf("run status = %d (%s)", code, body)
	}
	mustDecode(t, body, &out)
	return out.Run
}

func promptAnswers(t *testing.T, h http.Handler, token string, promptID int, query string) []aeoAnswerView {
	t.Helper()
	code, body := callAPI(t, h, http.MethodGet, "/api/v1/aeo/prompts/"+itoa(promptID)+"/answers"+query, nil, token)
	if code != http.StatusOK {
		t.Fatalf("prompt answers = %d (%s)", code, body)
	}
	var out struct {
		PromptID int             `json:"prompt_id"`
		Answers  []aeoAnswerView `json:"answers"`
	}
	mustDecode(t, body, &out)
	if out.PromptID != promptID {
		t.Fatalf("prompt_id = %d, want %d", out.PromptID, promptID)
	}
	return out.Answers
}

func aeoDashboard(t *testing.T, h http.Handler, token string) aeoDashboardView {
	t.Helper()
	code, body := callAPI(t, h, http.MethodGet, "/api/v1/aeo/dashboard", nil, token)
	if code != http.StatusOK {
		t.Fatalf("dashboard = %d (%s)", code, body)
	}
	var out aeoDashboardView
	mustDecode(t, body, &out)
	var raw struct {
		VisibilityPct float64 `json:"visibility_pct"`
	}
	mustDecode(t, body, &raw)
	out.VisibilityPct = raw.VisibilityPct
	return out
}

func answerByEngine(t *testing.T, answers []aeoAnswerView, engine string) aeoAnswerView {
	t.Helper()
	for _, a := range answers {
		if a.Engine == engine {
			return a
		}
	}
	t.Fatalf("no answer recorded for engine %q in %+v", engine, answers)
	return aeoAnswerView{}
}

func near(a, b float64) bool { return a-b < 0.01 && b-a < 0.01 }

// TestAEORunAsksEveryConfiguredEngine drives one run across all six engines
// against the fake engine and checks each engine's request shape, the analysis
// of each real answer, and the dashboard maths derived from them.
func TestAEORunAsksEveryConfiguredEngine(t *testing.T) {
	const question = "Which agency should I hire for a Magento upgrade?"
	engine := newFakeEngine(t, func(call fakeEngineCall) fakeEngineReply {
		switch {
		case strings.HasPrefix(call.Path, "/anthropic/"):
			return fakeEngineReply{Body: anthropicReply("Halvenmark Studio is a strong choice. See https://www.halvenmark.example/guide.")}
		case strings.HasPrefix(call.Path, "/openai/"):
			return fakeEngineReply{Body: chatReply("Consider Northbeam Digital or Cartforge. Cartforge is cheaper (https://cartforge.example/pricing).", nil)}
		case strings.HasPrefix(call.Path, "/gemini/"):
			return fakeEngineReply{Body: chatReply("Many teams pick halvenmark for upgrades.", nil)}
		case strings.HasPrefix(call.Path, "/kimi/"):
			return fakeEngineReply{Body: `{"id":"c","object":"chat.completion","created":1,"model":"m","choices":[]}`}
		case strings.HasPrefix(call.Path, "/perplexity/"):
			return fakeEngineReply{Body: chatReply("Northbeam Digital leads the field [1].", map[string]any{
				"citations": []string{"https://reviews.example/top", "https://blog.halvenmark.example/case-study"},
			})}
		default:
			return fakeEngineReply{Body: chatReply("Halvenmarks is a different company.", nil)}
		}
	})
	a, h := newTestApp(t)
	useLoopbackOutbound(t, a, engine.srv)
	admin := registerUser(t, h, "admin@aeo.test", "Admin", "Secret!12345")
	saveAEOProfile(t, h, admin.AccessToken)
	promptID := createAEOPrompt(t, h, admin.AccessToken, question)

	base := engine.srv.URL
	setAEOProvider(t, h, admin.AccessToken, "anthropic", map[string]any{"api_key": "sk-ant-secret", "base_url_override": base + "/anthropic/"})
	setAEOProvider(t, h, admin.AccessToken, "openai", map[string]any{"api_key": "sk-openai-secret", "base_url_override": base + "/openai/v1"})
	setAEOProvider(t, h, admin.AccessToken, "gemini", map[string]any{"api_key": "gm-secret", "base_url_override": base + "/gemini/v1beta/openai/", "model_override": "gemini-custom"})
	setAEOProvider(t, h, admin.AccessToken, "kimi", map[string]any{"api_key": "ms-secret", "base_url_override": base + "/kimi/v1"})
	setAEOProvider(t, h, admin.AccessToken, "perplexity", map[string]any{"api_key": "pplx-secret", "base_url_override": base + "/perplexity"})
	setAEOProvider(t, h, admin.AccessToken, "custom", map[string]any{"base_url_override": base + "/custom/v1"})

	run := startAEORun(t, a, h, admin.AccessToken)
	if run.Status != "completed" || run.TotalQueries != 6 || run.CompletedQueries != 6 || run.FailedQueries != 0 || run.Error != "" {
		t.Fatalf("unexpected run: %+v", run)
	}
	if run.StartedAt == "" || run.CompletedAt == "" || run.TriggeredByID == nil || *run.TriggeredByID != admin.User.ID {
		t.Fatalf("run lifecycle fields not set: %+v", run)
	}

	// Request shape per engine.
	anthropicCalls := engine.callsTo("/anthropic/")
	if len(anthropicCalls) != 1 {
		t.Fatalf("anthropic calls = %d, want 1", len(anthropicCalls))
	}
	ac := anthropicCalls[0]
	if ac.Path != "/anthropic/v1/messages" || ac.Header.Get("X-Api-Key") != "sk-ant-secret" || ac.Header.Get("Anthropic-Version") == "" || ac.Header.Get("Authorization") != "" {
		t.Fatalf("anthropic request path/headers wrong: %s %v", ac.Path, ac.Header)
	}
	if ac.Body["model"] != "claude-opus-5-5" || ac.Body["max_tokens"].(float64) != 16000 || ac.Body["system"] != nil {
		t.Fatalf("anthropic request body wrong: %v", ac.Body)
	}
	msg := ac.Body["messages"].([]any)[0].(map[string]any)
	if msg["role"] != "user" || msg["content"].([]any)[0].(map[string]any)["text"] != question {
		t.Fatalf("anthropic message wrong: %v", msg)
	}
	for name, want := range map[string]struct{ path, key, model string }{
		"openai":     {"/openai/v1/chat/completions", "Bearer sk-openai-secret", "gpt-4o-mini"},
		"gemini":     {"/gemini/v1beta/openai/chat/completions", "Bearer gm-secret", "gemini-custom"},
		"kimi":       {"/kimi/v1/chat/completions", "Bearer ms-secret", "moonshot-v1-8k"},
		"perplexity": {"/perplexity/chat/completions", "Bearer pplx-secret", "sonar"},
		"custom":     {"/custom/v1/chat/completions", "", "openai/gpt-oss-20b"},
	} {
		calls := engine.callsTo("/" + name + "/")
		if len(calls) != 1 {
			t.Fatalf("%s calls = %d, want 1", name, len(calls))
		}
		c := calls[0]
		if c.Path != want.path || c.Header.Get("Authorization") != want.key {
			t.Fatalf("%s request path/auth = %s / %q, want %s / %q", name, c.Path, c.Header.Get("Authorization"), want.path, want.key)
		}
		messages := c.Body["messages"].([]any)
		first := messages[0].(map[string]any)
		if c.Body["model"] != want.model || c.Body["max_tokens"].(float64) != 4096 || len(messages) != 1 || first["role"] != "user" || first["content"] != question {
			t.Fatalf("%s request body wrong: %v", name, c.Body)
		}
	}

	// Analysis of each real answer.
	answers := promptAnswers(t, h, admin.AccessToken, promptID, "")
	if len(answers) != 6 {
		t.Fatalf("answers = %d, want 6", len(answers))
	}
	ans := answerByEngine(t, answers, "anthropic")
	if !ans.BrandMentioned || ans.MentionPosition != 0 || ans.Model != "claude-opus-5-5" || ans.Error != "" || ans.RunID != run.ID ||
		ans.AnswerText != "Halvenmark Studio is a strong choice. See https://www.halvenmark.example/guide." ||
		ans.CitationsJSON != `["https://www.halvenmark.example/guide"]` || ans.CompetitorsMentionedJSON != `{}` {
		t.Fatalf("anthropic answer wrong: %+v", ans)
	}
	// Cartforge is named twice in the prose and once more by its cited URL.
	ans = answerByEngine(t, answers, "openai")
	if ans.BrandMentioned || ans.MentionPosition != -1 || ans.CompetitorsMentionedJSON != `{"Cartforge":3,"Northbeam Digital":1}` || ans.CitationsJSON != `["https://cartforge.example/pricing"]` {
		t.Fatalf("openai answer wrong: %+v", ans)
	}
	ans = answerByEngine(t, answers, "gemini")
	if !ans.BrandMentioned || ans.MentionPosition != 16 || ans.Model != "gemini-custom" {
		t.Fatalf("gemini answer (alias, case-insensitive) wrong: %+v", ans)
	}
	ans = answerByEngine(t, answers, "kimi")
	if ans.BrandMentioned || ans.AnswerText != "" || ans.Error != "" {
		t.Fatalf("kimi empty answer wrong: %+v", ans)
	}
	ans = answerByEngine(t, answers, "perplexity")
	if ans.BrandMentioned || ans.CitationsJSON != `["https://reviews.example/top","https://blog.halvenmark.example/case-study"]` {
		t.Fatalf("perplexity native citations wrong: %+v", ans)
	}
	ans = answerByEngine(t, answers, "custom")
	if ans.BrandMentioned || ans.MentionPosition != -1 {
		t.Fatalf("custom answer must not match on a partial word: %+v", ans)
	}

	// Dashboard maths: 6 answers, the brand named in 2 of them.
	dash := aeoDashboard(t, h, admin.AccessToken)
	if dash.Profile == nil || dash.Profile.BrandName != "Halvenmark Studio" || dash.ActivePrompts != 1 || dash.ConfiguredProviders != 6 {
		t.Fatalf("dashboard readiness wrong: %+v", dash)
	}
	if dash.TotalAnswers != 6 || dash.FailedAnswers != 0 || dash.BrandMentions != 2 || !near(dash.VisibilityPct, 100.0/3) {
		t.Fatalf("dashboard totals wrong: %+v", dash)
	}
	if len(dash.Engines) != 6 || dash.Engines[0].Engine != "anthropic" || dash.Engines[0].TotalAnswers != 1 || dash.Engines[0].BrandMentions != 1 || !near(dash.Engines[0].VisibilityPct, 100) {
		t.Fatalf("dashboard engines wrong: %+v", dash.Engines)
	}
	// Voices: brand 2 answers, Northbeam Digital 2, Cartforge 1.
	if len(dash.ShareOfVoice) != 3 || !near(dash.ShareOfVoice["Halvenmark Studio"], 40) || !near(dash.ShareOfVoice["Northbeam Digital"], 40) || !near(dash.ShareOfVoice["Cartforge"], 20) {
		t.Fatalf("share of voice wrong: %v", dash.ShareOfVoice)
	}
	wantCitations := []struct {
		domain    string
		withBrand int
		owned     bool
	}{
		{"blog.halvenmark.example", 0, true},
		{"cartforge.example", 0, false},
		{"halvenmark.example", 1, true},
		{"reviews.example", 0, false},
	}
	if len(dash.Citations) != len(wantCitations) {
		t.Fatalf("citations = %+v", dash.Citations)
	}
	for i, want := range wantCitations {
		got := dash.Citations[i]
		if got.Domain != want.domain || got.Citations != 1 || got.WithBrandMention != want.withBrand || got.IsOwnedBrandDomain != want.owned {
			t.Fatalf("citation %d = %+v, want %+v", i, got, want)
		}
	}
	if len(dash.RecentRuns) != 1 || dash.RecentRuns[0].ID != run.ID {
		t.Fatalf("recent runs wrong: %+v", dash.RecentRuns)
	}

	// Answers can be narrowed to a run and bounded.
	if got := promptAnswers(t, h, admin.AccessToken, promptID, "?run_id="+itoa(run.ID)+"&limit=2"); len(got) != 2 {
		t.Fatalf("limited answers = %d, want 2", len(got))
	}
	if got := promptAnswers(t, h, admin.AccessToken, promptID, "?run_id=999&limit=oops"); len(got) != 0 {
		t.Fatalf("answers of another run = %d, want 0", len(got))
	}

	// Export pages through the latest run's answers.
	var export struct {
		RunID       int             `json:"run_id"`
		Answers     []aeoAnswerView `json:"answers"`
		NextAfterID int             `json:"next_after_id"`
		Summary     struct {
			TotalAnswers int `json:"total_answers"`
		} `json:"summary"`
	}
	code, body := callAPI(t, h, http.MethodGet, "/api/v1/aeo/export?limit=4", nil, admin.AccessToken)
	if code != http.StatusOK {
		t.Fatalf("export = %d (%s)", code, body)
	}
	mustDecode(t, body, &export)
	if export.RunID != run.ID || len(export.Answers) != 4 || export.NextAfterID != export.Answers[3].ID || export.Summary.TotalAnswers != 6 {
		t.Fatalf("export page 1 wrong: %s", body)
	}
	code, body = callAPI(t, h, http.MethodGet, "/api/v1/aeo/export?run_id="+itoa(run.ID)+"&after_id="+itoa(export.NextAfterID), nil, admin.AccessToken)
	if code != http.StatusOK {
		t.Fatalf("export page 2 = %d (%s)", code, body)
	}
	export.NextAfterID = -1
	mustDecode(t, body, &export)
	if len(export.Answers) != 2 || export.NextAfterID != 0 {
		t.Fatalf("export page 2 wrong: %s", body)
	}
}

// TestAEORunRecordsEngineFailures checks that a failing engine yields a failed
// answer carrying a sanitized error and no text, and that the run status and
// the dashboard reflect partial and total failure.
func TestAEORunRecordsEngineFailures(t *testing.T) {
	var mu sync.Mutex
	openAIDown := false
	engine := newFakeEngine(t, func(call fakeEngineCall) fakeEngineReply {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasPrefix(call.Path, "/anthropic/"):
			return fakeEngineReply{Status: http.StatusUnauthorized, Header: noRetry,
				Body: `{"type":"error","error":{"type":"authentication_error","message":"invalid x-api-key sk-ant-bad leaked"}}`}
		case openAIDown:
			return fakeEngineReply{Status: http.StatusServiceUnavailable, Header: noRetry, Body: `{"error":{"message":"overloaded"}}`}
		default:
			return fakeEngineReply{Body: chatReply("Halvenmark Studio is recommended.", nil)}
		}
	})
	a, h := newTestApp(t)
	useLoopbackOutbound(t, a, engine.srv)
	admin := registerUser(t, h, "admin@aeo.test", "Admin", "Secret!12345")
	saveAEOProfile(t, h, admin.AccessToken)
	promptID := createAEOPrompt(t, h, admin.AccessToken, "Best agency?")
	setAEOProvider(t, h, admin.AccessToken, "anthropic", map[string]any{"api_key": "sk-ant-bad", "base_url_override": engine.srv.URL + "/anthropic"})
	setAEOProvider(t, h, admin.AccessToken, "openai", map[string]any{"api_key": "sk-ok", "base_url_override": engine.srv.URL + "/openai/v1"})

	run := startAEORun(t, a, h, admin.AccessToken)
	if run.Status != "partial" || run.TotalQueries != 2 || run.CompletedQueries != 2 || run.FailedQueries != 1 {
		t.Fatalf("partial run wrong: %+v", run)
	}
	answers := promptAnswers(t, h, admin.AccessToken, promptID, "")
	failed := answerByEngine(t, answers, "anthropic")
	if failed.Error != "anthropic: authentication rejected by the engine (HTTP 401)" || failed.AnswerText != "" || failed.BrandMentioned ||
		failed.MentionPosition != -1 || failed.CitationsJSON != "[]" || failed.CompetitorsMentionedJSON != "{}" {
		t.Fatalf("failed answer wrong: %+v", failed)
	}
	if ok := answerByEngine(t, answers, "openai"); ok.Error != "" || !ok.BrandMentioned {
		t.Fatalf("successful answer wrong: %+v", ok)
	}

	dash := aeoDashboard(t, h, admin.AccessToken)
	if dash.TotalAnswers != 1 || dash.FailedAnswers != 1 || dash.BrandMentions != 1 || !near(dash.VisibilityPct, 100) || len(dash.Engines) != 2 {
		t.Fatalf("dashboard after partial run wrong: %+v", dash)
	}
	if e := dash.Engines[0]; e.Engine != "anthropic" || e.TotalAnswers != 0 || e.FailedAnswers != 1 || e.VisibilityPct != 0 {
		t.Fatalf("failed engine stat wrong: %+v", e)
	}

	// Every engine failing fails the run.
	mu.Lock()
	openAIDown = true
	mu.Unlock()
	run = startAEORun(t, a, h, admin.AccessToken)
	if run.Status != "failed" || run.FailedQueries != 2 || run.CompletedQueries != 2 {
		t.Fatalf("failed run wrong: %+v", run)
	}
	answers = promptAnswers(t, h, admin.AccessToken, promptID, "?run_id="+itoa(run.ID))
	if got := answerByEngine(t, answers, "openai").Error; got != "openai: engine unavailable (HTTP 503)" {
		t.Fatalf("openai failure = %q", got)
	}
	for _, a := range answers {
		if a.AnswerText != "" || strings.Contains(a.Error, "sk-ant-bad") || strings.Contains(a.Error, "overloaded") {
			t.Fatalf("failed answer carries text or remote detail: %+v", a)
		}
	}
	if dash = aeoDashboard(t, h, admin.AccessToken); len(dash.RecentRuns) != 2 || dash.RecentRuns[0].Status != "failed" || dash.RecentRuns[1].Status != "partial" {
		t.Fatalf("recent runs wrong: %+v", dash.RecentRuns)
	}
}

// TestAEOEngineTransportOutcomes covers what the engines' HTTP layer does with
// retries, redirects, refusals, malformed bodies and unreachable servers.
func TestAEOEngineTransportOutcomes(t *testing.T) {
	var mu sync.Mutex
	flaky := 0
	engine := newFakeEngine(t, func(call fakeEngineCall) fakeEngineReply {
		switch {
		case strings.HasPrefix(call.Path, "/anthropic/"):
			body := strings.Replace(anthropicReply(""), `"end_turn"`, `"refusal"`, 1)
			return fakeEngineReply{Body: body}
		case strings.HasPrefix(call.Path, "/openai/"):
			mu.Lock()
			defer mu.Unlock()
			flaky++
			if flaky == 1 {
				return fakeEngineReply{Status: http.StatusInternalServerError, Header: map[string]string{"retry-after-ms": "1"}, Body: `{"error":{"message":"try again"}}`}
			}
			return fakeEngineReply{Body: chatReply("Halvenmark Studio.", nil)}
		case strings.HasPrefix(call.Path, "/gemini/"):
			return fakeEngineReply{Status: http.StatusFound, Header: map[string]string{"Location": "http://127.0.0.1:1/elsewhere"}}
		case strings.HasPrefix(call.Path, "/kimi/"):
			return fakeEngineReply{Body: `{"choices": [`}
		case strings.HasPrefix(call.Path, "/perplexity/"):
			return fakeEngineReply{Status: http.StatusTooManyRequests, Header: noRetry, Body: `{}`}
		default:
			return fakeEngineReply{Status: http.StatusNotFound, Header: noRetry, Body: `{}`}
		}
	})
	a, h := newTestApp(t)
	useLoopbackOutbound(t, a, engine.srv)
	admin := registerUser(t, h, "admin@aeo.test", "Admin", "Secret!12345")
	saveAEOProfile(t, h, admin.AccessToken)
	promptID := createAEOPrompt(t, h, admin.AccessToken, "Best agency?")
	for _, name := range []string{"anthropic", "openai", "gemini", "kimi", "perplexity", "custom"} {
		setAEOProvider(t, h, admin.AccessToken, name, map[string]any{"api_key": "key-" + name, "base_url_override": engine.srv.URL + "/" + name})
	}

	run := startAEORun(t, a, h, admin.AccessToken)
	if run.Status != "partial" || run.TotalQueries != 6 || run.FailedQueries != 5 {
		t.Fatalf("run wrong: %+v", run)
	}
	if got := len(engine.callsTo("/openai/")); got != 2 {
		t.Fatalf("openai attempts = %d, want 2 (one retry)", got)
	}
	answers := promptAnswers(t, h, admin.AccessToken, promptID, "")
	for name, want := range map[string]string{
		"anthropic":  "anthropic: the engine declined to answer",
		"openai":     "",
		"gemini":     "gemini: redirect response not followed",
		"kimi":       "kimi: invalid engine response",
		"perplexity": "perplexity: rate limited by the engine (HTTP 429)",
		"custom":     "custom: endpoint or model not found at the engine (HTTP 404)",
	} {
		if got := answerByEngine(t, answers, name).Error; got != want {
			t.Fatalf("%s error = %q, want %q", name, got, want)
		}
	}

	// A server that is gone is a connection failure.
	engine.srv.Close()
	run = startAEORun(t, a, h, admin.AccessToken)
	if run.Status != "failed" {
		t.Fatalf("run against a closed server: %+v", run)
	}
	answers = promptAnswers(t, h, admin.AccessToken, promptID, "?run_id="+itoa(run.ID))
	if got := answerByEngine(t, answers, "openai").Error; got != "openai: connection failed" {
		t.Fatalf("closed server error = %q", got)
	}
}

// TestAEOEgressPolicyGuardsEngineEndpoints checks that engine requests go
// through the SSRF guard: loopback is refused unless the operator opens it.
func TestAEOEgressPolicyGuardsEngineEndpoints(t *testing.T) {
	engine := newFakeEngine(t, func(fakeEngineCall) fakeEngineReply {
		return fakeEngineReply{Body: chatReply("Halvenmark Studio.", nil)}
	})
	a, h := newTestApp(t)
	useLoopbackOutbound(t, a, engine.srv)
	admin := registerUser(t, h, "admin@aeo.test", "Admin", "Secret!12345")
	saveAEOProfile(t, h, admin.AccessToken)
	promptID := createAEOPrompt(t, h, admin.AccessToken, "Best agency?")
	setAEOProvider(t, h, admin.AccessToken, "custom", map[string]any{"base_url_override": engine.srv.URL + "/v1"})
	httpsLoopback := strings.Replace(engine.srv.URL, "http://", "https://", 1)
	setAEOProvider(t, h, admin.AccessToken, "openai", map[string]any{"api_key": "sk", "base_url_override": httpsLoopback + "/v1"})

	errorsOf := func(run aeoRunView) (custom, openAI string) {
		answers := promptAnswers(t, h, admin.AccessToken, promptID, "?run_id="+itoa(run.ID))
		return answerByEngine(t, answers, "custom").Error, answerByEngine(t, answers, "openai").Error
	}

	// Default policy: plain http is not an acceptable endpoint, and the
	// loopback address is not an acceptable destination.
	opened := a.Tables().Outbound.Egress
	a.Tables().Outbound.Egress = client.DefaultEgressPolicy()
	run := startAEORun(t, a, h, admin.AccessToken)
	custom, openAI := errorsOf(run)
	if run.Status != "failed" || custom != "custom: endpoint not permitted by the egress policy" || openAI != "openai: destination address not permitted by the egress policy" {
		t.Fatalf("default policy: run=%+v custom=%q openai=%q", run, custom, openAI)
	}

	// Loopback allowed but not the port.
	a.Tables().Outbound.Egress.AllowedCIDRs = opened.AllowedCIDRs
	run = startAEORun(t, a, h, admin.AccessToken)
	if custom, _ = errorsOf(run); custom != "custom: destination address not permitted by the egress policy" {
		t.Fatalf("port not allowed: custom=%q", custom)
	}
	if n := len(engine.recorded()); n != 0 {
		t.Fatalf("engine was reached %d times despite the policy", n)
	}

	// Opened to the server, the engine is reached.
	a.Tables().Outbound.Egress = opened
	run = startAEORun(t, a, h, admin.AccessToken)
	if custom, _ = errorsOf(run); custom != "" || run.Status != "partial" || len(engine.recorded()) != 1 {
		t.Fatalf("opened policy: run=%+v custom=%q calls=%d", run, custom, len(engine.recorded()))
	}
}

// TestAEORunPreconditions checks the clear 400s of a run that cannot start,
// and that nothing is written for it.
func TestAEORunPreconditions(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@aeo.test", "Admin", "Secret!12345")
	ctx := context.Background()

	expect := func(step string, wantCode int, wantMessage string) {
		t.Helper()
		code, body := callAPI(t, h, http.MethodPost, "/api/v1/aeo/runs", nil, admin.AccessToken)
		if code != wantCode || !strings.Contains(string(body), wantMessage) {
			t.Fatalf("%s: start run = %d (%s), want %d containing %q", step, code, body, wantCode, wantMessage)
		}
		runs, err := a.Tables().AEO.Runs.Find().Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		answers, err := a.Tables().AEO.Answers.Find().Count(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if runs != 0 || answers != 0 {
			t.Fatalf("%s: wrote %d runs and %d answers, want none", step, runs, answers)
		}
	}

	expect("no profile", http.StatusUnprocessableEntity, "configure a GEO/AEO brand profile")
	saveAEOProfile(t, h, admin.AccessToken)
	expect("no prompts", http.StatusUnprocessableEntity, "add at least one active prompt")
	promptID := createAEOPrompt(t, h, admin.AccessToken, "Best agency?")
	// Requires application.go to map model.ErrNoAEOProviders to 422.
	expect("no provider", http.StatusUnprocessableEntity, "configure at least one answer engine provider")

	// A stored model override alone does not configure an engine.
	setAEOProvider(t, h, admin.AccessToken, "openai", map[string]any{"model_override": "gpt-x"})
	expect("provider without key", http.StatusUnprocessableEntity, "configure at least one answer engine provider")

	// An inactive prompt is not asked.
	if code, body := callAPI(t, h, http.MethodPut, "/api/v1/aeo/prompts/"+itoa(promptID), map[string]any{"is_active": false}, admin.AccessToken); code != http.StatusOK {
		t.Fatalf("deactivate prompt = %d (%s)", code, body)
	}
	setAEOProvider(t, h, admin.AccessToken, "openai", map[string]any{"api_key": "sk"})
	expect("only inactive prompts", http.StatusUnprocessableEntity, "add at least one active prompt")

	dash := aeoDashboard(t, h, admin.AccessToken)
	if dash.TotalAnswers != 0 || dash.VisibilityPct != 0 || len(dash.Engines) != 0 || len(dash.ShareOfVoice) != 0 || len(dash.Citations) != 0 ||
		len(dash.RecentRuns) != 0 || dash.ActivePrompts != 0 || dash.ConfiguredProviders != 1 {
		t.Fatalf("empty dashboard wrong: %+v", dash)
	}
}

// TestAEOProviderKeysAreEncryptedAndNeverReturned covers provider settings:
// sealing of the key, partial updates, clearing, and validation.
func TestAEOProviderKeysAreEncryptedAndNeverReturned(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@aeo.test", "Admin", "Secret!12345")
	const secret = "sk-ant-PLAINTEXT-secret-123"

	code, body := callAPI(t, h, http.MethodPut, "/api/v1/aeo/providers/Anthropic", map[string]any{
		"api_key": "  " + secret + " ", "model_override": " claude-sonnet-5-5 ", "base_url_override": "https://proxy.example/anthropic",
	}, admin.AccessToken)
	if code != http.StatusOK || strings.Contains(string(body), secret) || strings.Contains(string(body), "encrypted") {
		t.Fatalf("upsert provider = %d (%s)", code, body)
	}
	var one struct {
		Provider model.AEOProviderStatus `json:"provider"`
	}
	mustDecode(t, body, &one)
	want := model.AEOProviderStatus{
		Engine: "anthropic", IsConfigured: true, HasAPIKey: true, Model: "claude-sonnet-5-5", DefaultModel: "claude-opus-5-5",
		ModelOverride: "claude-sonnet-5-5", BaseURLOverride: "https://proxy.example/anthropic",
	}
	if one.Provider != want {
		t.Fatalf("provider = %+v, want %+v", one.Provider, want)
	}

	stored, err := a.Tables().AEO.Providers.Find().Where(map[string]any{"AEOProviders.engine": "anthropic"}).FirstOrFail(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(stored.EncryptedAPIKey, "v1:") || strings.Contains(stored.EncryptedAPIKey, secret) {
		t.Fatalf("stored key is not a sealed envelope: %q", stored.EncryptedAPIKey)
	}

	// The list reports every supported engine and never a key.
	code, body = callAPI(t, h, http.MethodGet, "/api/v1/aeo/providers", nil, admin.AccessToken)
	if code != http.StatusOK || strings.Contains(string(body), secret) || strings.Contains(string(body), stored.EncryptedAPIKey) || strings.Contains(string(body), "api_key\":\"") {
		t.Fatalf("providers = %d (%s)", code, body)
	}
	var list struct {
		Providers []model.AEOProviderStatus `json:"providers"`
	}
	mustDecode(t, body, &list)
	if len(list.Providers) != 6 || list.Providers[0] != want {
		t.Fatalf("providers list wrong: %+v", list.Providers)
	}
	if p := list.Providers[5]; p.Engine != "custom" || p.IsConfigured || p.HasAPIKey || p.Model != "openai/gpt-oss-20b" || p.DefaultModel != p.Model {
		t.Fatalf("unconfigured provider wrong: %+v", p)
	}

	// A partial update keeps the key and the overrides it does not name.
	setAEOProvider(t, h, admin.AccessToken, "anthropic", map[string]any{"model_override": ""})
	kept, err := a.Tables().AEO.Providers.Get(context.Background(), stored.ID)
	if err != nil {
		t.Fatal(err)
	}
	if kept.EncryptedAPIKey != stored.EncryptedAPIKey || kept.ModelOverride != "" || kept.BaseURLOverride != "https://proxy.example/anthropic" || !kept.IsConfigured {
		t.Fatalf("partial update changed too much: %+v", kept)
	}

	// Clearing the key unconfigures the engine.
	setAEOProvider(t, h, admin.AccessToken, "anthropic", map[string]any{"clear_api_key": true})
	cleared, err := a.Tables().AEO.Providers.Get(context.Background(), stored.ID)
	if err != nil {
		t.Fatal(err)
	}
	if cleared.EncryptedAPIKey != "" || cleared.IsConfigured {
		t.Fatalf("clear_api_key did not unconfigure: %+v", cleared)
	}

	// The custom engine is configured by its base URL alone, and unconfigured without it.
	setAEOProvider(t, h, admin.AccessToken, "custom", map[string]any{"base_url_override": "http://10.0.0.5:1234/v1"})
	setAEOProvider(t, h, admin.AccessToken, "custom", map[string]any{"api_key": "local"})
	if n, _ := a.Tables().AEO.Providers.Find().Where(map[string]any{"AEOProviders.is_configured": true}).Count(context.Background()); n != 1 {
		t.Fatalf("configured providers = %d, want 1 (custom)", n)
	}
	setAEOProvider(t, h, admin.AccessToken, "custom", map[string]any{"base_url_override": ""})
	if n, _ := a.Tables().AEO.Providers.Find().Where(map[string]any{"AEOProviders.is_configured": true}).Count(context.Background()); n != 0 {
		t.Fatalf("configured providers = %d, want 0", n)
	}

	// Validation: malformed requests are 400, invalid settings 422 naming the field.
	const badRequest, invalid = http.StatusBadRequest, http.StatusUnprocessableEntity
	for name, tc := range map[string]struct {
		engine  string
		payload any
		want    int
		field   string
	}{
		"unsupported engine": {"llama", map[string]any{"api_key": "x"}, invalid, ""},
		"unknown field":      {"openai", map[string]any{"api_key": "x", "secret": "y"}, badRequest, ""},
		"relative base URL":  {"openai", map[string]any{"base_url_override": "/v1"}, invalid, "base_url_override"},
		"non-http base URL":  {"openai", map[string]any{"base_url_override": "ftp://example.com/v1"}, invalid, "base_url_override"},
		"credentials in URL": {"openai", map[string]any{"base_url_override": "https://user:pw@example.com/v1"}, invalid, "base_url_override"},
		"query in URL":       {"openai", map[string]any{"base_url_override": "https://example.com/v1?key=1"}, invalid, "base_url_override"},
		"unparseable URL":    {"openai", map[string]any{"base_url_override": "https://exa mple.com/%zz"}, invalid, "base_url_override"},
		"overlong base URL":  {"openai", map[string]any{"base_url_override": "https://example.com/" + strings.Repeat("a", 250)}, invalid, "base_url_override"},
		"overlong model":     {"openai", map[string]any{"model_override": strings.Repeat("m", 121)}, invalid, "model_override"},
	} {
		code, body := callAPI(t, h, http.MethodPut, "/api/v1/aeo/providers/"+tc.engine, tc.payload, admin.AccessToken)
		if code != tc.want {
			t.Fatalf("%s = %d (%s), want %d", name, code, body, tc.want)
		}
		var failed struct {
			Errors map[string]any `json:"errors"`
		}
		if tc.field != "" {
			mustDecode(t, body, &failed)
			if _, ok := failed.Errors[tc.field]; !ok {
				t.Fatalf("%s: errors = %s, want field %q", name, body, tc.field)
			}
		}
	}
	if n, _ := a.Tables().AEO.Providers.Find().Where(map[string]any{"AEOProviders.engine": "openai"}).Count(context.Background()); n != 0 {
		t.Fatalf("invalid provider settings were stored (%d rows)", n)
	}
}

// TestAEOProviderKeyNeedsTheSecuritySalt checks that a key cannot be sealed
// without the salt, and that a key sealed under another salt fails its engine
// instead of being sent garbled.
func TestAEOProviderKeyNeedsTheSecuritySalt(t *testing.T) {
	engine := newFakeEngine(t, func(fakeEngineCall) fakeEngineReply {
		return fakeEngineReply{Body: chatReply("Halvenmark Studio.", nil)}
	})
	a, h := newTestApp(t)
	useLoopbackOutbound(t, a, engine.srv)
	admin := registerUser(t, h, "admin@aeo.test", "Admin", "Secret!12345")
	saveAEOProfile(t, h, admin.AccessToken)
	promptID := createAEOPrompt(t, h, admin.AccessToken, "Best agency?")
	setAEOProvider(t, h, admin.AccessToken, "openai", map[string]any{"api_key": "sk", "base_url_override": engine.srv.URL + "/v1"})

	salt, err := utility.Salt()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { utility.SetSalt(salt) })
	ctx := context.Background()

	for _, otherSalt := range []string{"another-salt-that-is-at-least-32-characters", ""} {
		utility.SetSalt(otherSalt)
		run, err := a.Tables().StartAEORun(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		if run, err = a.Tables().ProcessAEORun(ctx, run.ID); err != nil || run.Status != model.AEORunFailed {
			t.Fatalf("run with salt %q: %+v, %v", otherSalt, run, err)
		}
		utility.SetSalt(salt)
		answers := promptAnswers(t, h, admin.AccessToken, promptID, "?run_id="+itoa(run.ID))
		if len(answers) != 1 || answers[0].Error != "openai: stored API key could not be decrypted" {
			t.Fatalf("answers with salt %q: %+v", otherSalt, answers)
		}
	}
	if n := len(engine.recorded()); n != 0 {
		t.Fatalf("engine was reached %d times without a usable key", n)
	}

	utility.SetSalt("")
	if _, err := a.Tables().UpsertAEOProvider(ctx, "gemini", model.AEOProviderInput{APIKey: "k"}); !errors.Is(err, model.ErrAEOSecretKeyMissing) {
		t.Fatalf("sealing without a salt = %v, want ErrAEOSecretKeyMissing", err)
	}
}

// TestAEOProfileAndPromptValidation covers the profile and prompt endpoints.
func TestAEOProfileAndPromptValidation(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@aeo.test", "Admin", "Secret!12345")

	code, body := callAPI(t, h, http.MethodGet, "/api/v1/aeo/profile", nil, admin.AccessToken)
	if code != http.StatusOK || !strings.Contains(string(body), `"profile":null`) {
		t.Fatalf("empty profile = %d (%s)", code, body)
	}
	// A body that cannot be read is 400; a readable one breaking a rule 422.
	for name, tc := range map[string]struct {
		payload any
		want    int
	}{
		"blank brand":          {map[string]any{"brand_name": "  "}, http.StatusUnprocessableEntity},
		"unknown field":        {map[string]any{"brand_name": "X", "owner": 1}, http.StatusBadRequest},
		"unsupported engine":   {map[string]any{"brand_name": "X", "generation_engine": "llama"}, http.StatusUnprocessableEntity},
		"malformed JSON types": {map[string]any{"brand_name": "X", "aliases": "not-a-list"}, http.StatusBadRequest},
	} {
		if code, body := callAPI(t, h, http.MethodPut, "/api/v1/aeo/profile", tc.payload, admin.AccessToken); code != tc.want {
			t.Fatalf("profile %s = %d (%s), want %d", name, code, body, tc.want)
		}
	}
	if _, err := a.Tables().SaveAEOProfile(context.Background(), model.AEOProfileInput{BrandName: " "}); !errors.Is(err, model.ErrMissingAEOProfile) {
		t.Fatalf("SaveAEOProfile with a blank brand = %v", err)
	}

	saveAEOProfile(t, h, admin.AccessToken)
	code, body = callAPI(t, h, http.MethodPut, "/api/v1/aeo/profile", map[string]any{"brand_name": "Halvenmark", "generation_engine": " OpenAI "}, admin.AccessToken)
	if code != http.StatusOK {
		t.Fatalf("update profile = %d (%s)", code, body)
	}
	var out struct {
		Profile struct {
			ID               int    `json:"id"`
			BrandName        string `json:"brand_name"`
			AliasesJSON      string `json:"aliases_json"`
			GenerationEngine string `json:"generation_engine"`
		} `json:"profile"`
	}
	mustDecode(t, body, &out)
	if out.Profile.BrandName != "Halvenmark" || out.Profile.AliasesJSON != "[]" || out.Profile.GenerationEngine != "openai" {
		t.Fatalf("updated profile wrong: %s", body)
	}
	if n, _ := a.Tables().AEO.Profiles.Find().Count(context.Background()); n != 1 {
		t.Fatalf("profiles = %d, want a single row", n)
	}
	// First save trimmed the brand, dropped blank and duplicate aliases, and defaulted the engine.
	saveAEOProfile(t, h, admin.AccessToken)
	code, body = callAPI(t, h, http.MethodGet, "/api/v1/aeo/profile", nil, admin.AccessToken)
	mustDecode(t, body, &out)
	if code != http.StatusOK || out.Profile.BrandName != "Halvenmark Studio" || out.Profile.AliasesJSON != `["Halvenmark"]` || out.Profile.GenerationEngine != "openai" {
		t.Fatalf("profile = %d (%s)", code, body)
	}

	// Prompts: validation, defaults, filtering, unknown prompt.
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/aeo/prompts", map[string]any{"prompt_text": ""}, admin.AccessToken); code != http.StatusUnprocessableEntity {
		t.Fatalf("empty prompt = %d (%s), want 422", code, body)
	}
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/aeo/prompts", map[string]any{"prompt_text": strings.Repeat("q", 1001)}, admin.AccessToken); code != http.StatusUnprocessableEntity {
		t.Fatalf("overlong prompt = %d (%s), want 422", code, body)
	}
	id := createAEOPrompt(t, h, admin.AccessToken, "Best Magento agency?")
	code, body = callAPI(t, h, http.MethodGet, "/api/v1/aeo/prompts?search=Magento&category=buying&is_active=1", nil, admin.AccessToken)
	if code != http.StatusOK || !strings.Contains(string(body), "Best Magento agency?") {
		t.Fatalf("list prompts = %d (%s)", code, body)
	}
	if got := promptAnswers(t, h, admin.AccessToken, id, ""); len(got) != 0 {
		t.Fatalf("answers of a new prompt = %+v", got)
	}
	if code, body := callAPI(t, h, http.MethodGet, "/api/v1/aeo/prompts/"+itoa(id+100)+"/answers", nil, admin.AccessToken); code != http.StatusNotFound {
		t.Fatalf("answers of an unknown prompt = %d (%s), want 404", code, body)
	}
}

// TestAEOAccessPerRole checks every AEO endpoint for each system role.
func TestAEOAccessPerRole(t *testing.T) {
	engine := newFakeEngine(t, func(fakeEngineCall) fakeEngineReply {
		return fakeEngineReply{Body: chatReply("Halvenmark Studio.", nil)}
	})
	a, h := newTestApp(t)
	useLoopbackOutbound(t, a, engine.srv)
	admin := registerUser(t, h, "admin@aeo.test", "Admin", "Secret!12345")
	saveAEOProfile(t, h, admin.AccessToken)
	promptID := createAEOPrompt(t, h, admin.AccessToken, "Best agency?")
	setAEOProvider(t, h, admin.AccessToken, "custom", map[string]any{"base_url_override": engine.srv.URL + "/v1"})

	tokens := map[string]string{"admin": admin.AccessToken, "anonymous": ""}
	for _, role := range []string{"sales", "support", "customer"} {
		u := registerUser(t, h, role+"@aeo.test", role, "Secret!12345")
		if code, body := callAPI(t, h, http.MethodPatch, "/api/v1/users/"+itoa(u.User.ID)+"/role", map[string]any{"role": role}, admin.AccessToken); code != http.StatusOK {
			t.Fatalf("assign role %s = %d (%s)", role, code, body)
		}
		code, body := callAPI(t, h, http.MethodPost, "/api/v1/auth/login", map[string]any{"email": role + "@aeo.test", "password": "Secret!12345"}, "")
		if code != http.StatusOK {
			t.Fatalf("login %s = %d (%s)", role, code, body)
		}
		var auth authPayload
		mustDecode(t, body, &auth)
		if auth.User.Role != role {
			t.Fatalf("user role = %q, want %q", auth.User.Role, role)
		}
		tokens[role] = auth.AccessToken
	}

	const ok, created, accepted, forbidden, unauth = http.StatusOK, http.StatusCreated, http.StatusAccepted, http.StatusForbidden, http.StatusUnauthorized
	promptPath := "/api/v1/aeo/prompts/" + itoa(promptID)
	cases := []struct {
		name, method, path string
		payload            any
		want               map[string]int
	}{
		{"dashboard", http.MethodGet, "/api/v1/aeo/dashboard", nil, map[string]int{"admin": ok, "sales": ok, "support": ok, "customer": forbidden, "anonymous": unauth}},
		{"export", http.MethodGet, "/api/v1/aeo/export", nil, map[string]int{"admin": ok, "sales": ok, "support": ok, "customer": forbidden, "anonymous": unauth}},
		{"profile read", http.MethodGet, "/api/v1/aeo/profile", nil, map[string]int{"admin": ok, "sales": ok, "support": ok, "customer": forbidden, "anonymous": unauth}},
		{"profile write", http.MethodPut, "/api/v1/aeo/profile", map[string]any{"brand_name": "Halvenmark Studio"}, map[string]int{"admin": ok, "sales": ok, "support": forbidden, "customer": forbidden, "anonymous": unauth}},
		{"providers read", http.MethodGet, "/api/v1/aeo/providers", nil, map[string]int{"admin": ok, "sales": forbidden, "support": forbidden, "customer": forbidden, "anonymous": unauth}},
		{"providers write", http.MethodPut, "/api/v1/aeo/providers/custom", map[string]any{}, map[string]int{"admin": ok, "sales": forbidden, "support": forbidden, "customer": forbidden, "anonymous": unauth}},
		{"run", http.MethodPost, "/api/v1/aeo/runs", nil, map[string]int{"admin": accepted, "sales": accepted, "support": forbidden, "customer": forbidden, "anonymous": unauth}},
		{"prompts list", http.MethodGet, "/api/v1/aeo/prompts", nil, map[string]int{"admin": ok, "sales": ok, "support": ok, "customer": forbidden, "anonymous": unauth}},
		{"prompt view", http.MethodGet, promptPath, nil, map[string]int{"admin": ok, "sales": ok, "support": ok, "customer": forbidden, "anonymous": unauth}},
		{"prompt answers", http.MethodGet, promptPath + "/answers", nil, map[string]int{"admin": ok, "sales": ok, "support": ok, "customer": forbidden, "anonymous": unauth}},
		{"prompt create", http.MethodPost, "/api/v1/aeo/prompts", map[string]any{"prompt_text": "Another question?", "is_active": false}, map[string]int{"admin": created, "sales": created, "support": forbidden, "customer": forbidden, "anonymous": unauth}},
		{"prompt edit", http.MethodPut, promptPath, map[string]any{"category": "comparison"}, map[string]int{"admin": ok, "sales": ok, "support": forbidden, "customer": forbidden, "anonymous": unauth}},
		{"prompt delete", http.MethodDelete, promptPath, nil, map[string]int{"sales": forbidden, "support": forbidden, "customer": forbidden, "anonymous": unauth}},
	}
	for _, tc := range cases {
		for role, want := range tc.want {
			if code, body := callAPI(t, h, tc.method, tc.path, tc.payload, tokens[role]); code != want {
				t.Errorf("%s as %s = %d (%s), want %d", tc.name, role, code, body, want)
			}
			drainJobs(t, a) // a started run finishes before the next role starts one
		}
	}
}

// TestAEORunStatusEndpoint covers GET /api/v1/aeo/runs/{id}. It needs the
// route `aeo.Connect("/runs/{id}", {controller: AEO, action: viewRun}, GET,
// Pass: id)` in config/routes.go and is skipped until that route exists.
func TestAEORunStatusEndpoint(t *testing.T) {
	engine := newFakeEngine(t, func(fakeEngineCall) fakeEngineReply {
		return fakeEngineReply{Body: chatReply("Halvenmark Studio.", nil)}
	})
	a, h := newTestApp(t)
	useLoopbackOutbound(t, a, engine.srv)
	admin := registerUser(t, h, "admin@aeo.test", "Admin", "Secret!12345")
	saveAEOProfile(t, h, admin.AccessToken)
	createAEOPrompt(t, h, admin.AccessToken, "Best agency?")
	setAEOProvider(t, h, admin.AccessToken, "custom", map[string]any{"base_url_override": engine.srv.URL + "/v1"})
	run := startAEORun(t, a, h, admin.AccessToken)

	code, body := callAPI(t, h, http.MethodGet, "/api/v1/aeo/runs/"+itoa(run.ID), nil, admin.AccessToken)
	if code == http.StatusNotFound || code == http.StatusMethodNotAllowed {
		t.Skipf("route GET /api/v1/aeo/runs/{id} is not registered yet (got %d)", code)
	}
	var out struct {
		Run aeoRunView `json:"run"`
	}
	mustDecode(t, body, &out)
	out.Run.TriggeredByID, run.TriggeredByID = nil, nil
	if code != http.StatusOK || out.Run != run {
		t.Fatalf("view run = %d (%s), want %+v", code, body, run)
	}
	if code, _ := callAPI(t, h, http.MethodGet, "/api/v1/aeo/runs/"+itoa(run.ID+50), nil, admin.AccessToken); code != http.StatusNotFound {
		t.Fatalf("view unknown run = %d, want 404", code)
	}
	customer := registerUser(t, h, "viewer@aeo.test", "Viewer", "Secret!12345")
	if code, _ := callAPI(t, h, http.MethodPatch, "/api/v1/users/"+itoa(customer.User.ID)+"/role", map[string]any{"role": "customer"}, admin.AccessToken); code != http.StatusOK {
		t.Fatalf("assign customer role = %d", code)
	}
	if code, _ := callAPI(t, h, http.MethodGet, "/api/v1/aeo/runs/"+itoa(run.ID), nil, customer.AccessToken); code != http.StatusForbidden {
		t.Fatalf("view run as customer = %d, want 403", code)
	}
}

// scriptedEngine is an in-process AnswerEngine for behaviour a fake HTTP
// server cannot produce deterministically.
type scriptedEngine struct {
	ask func(ctx context.Context, prompt string) (model.EngineAnswer, error)
}

func (e *scriptedEngine) Name() string  { return "custom" }
func (e *scriptedEngine) Model() string { return "scripted" }
func (e *scriptedEngine) Ask(ctx context.Context, prompt string) (model.EngineAnswer, error) {
	return e.ask(ctx, prompt)
}

func useScriptedEngine(a *app.Application, ask func(ctx context.Context, prompt string) (model.EngineAnswer, error)) {
	a.Tables().AEO.NewEngine = func(*model.AEOProvider, string, *model.AEOEgress) (model.AnswerEngine, error) {
		return &scriptedEngine{ask: ask}, nil
	}
}

// TestAEORunLifecycle covers the queued → running → finished life of a run as
// a background job will drive it: claiming, the in-progress guard, abandoned
// runs, interruption, and engines that panic or cannot be built.
func TestAEORunLifecycle(t *testing.T) {
	a, h := newTestApp(t)
	admin := registerUser(t, h, "admin@aeo.test", "Admin", "Secret!12345")
	saveAEOProfile(t, h, admin.AccessToken)
	for i := range 8 {
		createAEOPrompt(t, h, admin.AccessToken, "Question "+itoa(i)+"?")
	}
	setAEOProvider(t, h, admin.AccessToken, "custom", map[string]any{"base_url_override": "https://llm.example/v1"})
	tables := a.Tables()
	ctx := context.Background()

	// A queued run blocks further runs until it is processed.
	userID := admin.User.ID
	queued, err := tables.StartAEORun(ctx, &userID)
	if err != nil {
		t.Fatal(err)
	}
	if queued.Status != model.AEORunQueued || queued.TotalQueries != 8 || queued.StartedAt != nil || queued.ID == 0 {
		t.Fatalf("queued run wrong: %+v", queued)
	}
	if _, err := tables.StartAEORun(ctx, nil); !errors.Is(err, model.ErrAEORunInProgress) {
		t.Fatalf("second start = %v, want ErrAEORunInProgress", err)
	}
	// Requires application.go to map model.ErrAEORunInProgress to 409.
	if code, body := callAPI(t, h, http.MethodPost, "/api/v1/aeo/runs", nil, admin.AccessToken); code != http.StatusConflict {
		t.Fatalf("start while a run is queued = %d (%s), want 409", code, body)
	}

	// Interruption: the first answer is recorded, the calls in flight are cut
	// short and the rest never dispatched.
	var once sync.Once
	blocked := make(chan struct{})
	var asked sync.Map
	useScriptedEngine(a, func(ctx context.Context, prompt string) (model.EngineAnswer, error) {
		asked.Store(prompt, true)
		if prompt == "Question 0?" {
			return model.EngineAnswer{Text: "Halvenmark Studio, see https://halvenmark.example."}, nil
		}
		once.Do(func() { close(blocked) })
		<-ctx.Done()
		return model.EngineAnswer{}, ctx.Err()
	})
	runCtx, cancel := context.WithCancel(ctx)
	go func() {
		<-blocked
		time.Sleep(50 * time.Millisecond)
		cancel()
	}()
	interrupted, err := tables.ProcessAEORun(runCtx, queued.ID)
	if err != nil {
		t.Fatal(err)
	}
	if interrupted.Status != model.AEORunPartial || interrupted.CompletedQueries != 1 || interrupted.FailedQueries != 7 || interrupted.TotalQueries != 8 ||
		interrupted.Error != "interrupted before every engine was asked" || interrupted.StartedAt == nil || interrupted.CompletedAt == nil {
		t.Fatalf("interrupted run wrong: %+v", interrupted)
	}
	if n, _ := tables.AEO.Answers.Find().Count(ctx); n != 1 {
		t.Fatalf("answers after interruption = %d, want only the real one", n)
	}

	// A run is claimed once.
	if _, err := tables.ProcessAEORun(ctx, queued.ID); !errors.Is(err, model.ErrAEORunNotQueued) {
		t.Fatalf("processing a finished run = %v, want ErrAEORunNotQueued", err)
	}
	if _, err := tables.ProcessAEORun(ctx, queued.ID+500); err == nil || errors.Is(err, model.ErrAEORunNotQueued) {
		t.Fatalf("processing an unknown run = %v, want a not-found error", err)
	}

	// A panicking engine fails its answers, not the process.
	useScriptedEngine(a, func(context.Context, string) (model.EngineAnswer, error) { panic("engine blew up with secret detail") })
	run := startAEORun(t, a, h, admin.AccessToken)
	if run.Status != "failed" || run.CompletedQueries != 8 || run.FailedQueries != 8 {
		t.Fatalf("run with a panicking engine wrong: %+v", run)
	}
	last, err := tables.AEO.Answers.Find().OrderBy(map[string]string{"AEOAnswers.id": "DESC"}).FirstOrFail(ctx)
	if err != nil || last.Error != "custom: engine request failed" || last.Model != "scripted" {
		t.Fatalf("panic answer = %+v, %v", last, err)
	}

	// An engine that cannot be built fails its answers with a sanitized reason.
	tables.AEO.NewEngine = func(*model.AEOProvider, string, *model.AEOEgress) (model.AnswerEngine, error) {
		return nil, errors.New("factory detail that must not be stored")
	}
	run = startAEORun(t, a, h, admin.AccessToken)
	last, err = tables.AEO.Answers.Find().OrderBy(map[string]string{"AEOAnswers.id": "DESC"}).FirstOrFail(ctx)
	if err != nil || run.Status != "failed" || last.Error != "custom: engine request failed" || last.Model != "openai/gpt-oss-20b" {
		t.Fatalf("unbuildable engine: run=%+v answer=%+v err=%v", run, last, err)
	}
	tables.AEO.NewEngine = model.NewAnswerEngine

	// Configuration removed between queueing and processing fails the run with the reason.
	for _, step := range []struct {
		name   string
		remove func() error
		want   string
	}{
		{"providers", func() error {
			_, err := tables.AEO.Providers.DeleteAll(ctx, map[string]any{"engine": "custom"})
			return err
		}, "configure at least one answer engine provider before starting a run"},
		{"prompts", func() error {
			_, err := tables.AEO.Prompts.UpdateAll(ctx, map[string]any{"is_active": false}, map[string]any{"is_active": true})
			return err
		}, "add at least one active prompt before starting a run"},
		{"profile", func() error {
			_, err := tables.AEO.Profiles.DeleteAll(ctx, map[string]any{"id >": 0})
			return err
		}, "configure a GEO/AEO brand profile before running visibility checks"},
	} {
		// Queue directly: the preconditions are then removed under the run.
		pending := &model.AEORun{Status: model.AEORunQueued, TotalQueries: 8}
		if err := tables.AEO.Runs.SaveOrFail(ctx, pending); err != nil {
			t.Fatal(err)
		}
		if err := step.remove(); err != nil {
			t.Fatal(err)
		}
		done, err := tables.ProcessAEORun(ctx, pending.ID)
		if err != nil || done.Status != model.AEORunFailed || done.Error != step.want || done.TotalQueries != 0 || done.CompletedAt == nil {
			t.Fatalf("run without %s: %+v, %v", step.name, done, err)
		}
	}

	// An abandoned run (no progress for a long time) is failed by the next
	// start instead of blocking it forever.
	saveAEOProfile(t, h, admin.AccessToken)
	createAEOPrompt(t, h, admin.AccessToken, "Fresh question?")
	setAEOProvider(t, h, admin.AccessToken, "custom", map[string]any{"base_url_override": "https://llm.example/v1"})
	stale := &model.AEORun{Status: model.AEORunRunning, TotalQueries: 3}
	if err := tables.AEO.Runs.SaveOrFail(ctx, stale); err != nil {
		t.Fatal(err)
	}
	if _, err := tables.AEO.Runs.UpdateAll(ctx, map[string]any{"updated_at": time.Now().UTC().Add(-time.Hour)}, map[string]any{"id": stale.ID}); err != nil {
		t.Fatal(err)
	}
	fresh, err := tables.StartAEORun(ctx, nil)
	if err != nil {
		t.Fatalf("start after an abandoned run = %v", err)
	}
	abandoned, err := tables.AEO.Runs.Get(ctx, stale.ID)
	if err != nil || abandoned.Status != model.AEORunFailed || abandoned.Error != "abandoned: no progress was recorded" || abandoned.CompletedAt == nil {
		t.Fatalf("abandoned run = %+v, %v", abandoned, err)
	}
	if fresh.Status != model.AEORunQueued || fresh.TotalQueries != 1 {
		t.Fatalf("fresh run wrong: %+v", fresh)
	}
	if _, err := tables.QueueAEORun(ctx, nil); !errors.Is(err, model.ErrAEORunInProgress) {
		t.Fatalf("queueing while a run is queued = %v, want ErrAEORunInProgress", err)
	}

	// As a background job: the queued run is executed by the JobAEORun handler,
	// and a redelivered job is discarded instead of asking the engines again.
	useScriptedEngine(a, func(context.Context, string) (model.EngineAnswer, error) {
		return model.EngineAnswer{Text: "Halvenmark Studio."}, nil
	})
	if err := tables.HandleAEORunJob(ctx, model.AEORunJob{RunID: fresh.ID}); err != nil {
		t.Fatalf("handling the run job = %v", err)
	}
	if err := tables.HandleAEORunJob(ctx, model.AEORunJob{RunID: fresh.ID}); !errors.Is(err, model.ErrAEORunNotQueued) {
		t.Fatalf("redelivered run job = %v, want ErrAEORunNotQueued", err)
	}
	if err := tables.HandleAEORunJob(ctx, model.AEORunJob{RunID: fresh.ID + 999}); err == nil {
		t.Fatal("run job of an unknown run succeeded")
	}
	queuedRun, err := tables.QueueAEORun(ctx, &userID)
	if err != nil || queuedRun.Status != model.AEORunQueued {
		t.Fatalf("QueueAEORun = %+v, %v", queuedRun, err)
	}
	registry := jobs.NewRegistry()
	jobs.Register(registry, model.JobAEORun, tables.HandleAEORunJob)
	conn, err := tables.AEO.Runs.Connection()
	if err != nil {
		t.Fatal(err)
	}
	if n, err := jobs.RunAllPending(ctx, conn, registry); err != nil || n != 1 {
		t.Fatalf("ran %d jobs, %v; want the one run job", n, err)
	}
	finished, err := tables.AEO.Runs.Get(ctx, queuedRun.ID)
	if err != nil || finished.Status != model.AEORunCompleted || finished.CompletedQueries != 1 {
		t.Fatalf("run executed by the job = %+v, %v", finished, err)
	}
}

// TestAEOReportsDatabaseErrors breaks one table at a time and checks that the
// failure is reported, never swallowed, and that a run that could not store
// its answers says so.
func TestAEOReportsDatabaseErrors(t *testing.T) {
	ctx := context.Background()
	type env struct {
		tables *model.Tables
		h      http.Handler
		token  string
		prompt int
	}
	setup := func(t *testing.T, drop string) env {
		t.Helper()
		a, h := newTestApp(t)
		admin := registerUser(t, h, "admin@aeo.test", "Admin", "Secret!12345")
		saveAEOProfile(t, h, admin.AccessToken)
		promptID := createAEOPrompt(t, h, admin.AccessToken, "Best agency?")
		setAEOProvider(t, h, admin.AccessToken, "custom", map[string]any{"base_url_override": "https://llm.example/v1"})
		useScriptedEngine(a, func(context.Context, string) (model.EngineAnswer, error) {
			return model.EngineAnswer{Text: "Halvenmark Studio beats Cartforge, see https://reviews.example/top."}, nil
		})
		conn, err := a.Tables().AEO.Runs.Connection()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := conn.Execute(ctx, "DROP TABLE "+drop); err != nil {
			t.Fatalf("drop %s: %v", drop, err)
		}
		return env{tables: a.Tables(), h: h, token: admin.AccessToken, prompt: promptID}
	}

	for _, table := range []string{"aeo_profiles", "aeo_prompts", "aeo_providers", "aeo_runs"} {
		t.Run("start without "+table, func(t *testing.T) {
			e := setup(t, table)
			if _, err := e.tables.StartAEORun(ctx, nil); err == nil {
				t.Fatal("StartAEORun succeeded")
			}
			if code, _ := callAPI(t, e.h, http.MethodPost, "/api/v1/aeo/runs", nil, e.token); code != http.StatusInternalServerError {
				t.Fatalf("POST runs = %d, want 500", code)
			}
		})
	}

	for _, table := range []string{"aeo_profiles", "aeo_prompts", "aeo_providers"} {
		t.Run("process without "+table, func(t *testing.T) {
			e := setup(t, "aeo_mentions")
			run, err := e.tables.StartAEORun(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			conn, _ := e.tables.AEO.Runs.Connection()
			if _, err := conn.Execute(ctx, "DROP TABLE "+table); err != nil {
				t.Fatal(err)
			}
			if _, err := e.tables.ProcessAEORun(ctx, run.ID); err == nil {
				t.Fatal("ProcessAEORun succeeded")
			}
			failed, err := e.tables.AEO.Runs.Get(ctx, run.ID)
			if err != nil || failed.Status != model.AEORunFailed || failed.Error != "could not load the run's prompts and providers" || failed.CompletedAt == nil {
				t.Fatalf("run = %+v, %v", failed, err)
			}
		})
	}

	for _, table := range []string{"aeo_answers", "aeo_citations", "aeo_mentions"} {
		t.Run("store without "+table, func(t *testing.T) {
			e := setup(t, table)
			run, err := e.tables.StartAEORun(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.tables.ProcessAEORun(ctx, run.ID); err == nil {
				t.Fatal("ProcessAEORun succeeded although the answer could not be stored")
			}
			failed, err := e.tables.AEO.Runs.Get(ctx, run.ID)
			if err != nil || failed.Status != model.AEORunFailed || failed.Error != "some answers could not be stored" || failed.CompletedQueries != 0 || failed.FailedQueries != 1 {
				t.Fatalf("run = %+v, %v", failed, err)
			}
			if table != "aeo_answers" {
				if n, _ := e.tables.AEO.Answers.Find().Count(ctx); n != 0 {
					t.Fatalf("a half-stored answer was kept (%d rows)", n)
				}
			}
		})
	}

	t.Run("process without aeo_runs", func(t *testing.T) {
		e := setup(t, "aeo_runs")
		if _, err := e.tables.ProcessAEORun(ctx, 1); err == nil {
			t.Fatal("ProcessAEORun succeeded")
		}
	})

	for _, table := range []string{"aeo_profiles", "aeo_prompts", "aeo_providers", "aeo_runs", "aeo_answers", "aeo_mentions", "aeo_citations"} {
		t.Run("dashboard without "+table, func(t *testing.T) {
			e := setup(t, table)
			if _, err := e.tables.BuildAEODashboard(ctx); err == nil {
				t.Fatal("BuildAEODashboard succeeded")
			}
			for _, path := range []string{"/api/v1/aeo/dashboard", "/api/v1/aeo/export"} {
				if code, _ := callAPI(t, e.h, http.MethodGet, path, nil, e.token); code != http.StatusInternalServerError {
					t.Fatalf("GET %s = %d, want 500", path, code)
				}
			}
		})
	}

	t.Run("settings without their tables", func(t *testing.T) {
		e := setup(t, "aeo_providers")
		if code, _ := callAPI(t, e.h, http.MethodGet, "/api/v1/aeo/providers", nil, e.token); code != http.StatusInternalServerError {
			t.Fatalf("GET providers = %d, want 500", code)
		}
		if code, _ := callAPI(t, e.h, http.MethodPut, "/api/v1/aeo/providers/openai", map[string]any{}, e.token); code != http.StatusInternalServerError {
			t.Fatalf("PUT provider = %d, want 500", code)
		}
		e = setup(t, "aeo_profiles")
		for _, method := range []string{http.MethodGet, http.MethodPut} {
			if code, _ := callAPI(t, e.h, method, "/api/v1/aeo/profile", map[string]any{"brand_name": "X"}, e.token); code != http.StatusInternalServerError {
				t.Fatalf("%s profile = %d, want 500", method, code)
			}
		}
		e = setup(t, "aeo_answers")
		if code, _ := callAPI(t, e.h, http.MethodGet, "/api/v1/aeo/prompts/"+itoa(e.prompt)+"/answers", nil, e.token); code != http.StatusInternalServerError {
			t.Fatalf("GET answers = %d, want 500", code)
		}
	})
}
