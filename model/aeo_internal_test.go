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
	"net/url"
	"strings"
	"testing"

	anthropic "github.com/anthropics/anthropic-sdk-go"
	"github.com/gocake-dev/gocake/cakehttp/client"
	openai "github.com/openai/openai-go/v3"
)

type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }

func TestClassifyAEOEngineError(t *testing.T) {
	for name, tc := range map[string]struct {
		err  error
		want string
	}{
		"already sanitized": {fmt.Errorf("wrapped: %w", &AnswerEngineError{Engine: "other", Category: aeoFailureRefused}), "kimi: the engine declined to answer"},
		"canceled":          {fmt.Errorf("ask: %w", context.Canceled), "kimi: request canceled"},
		"deadline":          {context.DeadlineExceeded, "kimi: request timed out"},
		"egress":            {fmt.Errorf("%w: destination IP 10.0.0.1 is not permitted", client.ErrEgressBlocked), "kimi: destination address not permitted by the egress policy"},
		"redirect":          {&url.Error{Op: "Post", URL: "https://secret.example/?key=1", Err: fmt.Errorf("%w: %w", client.ErrEgressBlocked, client.ErrEgressRedirectBlocked)}, "kimi: redirect response not followed"},
		"openai status":     {&openai.Error{StatusCode: http.StatusBadRequest}, "kimi: request rejected by the engine (HTTP 400)"},
		"anthropic status":  {&anthropic.Error{StatusCode: http.StatusForbidden}, "kimi: authentication rejected by the engine (HTTP 403)"},
		"odd status":        {&openai.Error{StatusCode: 399}, "kimi: unexpected HTTP status from the engine (HTTP 399)"},
		"dns":               {&net.DNSError{Err: "no such host", Name: "secret.example"}, "kimi: DNS resolution failed"},
		"tls authority":     {x509.UnknownAuthorityError{}, "kimi: TLS verification failed"},
		"tls hostname":      {x509.HostnameError{Host: "secret.example", Certificate: &x509.Certificate{}}, "kimi: TLS verification failed"},
		"tls verification":  {&tls.CertificateVerificationError{Err: errors.New("bad chain")}, "kimi: TLS verification failed"},
		"tls invalid":       {x509.CertificateInvalidError{}, "kimi: TLS verification failed"},
		"tls record":        {tls.RecordHeaderError{Msg: "not tls"}, "kimi: TLS verification failed"},
		"net timeout":       {timeoutError{}, "kimi: request timed out"},
		"connection":        {&net.OpError{Op: "dial", Err: errors.New("connection refused")}, "kimi: connection failed"},
		"json syntax":       {&json.SyntaxError{}, "kimi: invalid engine response"},
		"json type":         {&json.UnmarshalTypeError{}, "kimi: invalid engine response"},
		"short body":        {io.ErrUnexpectedEOF, "kimi: invalid engine response"},
		"anything else":     {errors.New("sk-secret-key leaked in an SDK message"), "kimi: engine request failed"},
	} {
		if got := classifyAEOEngineError("kimi", tc.err).Error(); got != tc.want {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestAnswerEngineErrorIsBounded(t *testing.T) {
	err := &AnswerEngineError{Engine: strings.Repeat("é", 300), Category: aeoFailureTimeout}
	if got := len([]rune(err.Error())); got != aeoEngineErrorMaxLength {
		t.Fatalf("error length = %d runes, want %d", got, aeoEngineErrorMaxLength)
	}
}

func TestDetectAEOMentions(t *testing.T) {
	got := DetectAEOMentions("Try ACME Corp or Ştefan Labs. Acmerica, MegaAcme and acme_x are unrelated; acme is fine. Globex, globex!",
		[]string{"Ştefan Labs", "Acme", " "}, []string{" Globex ", "Initech", ""})
	if !got.BrandMentioned || got.FirstMentionPos != 4 {
		t.Fatalf("brand detection wrong: %+v", got)
	}
	if len(got.Competitors) != 1 || got.Competitors["Globex"] != 2 {
		t.Fatalf("competitor detection wrong: %+v", got.Competitors)
	}
	// An alias found earlier in the text than the name wins the position.
	if got := DetectAEOMentions("Stefan first, Acme later", []string{"Acme", "Stefan"}, nil); got.FirstMentionPos != 0 {
		t.Fatalf("first position = %d, want 0", got.FirstMentionPos)
	}
	if got := DetectAEOMentions("", []string{"Acme"}, []string{"Globex"}); got.BrandMentioned || got.FirstMentionPos != -1 || len(got.Competitors) != 0 {
		t.Fatalf("empty answer: %+v", got)
	}
	// Overlapping occurrences are not counted twice.
	if count, pos := countTermInRunes(lowerRunes("aa aa aa"), "aa aa"); count != 1 || pos != 0 {
		t.Fatalf("overlap count = %d at %d", count, pos)
	}
}

func TestExtractAEOCitations(t *testing.T) {
	long := "https://" + strings.Repeat("a", 260) + ".example/x"
	got := ExtractAEOCitations(
		"See [docs](https://Docs.Acme.com/start), https://www.acme.com:8443/a. Also https://www.acme.com:8443/a and "+long+" and https:///nohost.",
		[]string{" https://native.example/1 ", "ftp://files.example/x", "", "https://native.example/1"},
	)
	want := []AEOSource{
		{URL: "https://native.example/1", Domain: "native.example"},
		{URL: "https://Docs.Acme.com/start", Domain: "docs.acme.com"},
		{URL: "https://www.acme.com:8443/a", Domain: "acme.com"},
	}
	if len(got) != len(want) {
		t.Fatalf("citations = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("citation %d = %+v, want %+v", i, got[i], want[i])
		}
	}
	if aeoURLDomain("https://exa mple.com/%zz") != "" {
		t.Fatal("unparseable URL yielded a domain")
	}
	if !aeoDomainOwned("blog.acme.com", []string{"", "https://www.acme.com/"}) || aeoDomainOwned("notacme.com", []string{"acme.com"}) {
		t.Fatal("owned-domain matching wrong")
	}
}

func TestAEONativeCitations(t *testing.T) {
	if got := aeoNativeCitations(`{"citations":["https://a.example"],"search_results":[{"url":"https://b.example"}]}`); len(got) != 1 || got[0] != "https://a.example" {
		t.Fatalf("citations field = %v", got)
	}
	if got := aeoNativeCitations(`{"search_results":[{"url":"https://b.example"},{"url":""}]}`); len(got) != 1 || got[0] != "https://b.example" {
		t.Fatalf("search_results field = %v", got)
	}
	if got := aeoNativeCitations(`not json`); got != nil {
		t.Fatalf("malformed body = %v", got)
	}
}

func TestAEORunStatus(t *testing.T) {
	for _, tc := range []struct {
		total, failed int
		want          string
	}{{4, 0, AEORunCompleted}, {4, 1, AEORunPartial}, {4, 4, AEORunFailed}, {0, 0, AEORunCompleted}} {
		if got := aeoRunStatus(tc.total, tc.failed); got != tc.want {
			t.Errorf("aeoRunStatus(%d, %d) = %q, want %q", tc.total, tc.failed, got, tc.want)
		}
	}
}

func TestAEOEngineHelpers(t *testing.T) {
	if got := aeoPercent(1, 0); got != 0 {
		t.Fatalf("aeoPercent over zero = %v", got)
	}
	if AEOPageLimit(0) != AEOAnswersPageMax || AEOPageLimit(AEOAnswersPageMax+1) != AEOAnswersPageMax || AEOPageLimit(7) != 7 {
		t.Fatal("AEOPageLimit does not clamp")
	}
	if got := decodeAEOList("not json"); got != nil {
		t.Fatalf("decodeAEOList of malformed JSON = %v", got)
	}
	egress := NewAEOEgress(client.DefaultEgressPolicy())
	if egress.HTTPClient() == nil || egress.permitsEndpoint("http://example.com") || egress.permitsEndpoint("://bad") || !egress.permitsEndpoint("https://example.com/v1") {
		t.Fatal("default egress policy must accept https endpoints only")
	}
	if _, err := NewAnswerEngine(&AEOProvider{Engine: "llama"}, "", egress); !errors.Is(err, ErrUnsupportedAEOEngine) {
		t.Fatalf("unknown engine = %v", err)
	}
	// The custom engine has no official endpoint: without a base URL it is refused.
	var engineErr *AnswerEngineError
	if _, err := NewAnswerEngine(&AEOProvider{Engine: AEOEngineCustom}, "", egress); !errors.As(err, &engineErr) || engineErr.Category != aeoFailureEndpoint {
		t.Fatalf("custom engine without a base URL = %v", err)
	}
	engine, err := NewAnswerEngine(&AEOProvider{Engine: AEOEngineAnthropic, ModelOverride: "claude-haiku-5-5"}, "k", egress)
	if err != nil || engine.Name() != AEOEngineAnthropic || engine.Model() != "claude-haiku-5-5" {
		t.Fatalf("anthropic engine = %v, %v", engine, err)
	}
	engine, err = NewAnswerEngine(&AEOProvider{Engine: AEOEngineGemini}, "k", egress)
	if err != nil || engine.Name() != AEOEngineGemini || engine.Model() != "gemini-flash-latest" {
		t.Fatalf("gemini engine = %v, %v", engine, err)
	}
}

// An engine's default model comes from AEO_MODEL_<ENGINE> when the
// deployment sets it; the provider's own override still wins.
func TestAEODefaultModelIsConfigurable(t *testing.T) {
	for _, engine := range SupportedAEOEngines {
		builtIn := aeoEngineDefaults[engine].model
		if builtIn == "" || aeoDefaultModel(engine) != builtIn {
			t.Fatalf("%s: default model %q, built-in %q", engine, aeoDefaultModel(engine), builtIn)
		}
		env := aeoModelEnvPrefix + strings.ToUpper(engine)
		t.Setenv(env, "  deployment-model  ")
		p := &AEOProvider{Engine: engine}
		if p.Model() != "deployment-model" || p.Status().DefaultModel != "deployment-model" {
			t.Fatalf("%s: with %s set, model %q, default %q", engine, env, p.Model(), p.Status().DefaultModel)
		}
		p.ModelOverride = "stored-override"
		if p.Model() != "stored-override" {
			t.Fatalf("%s: the provider's override lost to %s: %q", engine, env, p.Model())
		}
		t.Setenv(env, strings.Repeat("m", aeoModelMaxLength+1))
		if got := aeoDefaultModel(engine); got != builtIn {
			t.Fatalf("%s: an overlong %s was used: %q", engine, env, got)
		}
	}
	if got := aeoDefaultModel("unknown"); got != "" {
		t.Fatalf("unknown engine default model = %q", got)
	}
}
