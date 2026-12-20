//go:build integration

package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeanDiCarlo/portfolio/go/internal/history"
	"github.com/DeanDiCarlo/portfolio/go/internal/telemetry"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/metric/noop"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	collectortracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	tracepb "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

const otlpContentType = "application/x-protobuf"

func localOTLPClient(t *testing.T, receiver *httptest.Server) *http.Client {
	t.Helper()
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		if strings.HasPrefix(key, "OTEL_") {
			t.Setenv(key, "")
		}
	}
	if !strings.HasPrefix(receiver.URL, "http://127.0.0.1:") {
		t.Fatal("loopback receiver required")
	}
	transport := &http.Transport{}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{
		Transport: transport,
		Timeout:   750 * time.Millisecond,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func localExporter(t *testing.T, receiver *httptest.Server, retry bool) sdktrace.SpanExporter {
	t.Helper()
	client := localOTLPClient(t, receiver)
	exporter, err := otlptracehttp.New(t.Context(),
		otlptracehttp.WithHTTPClient(client),
		otlptracehttp.WithEndpointURL(receiver.URL+"/v1/traces"),
		otlptracehttp.WithHeaders(map[string]string{}),
		otlptracehttp.WithRetry(otlptracehttp.RetryConfig{
			Enabled: retry, InitialInterval: 10 * time.Millisecond,
			MaxInterval: 20 * time.Millisecond, MaxElapsedTime: 500 * time.Millisecond,
		}),
	)
	if err != nil {
		t.Fatal("local exporter init failed")
	}
	return exporter
}

func readOTLP(t *testing.T, w http.ResponseWriter, r *http.Request) *collectortracepb.ExportTraceServiceRequest {
	t.Helper()
	batch := &collectortracepb.ExportTraceServiceRequest{}
	if !decodeOTLP(t, w, r, "/v1/traces", batch) {
		return nil
	}
	return batch
}

func decodeOTLP(t *testing.T, w http.ResponseWriter, r *http.Request, path string, batch proto.Message) bool {
	t.Helper()
	const invalid = "invalid synthetic OTLP request"
	if r.Method != http.MethodPost || r.URL.Path != path || r.URL.RawQuery != "" ||
		r.URL.ForceQuery || r.Header.Get("Content-Type") != otlpContentType ||
		len(r.Header.Values("Authorization")) != 0 || len(r.Header.Values("Traceparent")) != 0 ||
		len(r.Header.Values("Tracestate")) != 0 || len(r.Header.Values("Baggage")) != 0 {
		t.Error(invalid)
		http.Error(w, invalid, http.StatusBadRequest)
		return false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil || proto.Unmarshal(body, batch) != nil {
		t.Error(invalid)
		http.Error(w, invalid, http.StatusBadRequest)
		return false
	}
	for _, canary := range []string{"synthetic-private", "127.0.0.1", "site.invalid"} {
		if bytes.Contains(body, []byte(canary)) {
			t.Error("OTLP body contained a private canary")
			http.Error(w, invalid, http.StatusBadRequest)
			return false
		}
	}
	return true
}

func acceptOTLP(w http.ResponseWriter) {
	w.Header().Set("Content-Type", otlpContentType)
	w.WriteHeader(http.StatusOK)
}

func otlpAttributesMatch(attrs []*commonpb.KeyValue, want map[string]any) bool {
	got := make(map[string]any, len(attrs))
	for _, attr := range attrs {
		if _, duplicate := got[attr.GetKey()]; duplicate {
			return false
		}
		switch value := attr.GetValue().GetValue().(type) {
		case *commonpb.AnyValue_StringValue:
			got[attr.GetKey()] = value.StringValue
		case *commonpb.AnyValue_IntValue:
			got[attr.GetKey()] = value.IntValue
		default:
			return false
		}
	}
	return reflect.DeepEqual(got, want)
}

func TestOTLPHistory(t *testing.T) {
	for _, mode := range []string{"accept", "reject"} {
		t.Run(mode, func(t *testing.T) {
			runOTLPHistory(t, mode == "reject")
		})
	}
}

func runOTLPHistory(t *testing.T, reject bool) {
	t.Helper()
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal("could not load synthetic snapshot")
	}
	var mu sync.Mutex
	var batches []*collectortracepb.ExportTraceServiceRequest
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if batch := readOTLP(t, w, r); batch != nil {
			mu.Lock()
			batches = append(batches, batch)
			mu.Unlock()
			if reject {
				http.Error(w, "synthetic-private", http.StatusBadRequest)
				return
			}
			acceptOTLP(w)
		}
	}))
	defer receiver.Close()
	tracer, shutdown, err := telemetry.NewTracer(localExporter(t, receiver, false))
	if err != nil {
		t.Fatal("local tracer init failed")
	}
	signals, err := NewSignals(tracer, noop.NewMeterProvider().Meter("test"))
	if err != nil {
		_ = shutdown()
		t.Fatal("local signals init failed")
	}
	var calls atomic.Int32
	opts := Options{
		Signals: signals.WithTrustedHistoryParent(),
		History: func(context.Context, string) ([]history.Entry, error) {
			calls.Add(1)
			return nil, errors.New("synthetic-private")
		},
	}
	app := httptest.NewServer(lifecycle(routes(s, opts), slog.New(slog.NewJSONHandler(io.Discard, nil)), 2*time.Second, &limiter{}, opts.Signals))
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "../../../tests/otlp-loopback.mjs", app.URL, receiver.URL, strconv.FormatBool(reject))
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	err = cmd.Run()
	app.Close()
	shutdownErr := shutdown()
	for _, canary := range []string{"synthetic-private", "127.0.0.1", "site.invalid"} {
		if bytes.Contains(diagnostics.Bytes(), []byte(canary)) {
			t.Fatal("Node OTLP diagnostics exposed a private canary")
		}
	}
	if err != nil {
		t.Fatal("Node OTLP loopback fixture failed")
	}
	if shutdownErr != nil {
		t.Fatal("Go tracer shutdown failed")
	}
	if calls.Load() != 1 {
		t.Fatal("expected exactly one history reader call")
	}
	mu.Lock()
	received := slices.Clone(batches)
	mu.Unlock()
	spans, edges := assertOTLPHistoryChain(t, received)
	t.Logf("HTTP 200 fallback | reads=%d | decoded spans=%d | verified parent edges=%d | receiver rejected=%t",
		calls.Load(), spans, edges, reject)
}

func assertOTLPHistoryChain(t *testing.T, batches []*collectortracepb.ExportTraceServiceRequest) (int, int) {
	t.Helper()
	const adapterRoute = "/api/observatory/[slug]/history"
	names := []string{"GET " + adapterRoute, "GET", "GET " + historyRoute, "history.read"}
	type spanRole struct {
		service, scope string
		kind           tracepb.Span_SpanKind
		status         tracepb.Status_StatusCode
		attrs          map[string]any
	}
	roles := map[string]spanRole{
		names[0]: {"portfolio-app", "portfolio/history", tracepb.Span_SPAN_KIND_SERVER, tracepb.Status_STATUS_CODE_UNSET, map[string]any{
			"http.request.method": "GET", "http.route": adapterRoute, "http.response.status_code": int64(200), "portfolio.history.outcome": "unavailable",
		}},
		names[1]: {"portfolio-app", "portfolio/history", tracepb.Span_SPAN_KIND_CLIENT, tracepb.Status_STATUS_CODE_UNSET, map[string]any{
			"http.request.method": "GET", "http.response.status_code": int64(200), "portfolio.history.outcome": "unavailable",
		}},
		names[2]: {"portfolio-api", "portfolio/api", tracepb.Span_SPAN_KIND_SERVER, tracepb.Status_STATUS_CODE_UNSET, map[string]any{
			"http.request.method": "GET", "http.route": historyRoute, "http.response.status_code": int64(200),
			"portfolio.request.outcome": "success", "portfolio.history.outcome": "reader_error",
		}},
		names[3]: {"portfolio-api", "portfolio/api", tracepb.Span_SPAN_KIND_INTERNAL, tracepb.Status_STATUS_CODE_ERROR, map[string]any{
			"portfolio.history.outcome": "reader_error",
		}},
	}
	byName := make(map[string]*tracepb.Span)
	seenIDs := make(map[trace.SpanID]bool)
	for _, batch := range batches {
		if len(batch.GetResourceSpans()) == 0 {
			t.Fatal("OTLP batch had no resources")
		}
		for _, resource := range batch.GetResourceSpans() {
			if len(resource.GetScopeSpans()) == 0 {
				t.Fatal("OTLP resource had no scopes")
			}
			for _, scope := range resource.GetScopeSpans() {
				if len(scope.GetSpans()) == 0 {
					t.Fatal("OTLP scope had no spans")
				}
				for _, span := range scope.GetSpans() {
					role, ok := roles[span.GetName()]
					if !ok || byName[span.GetName()] != nil || span.GetKind() != role.kind {
						t.Fatal("unexpected or duplicate OTLP span role")
					}
					if resource.GetSchemaUrl() != "" || scope.GetSchemaUrl() != "" || scope.GetScope().GetVersion() != "" ||
						scope.GetScope().GetName() != role.scope || len(scope.GetScope().GetAttributes()) != 0 ||
						!otlpAttributesMatch(resource.GetResource().GetAttributes(), map[string]any{"service.name": role.service}) {
						t.Fatal("unexpected OTLP resource or scope")
					}
					if !otlpAttributesMatch(span.GetAttributes(), role.attrs) || span.GetStatus().GetCode() != role.status ||
						span.GetStatus().GetMessage() != "" || len(span.GetEvents()) != 0 || len(span.GetLinks()) != 0 || span.GetTraceState() != "" {
						t.Fatal("unexpected OTLP span data")
					}
					if len(span.GetTraceId()) != 16 || !trace.TraceID(span.GetTraceId()).IsValid() || len(span.GetSpanId()) != 8 {
						t.Fatal("invalid OTLP span identity")
					}
					id := trace.SpanID(span.GetSpanId())
					if !id.IsValid() || seenIDs[id] {
						t.Fatal("invalid or reused OTLP span ID")
					}
					seenIDs[id] = true
					byName[span.GetName()] = span
				}
			}
		}
	}
	if len(byName) != len(names) {
		t.Fatal("expected four decoded OTLP spans")
	}
	root := byName[names[0]]
	if len(root.GetParentSpanId()) != 0 {
		t.Fatal("Node server was not a root span")
	}
	for i, name := range names[1:] {
		span := byName[name]
		if !bytes.Equal(span.GetTraceId(), root.GetTraceId()) || !bytes.Equal(span.GetParentSpanId(), byName[names[i]].GetSpanId()) {
			t.Fatal("OTLP parent chain is not linked")
		}
	}
	return len(byName), len(names) - 1
}
