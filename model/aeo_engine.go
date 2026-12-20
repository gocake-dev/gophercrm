package model

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	anthropic "github.com/anthropics/anthropic-sdk-go"
	anthropicopt "github.com/anthropics/anthropic-sdk-go/option"
	"github.com/gocake-dev/gocake/cakehttp/client"
	openai "github.com/openai/openai-go/v3"
	openaiopt "github.com/openai/openai-go/v3/option"
)

// aeoEngineDefault is one engine's official endpoint and default model.
type aeoEngineDefault struct {
	baseURL string
	model   string
}

// aeoEngineDefaults holds the official endpoints and default models. Every
// engine except Anthropic speaks the OpenAI chat-completions dialect; Gemini is
// reached through its OpenAI-compatible endpoint. The custom engine has no
// official endpoint: it exists only through its base URL override.
var aeoEngineDefaults = map[string]aeoEngineDefault{
	AEOEngineAnthropic:  {baseURL: "https://api.anthropic.com/", model: "claude-opus-5-5"},
	AEOEngineOpenAI:     {baseURL: "https://api.openai.com/v1/", model: "gpt-4o-mini"},
	AEOEngineGemini:     {baseURL: "https://generativelanguage.googleapis.com/v1beta/openai/", model: "gemini-flash-latest"},
	AEOEngineKimi:       {baseURL: "https://api.moonshot.ai/v1/", model: "moonshot-v1-8k"},
	AEOEnginePerplexity: {baseURL: "https://api.perplexity.ai/", model: "sonar"},
	AEOEngineCustom:     {model: "openai/gpt-oss-20b"},
}

// aeoModelEnvPrefix starts the environment variable that replaces an
// engine's built-in default model for a deployment: AEO_MODEL_ followed by
// the engine in capitals (AEO_MODEL_OPENAI, AEO_MODEL_CUSTOM, ...).
const aeoModelEnvPrefix = "AEO_MODEL_"

// aeoModelMaxLength bounds a model identifier, stored or configured.
const aeoModelMaxLength = 120

// aeoDefaultModel returns the model an engine is queried with when its
// provider has no model override: the deployment's AEO_MODEL_<ENGINE> when
// that is set (and not overlong), the built-in default otherwise. Operators
// can so follow a vendor's model retirements without a release.
func aeoDefaultModel(engine string) string {
	if _, ok := aeoEngineDefaults[engine]; !ok {
		return ""
	}
	if model := strings.TrimSpace(os.Getenv(aeoModelEnvPrefix + strings.ToUpper(engine))); model != "" && len(model) <= aeoModelMaxLength {
		return model
	}
	return aeoEngineDefaults[engine].model
}

const (
	// aeoAnthropicMaxTokens bounds an Anthropic answer. Thinking is spent from
	// the same budget on current models, so it leaves room for both.
	aeoAnthropicMaxTokens = 16000
	// aeoOpenAIMaxTokens bounds an OpenAI-compatible answer; it stays within
	// the smallest default model's context window.
	aeoOpenAIMaxTokens = 4096
	// aeoEngineMaxRetries is handed to both SDKs, which retry 429 and 5xx with
	// backoff themselves; the run does not add a retry loop on top.
	aeoEngineMaxRetries = 1
	// aeoEngineErrorMaxLength bounds every persisted engine error.
	aeoEngineErrorMaxLength = 160
)

// EngineAnswer is the normalized result of one answer-engine call.
type EngineAnswer struct {
	// Text is the engine's reply. An empty reply is a legitimate answer that
	// simply mentions nobody.
	Text string
	// Citations holds source URLs the engine returned natively (Perplexity);
	// for the other engines citations are extracted from Text.
	Citations []string
}

// AnswerEngine is one answer engine a prompt can be asked on.
type AnswerEngine interface {
	// Name is the persisted engine identifier.
	Name() string
	// Model is the model the engine is queried with.
	Model() string
	// Ask sends the prompt verbatim, without a system prompt, so the answer
	// approximates what a person asking the same question would get. Every
	// failure is an *AnswerEngineError.
	Ask(ctx context.Context, prompt string) (EngineAnswer, error)
}

// Engine failure categories: the only failure detail that is persisted or
// returned, together with the HTTP status. Remote response bodies and SDK
// error strings are never carried over, since they can echo the key or the
// prompt.
const (
	aeoFailureHTTPStatus = "http_status"
	aeoFailureTimeout    = "timeout"
	aeoFailureCanceled   = "canceled"
	aeoFailureEndpoint   = "endpoint_not_permitted"
	aeoFailureEgress     = "destination_not_permitted"
	aeoFailureRedirect   = "redirect_not_followed"
	aeoFailureDNS        = "dns"
	aeoFailureTLS        = "tls"
	aeoFailureConnection = "connection"
	aeoFailureResponse   = "invalid_response"
	aeoFailureRefused    = "refused"
	aeoFailureCredential = "credential"
	aeoFailureUnknown    = "request_failed"
)

var aeoFailureMessages = map[string]string{
	aeoFailureTimeout:    "request timed out",
	aeoFailureCanceled:   "request canceled",
	aeoFailureEndpoint:   "endpoint not permitted by the egress policy",
	aeoFailureEgress:     "destination address not permitted by the egress policy",
	aeoFailureRedirect:   "redirect response not followed",
	aeoFailureDNS:        "DNS resolution failed",
	aeoFailureTLS:        "TLS verification failed",
	aeoFailureConnection: "connection failed",
	aeoFailureResponse:   "invalid engine response",
	aeoFailureRefused:    "the engine declined to answer",
	aeoFailureCredential: "stored API key could not be decrypted",
	aeoFailureUnknown:    "engine request failed",
}

// AnswerEngineError is the sanitized form of every engine failure. Its message
// is built only from the engine name, a fixed category text and the numeric
// HTTP status.
type AnswerEngineError struct {
	Engine     string
	Category   string
	StatusCode int
}

func (e *AnswerEngineError) Error() string {
	message := aeoFailureMessages[e.Category]
	if e.Category == aeoFailureHTTPStatus {
		message = aeoHTTPStatusMessage(e.StatusCode)
	}
	text := e.Engine + ": " + message
	if e.StatusCode > 0 {
		text += fmt.Sprintf(" (HTTP %d)", e.StatusCode)
	}
	if runes := []rune(text); len(runes) > aeoEngineErrorMaxLength {
		text = string(runes[:aeoEngineErrorMaxLength])
	}
	return text
}

func aeoHTTPStatusMessage(status int) string {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return "authentication rejected by the engine"
	case status == http.StatusNotFound:
		return "endpoint or model not found at the engine"
	case status == http.StatusTooManyRequests:
		return "rate limited by the engine"
	case status >= 400 && status < 500:
		return "request rejected by the engine"
	case status >= 500 && status < 600:
		return "engine unavailable"
	default:
		return "unexpected HTTP status from the engine"
	}
}

// classifyAEOEngineError converts any engine failure into an
// *AnswerEngineError; none of the original error's text survives.
func classifyAEOEngineError(engine string, err error) *AnswerEngineError {
	failure := func(category string) *AnswerEngineError {
		return &AnswerEngineError{Engine: engine, Category: category}
	}
	var known *AnswerEngineError
	var openaiErr *openai.Error
	var anthropicErr *anthropic.Error
	var dnsErr *net.DNSError
	var netErr net.Error
	var opErr *net.OpError
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.As(err, &known):
		return &AnswerEngineError{Engine: engine, Category: known.Category, StatusCode: known.StatusCode}
	case errors.Is(err, context.Canceled):
		return failure(aeoFailureCanceled)
	case errors.Is(err, context.DeadlineExceeded):
		return failure(aeoFailureTimeout)
	case errors.Is(err, client.ErrEgressRedirectBlocked):
		return failure(aeoFailureRedirect)
	case errors.Is(err, client.ErrEgressBlocked):
		return failure(aeoFailureEgress)
	case errors.As(err, &openaiErr):
		return &AnswerEngineError{Engine: engine, Category: aeoFailureHTTPStatus, StatusCode: openaiErr.StatusCode}
	case errors.As(err, &anthropicErr):
		return &AnswerEngineError{Engine: engine, Category: aeoFailureHTTPStatus, StatusCode: anthropicErr.StatusCode}
	case errors.As(err, &dnsErr):
		return failure(aeoFailureDNS)
	case isAEOTLSFailure(err):
		return failure(aeoFailureTLS)
	case errors.As(err, &netErr) && netErr.Timeout():
		return failure(aeoFailureTimeout)
	case errors.As(err, &opErr):
		return failure(aeoFailureConnection)
	case errors.As(err, &syntaxErr), errors.As(err, &typeErr), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, io.EOF):
		return failure(aeoFailureResponse)
	default:
		return failure(aeoFailureUnknown)
	}
}

func isAEOTLSFailure(err error) bool {
	var verification *tls.CertificateVerificationError
	var hostname x509.HostnameError
	var authority x509.UnknownAuthorityError
	var invalid x509.CertificateInvalidError
	var record tls.RecordHeaderError
	return errors.As(err, &verification) || errors.As(err, &hostname) || errors.As(err, &authority) ||
		errors.As(err, &invalid) || errors.As(err, &record)
}

// AEOEngineFactory builds the client for one configured provider.
type AEOEngineFactory func(p *AEOProvider, apiKey string, egress *AEOEgress) (AnswerEngine, error)

// AEOEgress is the outbound guard every engine request of a run goes through.
// It is built from the application's outbound egress policy (Outbound.Egress):
// by default engines are reachable only on public addresses, ports 80/443.
type AEOEgress struct {
	policy client.EgressPolicy
	http   *http.Client
}

// NewAEOEgress binds an HTTP client to policy using GoCake's NewSafeHTTPClient:
// every connection is dialed through GoCake's SSRF-safe dialer, no proxy is
// used, no redirect is followed, and plain http is permitted only when the
// operator explicitly opened AllowedCIDRs (e.g. a self-hosted model server).
func NewAEOEgress(policy client.EgressPolicy) *AEOEgress {
	if len(policy.AllowedSchemes) == 0 && len(policy.AllowedCIDRs) == 0 {
		policy.AllowedSchemes = []string{"https"}
	}
	policy.BlockRedirects = true
	return &AEOEgress{
		policy: policy,
		http:   client.NewSafeHTTPClient(policy, client.WithResponseHeaderTimeout(2*time.Minute)),
	}
}

// close releases the guard's idle connections once a run is over.
func (g *AEOEgress) close() { g.http.CloseIdleConnections() }

// HTTPClient returns the guarded client engine SDKs must send through.
func (g *AEOEgress) HTTPClient() *http.Client { return g.http }

// permitsEndpoint reports whether baseURL satisfies the egress policy's scheme
// and host rules before creating an SDK client.
func (g *AEOEgress) permitsEndpoint(baseURL string) bool {
	return g.policy.ValidateURL(baseURL) == nil
}

// NewAnswerEngine builds the client for one configured provider. A provider
// whose endpoint the egress policy refuses is a failure of that engine, not of
// the run.
func NewAnswerEngine(p *AEOProvider, apiKey string, egress *AEOEgress) (AnswerEngine, error) {
	defaults, ok := aeoEngineDefaults[p.Engine]
	if !ok {
		return nil, ErrUnsupportedAEOEngine
	}
	baseURL := defaults.baseURL
	if p.BaseURLOverride != "" {
		baseURL = p.BaseURLOverride
	}
	if !egress.permitsEndpoint(baseURL) {
		return nil, &AnswerEngineError{Engine: p.Engine, Category: aeoFailureEndpoint}
	}
	if p.Engine == AEOEngineAnthropic {
		return &anthropicEngine{
			model: p.Model(),
			messages: anthropic.NewMessageService(
				anthropicopt.WithAPIKey(apiKey),
				anthropicopt.WithMaxRetries(aeoEngineMaxRetries),
				anthropicopt.WithBaseURL(baseURL),
				anthropicopt.WithHTTPClient(egress.http),
			),
		}, nil
	}
	opts := []openaiopt.RequestOption{
		openaiopt.WithMaxRetries(aeoEngineMaxRetries),
		openaiopt.WithBaseURL(baseURL),
		openaiopt.WithHTTPClient(egress.http),
	}
	if apiKey != "" {
		opts = append(opts, openaiopt.WithAPIKey(apiKey))
	}
	return &openAICompatEngine{
		name:            p.Engine,
		model:           p.Model(),
		nativeCitations: p.Engine == AEOEnginePerplexity,
		completions:     openai.NewChatCompletionService(opts...),
	}, nil
}

// anthropicEngine queries the Anthropic Messages API through the official SDK.
type anthropicEngine struct {
	model    string
	messages anthropic.MessageService
}

func (e *anthropicEngine) Name() string  { return AEOEngineAnthropic }
func (e *anthropicEngine) Model() string { return e.model }

func (e *anthropicEngine) Ask(ctx context.Context, prompt string) (EngineAnswer, error) {
	message, err := e.messages.New(ctx, anthropic.MessageNewParams{
		Model:     anthropic.Model(e.model),
		MaxTokens: aeoAnthropicMaxTokens,
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(prompt)),
		},
	})
	if err != nil {
		return EngineAnswer{}, classifyAEOEngineError(e.Name(), err)
	}
	if message.StopReason == anthropic.StopReasonRefusal {
		return EngineAnswer{}, &AnswerEngineError{Engine: e.Name(), Category: aeoFailureRefused}
	}
	// Thinking and tool blocks carry no prose; only text blocks are the answer.
	var text strings.Builder
	for _, block := range message.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	return EngineAnswer{Text: text.String()}, nil
}

// openAICompatEngine is shared by every engine that speaks the OpenAI
// chat-completions dialect: OpenAI, Gemini's compatibility endpoint,
// Kimi/Moonshot, Perplexity and self-hosted servers.
type openAICompatEngine struct {
	name            string
	model           string
	nativeCitations bool
	completions     openai.ChatCompletionService
}

func (e *openAICompatEngine) Name() string  { return e.name }
func (e *openAICompatEngine) Model() string { return e.model }

func (e *openAICompatEngine) Ask(ctx context.Context, prompt string) (EngineAnswer, error) {
	resp, err := e.completions.New(ctx, openai.ChatCompletionNewParams{
		Model:     openai.ChatModel(e.model),
		MaxTokens: openai.Int(aeoOpenAIMaxTokens),
		Messages:  []openai.ChatCompletionMessageParamUnion{openai.UserMessage(prompt)},
	})
	if err != nil {
		return EngineAnswer{}, classifyAEOEngineError(e.name, err)
	}
	var answer EngineAnswer
	if len(resp.Choices) > 0 {
		answer.Text = resp.Choices[0].Message.Content
	}
	if e.nativeCitations {
		answer.Citations = aeoNativeCitations(resp.RawJSON())
	}
	return answer, nil
}

// aeoNativeCitations reads the source list Perplexity returns as a
// non-standard top-level field, in either of the two shapes it has shipped.
func aeoNativeCitations(raw string) []string {
	var payload struct {
		Citations     []string `json:"citations"`
		SearchResults []struct {
			URL string `json:"url"`
		} `json:"search_results"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return nil
	}
	if len(payload.Citations) > 0 {
		return payload.Citations
	}
	var urls []string
	for _, result := range payload.SearchResults {
		if result.URL != "" {
			urls = append(urls, result.URL)
		}
	}
	return urls
}
