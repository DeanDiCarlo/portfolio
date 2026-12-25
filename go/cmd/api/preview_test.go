package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DeanDiCarlo/portfolio/go/internal/api"
	"github.com/DeanDiCarlo/portfolio/go/internal/history"
	"github.com/DeanDiCarlo/portfolio/go/internal/telemetry"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

const previewParent = "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01"

func previewConfig() previewOptions {
	return previewOptions{
		trace:         telemetry.PreviewTraceConfig{Environment: "preview", SyntheticOnly: true},
		upstreamToken: strings.Repeat("b", 64),
	}
}

func previewRequest(method, suffix, token string) *http.Request {
	r := httptest.NewRequest(method, "/api/v1/projects/portfolio/history"+suffix, nil)
	r.Header.Set("Traceparent", previewParent)
	if token != "" {
		r.Header.Set("X-Portfolio-Synthetic-Upstream", token)
	}
	return r
}

func previewEnv() map[string]string {
	return map[string]string{
		"VERCEL_ENV":                         "preview",
		"VERCEL_GIT_COMMIT_REF":              "feat/protected-trace-preview",
		"PORTFOLIO_PREVIEW_TRACES":           "enabled",
		"PORTFOLIO_SYNTHETIC_UPSTREAM_TOKEN": strings.Repeat("b", 64),
		"PORTFOLIO_OTLP_ENDPOINT":            "https://otlp-gateway-prod-us-west-0.grafana.net/otlp",
		"PORTFOLIO_OTLP_INSTANCE_ID":         "123",
		"PORTFOLIO_OTLP_TOKEN":               "synthetic-collector-token",
	}
}

func TestLoadPreviewOptionsDisabled(t *testing.T) {
	for _, tc := range []struct {
		name, key, value string
		gatesClosed      bool
	}{
		{"production", "VERCEL_ENV", "production", true},
		{"noncanonical preview", "VERCEL_ENV", "Preview", true},
		{"missing branch", "VERCEL_GIT_COMMIT_REF", "", true},
		{"other branch", "VERCEL_GIT_COMMIT_REF", "main", true},
		{"branch suffix", "VERCEL_GIT_COMMIT_REF", "feat/protected-trace-preview ", true},
		{"missing opt-in", "PORTFOLIO_PREVIEW_TRACES", "", true},
		{"noncanonical opt-in", "PORTFOLIO_PREVIEW_TRACES", "Enabled", true},
		{"missing upstream token", "PORTFOLIO_SYNTHETIC_UPSTREAM_TOKEN", "", false},
		{"uppercase upstream token", "PORTFOLIO_SYNTHETIC_UPSTREAM_TOKEN", strings.Repeat("B", 64), false},
		{"short upstream token", "PORTFOLIO_SYNTHETIC_UPSTREAM_TOKEN", strings.Repeat("b", 63), false},
		{"unapproved endpoint", "PORTFOLIO_OTLP_ENDPOINT", "https://unapproved.invalid/otlp", false},
		{"missing instance ID", "PORTFOLIO_OTLP_INSTANCE_ID", "", false},
		{"missing collector token", "PORTFOLIO_OTLP_TOKEN", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := previewEnv()
			env[tc.key] = tc.value
			preview := loadPreviewOptions(func(key string) string {
				switch key {
				case "VERCEL_ENV", "VERCEL_GIT_COMMIT_REF", "PORTFOLIO_PREVIEW_TRACES":
				default:
					if tc.gatesClosed {
						t.Fatalf("lookup %q with activation gate closed", key)
					}
					if _, known := env[key]; !known {
						t.Fatalf("unexpected lookup %q", key)
					}
				}
				return env[key]
			})
			if preview.newExporter != nil || preview.history != nil || preview.trace.SyntheticOnly || preview.upstreamToken != "" {
				t.Fatal("invalid configuration enabled synthetic preview")
			}
		})
	}
}

func TestPreviewMixedTraffic(t *testing.T) {
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "")
	t.Setenv("OTEL_SERVICE_NAME", "")
	snapshot, err := loadSnapshot("")
	if err != nil {
		t.Fatal(err)
	}
	exporter := &previewExporter{}
	env := previewEnv()
	preview := loadPreviewOptions(func(key string) string {
		value, ok := env[key]
		if !ok {
			t.Fatalf("unexpected lookup %q", key)
		}
		return value
	})
	if preview.newExporter == nil || preview.history == nil {
		t.Fatal("valid configuration did not wire the exporter and synthetic reader")
	}
	preview.newExporter = func(context.Context) (sdktrace.SpanExporter, error) { return exporter, nil }
	syntheticHistory := preview.history
	preview.history = func(ctx context.Context, slug string) ([]history.Entry, error) {
		if !trace.SpanContextFromContext(ctx).IsSampled() {
			t.Error("synthetic reader missing sampled span")
		}
		return syntheticHistory(ctx, slug)
	}
	opts := api.Options{History: func(ctx context.Context, _ string) ([]history.Entry, error) {
		if trace.SpanContextFromContext(ctx).IsValid() {
			t.Error("ordinary reader inherited trace context")
		}
		return nil, errors.New("ordinary fixture unavailable")
	}}
	handler, shutdown := buildHandler(context.Background(), snapshot, opts, preview)
	defer shutdown()

	for _, tc := range []struct {
		method, suffix, token, status string
	}{
		{"GET", "", "", "unavailable"},
		{"GET", "", strings.Repeat("a", 64), "unavailable"},
		{"GET", "?ignored=1", preview.upstreamToken, "unavailable"},
		{"HEAD", "", preview.upstreamToken, "unavailable"},
		{"GET", "", preview.upstreamToken, "available"},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, previewRequest(tc.method, tc.suffix, tc.token))
		if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" ||
			(tc.method != "HEAD" && !strings.Contains(rec.Body.String(), `"status":"`+tc.status+`"`)) {
			t.Fatalf("%s %s: response = %d %s", tc.method, tc.suffix, rec.Code, rec.Body.String())
		}
		if tc.status == "available" && !strings.Contains(rec.Body.String(), `"history":[]`) {
			t.Fatalf("synthetic response did not contain empty history: %s", rec.Body.String())
		}
	}
	if err := shutdown(); err != nil {
		t.Fatal(err)
	}
	spans := exporter.spans()
	if len(spans) != 2 {
		t.Fatalf("exported %d spans, want one server and one reader span", len(spans))
	}
	child, server := spans[0], spans[1]
	if server.Name != "GET /api/v1/projects/{slug}/history" || server.Parent.SpanID().String() != "0123456789abcdef" ||
		!server.Parent.IsRemote() || server.SpanContext.TraceID().String() != "0123456789abcdef0123456789abcdef" ||
		child.Name != "history.read" || child.Parent.SpanID() != server.SpanContext.SpanID() ||
		child.Parent.TraceID() != server.SpanContext.TraceID() {
		t.Fatalf("unexpected span parentage: server=%+v child=%+v", server, child)
	}
}

func TestPreviewSharedRateLimit(t *testing.T) {
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "")
	t.Setenv("OTEL_SERVICE_NAME", "")
	snapshot, err := loadSnapshot("")
	if err != nil {
		t.Fatal(err)
	}
	preview := previewConfig()
	preview.newExporter = func(context.Context) (sdktrace.SpanExporter, error) { return &previewExporter{}, nil }
	handler, shutdown := buildHandler(context.Background(), snapshot, api.Options{}, preview)
	defer shutdown()

	const requests = 120
	start := time.Now()
	var allowed int
	for i := range requests {
		token := ""
		if i%2 == 0 {
			token = preview.upstreamToken
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, previewRequest("GET", "", token))
		switch rec.Code {
		case http.StatusOK:
			allowed++
		case http.StatusTooManyRequests:
			if rec.Header().Get("Retry-After") != "1" {
				t.Fatal("missing Retry-After")
			}
		default:
			t.Fatalf("unexpected HTTP status %d", rec.Code)
		}
	}
	if budget := 60 + int(time.Since(start)*30/time.Second); allowed > budget || allowed < 60 {
		t.Fatalf("accepted %d requests, want between 60 and %d with one bucket", allowed, budget)
	}
}

func TestPreviewStartupFallback(t *testing.T) {
	for _, tc := range []struct {
		name, environment, token, resource             string
		optIn, missing, fail, factoryCalled, discarded bool
	}{
		{name: "disabled", environment: "preview", token: previewConfig().upstreamToken},
		{name: "production", environment: "production", token: previewConfig().upstreamToken, optIn: true},
		{name: "invalid token", environment: "preview", token: "invalid", optIn: true},
		{name: "missing factory", environment: "preview", token: previewConfig().upstreamToken, optIn: true, missing: true},
		{name: "factory failure", environment: "preview", token: previewConfig().upstreamToken, optIn: true, fail: true, factoryCalled: true, discarded: true},
		{name: "tracer rejection", environment: "preview", token: previewConfig().upstreamToken, optIn: true, resource: "private=canary", factoryCalled: true, discarded: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("OTEL_RESOURCE_ATTRIBUTES", tc.resource)
			t.Setenv("OTEL_SERVICE_NAME", "")
			snapshot, err := loadSnapshot("")
			if err != nil {
				t.Fatal(err)
			}
			var called, discarded bool
			exporter := &previewExporter{stop: func(ctx context.Context) error {
				discarded = true
				if _, ok := ctx.Deadline(); !ok {
					t.Error("rejected exporter cleanup missing deadline")
				}
				return errors.New("private cleanup canary")
			}}
			preview := previewOptions{
				trace:         telemetry.PreviewTraceConfig{Environment: tc.environment, SyntheticOnly: tc.optIn},
				upstreamToken: tc.token,
			}
			if !tc.missing {
				preview.newExporter = func(ctx context.Context) (sdktrace.SpanExporter, error) {
					called = true
					if _, ok := ctx.Deadline(); !ok {
						t.Error("factory missing deadline")
					}
					if tc.fail {
						return exporter, errors.New("private startup canary")
					}
					return exporter, nil
				}
			}
			handler, shutdown := buildHandler(context.Background(), snapshot, api.Options{}, preview)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, previewRequest("GET", "", tc.token))
			if err := shutdown(); err != nil {
				t.Fatal(err)
			}
			if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"status":"unavailable"`) ||
				called != tc.factoryCalled || discarded != tc.discarded || len(exporter.spans()) != 0 {
				t.Fatalf("response = %d %s, factory called = %t, exporter discarded = %t", rec.Code, rec.Body.String(), called, discarded)
			}
		})
	}
}

func TestServePreviewShutdown(t *testing.T) {
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "")
	t.Setenv("OTEL_SERVICE_NAME", "")
	snapshot, err := loadSnapshot("")
	if err != nil {
		t.Fatal(err)
	}
	readerEntered, releaseReader := make(chan struct{}), make(chan struct{}, 1)
	defer close(releaseReader)
	preview := previewConfig()
	preview.history = func(ctx context.Context, _ string) ([]history.Entry, error) {
		close(readerEntered)
		select {
		case <-releaseReader:
			return nil, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	stopped := make(chan int, 1)
	exporter := &previewExporter{}
	exporter.stop = func(ctx context.Context) error {
		stopped <- len(exporter.spans())
		<-ctx.Done()
		return ctx.Err()
	}
	preview.newExporter = func(context.Context) (sdktrace.SpanExporter, error) { return exporter, nil }
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	server := &http.Server{}
	defer server.Close()
	draining := make(chan struct{})
	server.RegisterOnShutdown(func() { close(draining) })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- serveAPI(ctx, server, ln, time.Second, snapshot, api.Options{}, preview) }()

	r, err := http.NewRequest("GET", "http://"+ln.Addr().String()+"/api/v1/projects/portfolio/history", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Header = previewRequest("GET", "", preview.upstreamToken).Header
	response := make(chan int, 1)
	go func() {
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Do(r)
		if err != nil {
			response <- 0
			return
		}
		defer resp.Body.Close()
		response <- resp.StatusCode
	}()
	await(t, readerEntered)
	cancel()
	await(t, draining)
	releaseReader <- struct{}{}
	status, spans, serveErr := await(t, response), await(t, stopped), await(t, done)
	if status != 200 || spans != 2 || serveErr != nil {
		t.Fatalf("status = %d, spans at exporter shutdown = %d, serve error = %v", status, spans, serveErr)
	}
}

type previewExporter struct {
	mu       sync.Mutex
	recorded tracetest.SpanStubs
	stop     func(context.Context) error
}

func (e *previewExporter) ExportSpans(_ context.Context, spans []sdktrace.ReadOnlySpan) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.recorded = append(e.recorded, tracetest.SpanStubsFromReadOnlySpans(spans)...)
	return nil
}

func (e *previewExporter) Shutdown(ctx context.Context) error {
	if e.stop != nil {
		return e.stop(ctx)
	}
	return nil
}

func (e *previewExporter) spans() tracetest.SpanStubs {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append(tracetest.SpanStubs(nil), e.recorded...)
}
