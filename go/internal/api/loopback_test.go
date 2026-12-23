//go:build integration

package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DeanDiCarlo/portfolio/go/internal/history"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

func TestHistoryTraceLoopback(t *testing.T) {
	t.Run("synthetic handoff", testSyntheticHandoff)
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal("could not load synthetic snapshot")
	}
	f := newTestSignals(t, sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.AlwaysSample())))
	opts := Options{
		Signals: f.signals.WithTrustedHistoryParent(),
		History: func(_ context.Context, slug string) ([]history.Entry, error) {
			if slug == "zeta" {
				return nil, nil
			}
			return nil, errors.New("synthetic-private")
		},
	}
	h := lifecycle(routes(s, opts), slog.New(slog.NewJSONHandler(io.Discard, nil)), 2*time.Second, &limiter{}, opts.Signals)
	var mu sync.Mutex
	var hops []trace.SpanContext
	unsafeHop := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		values := r.Header.Values("Traceparent")
		var parent trace.SpanContext
		if len(values) == 1 {
			ctx := propagation.TraceContext{}.Extract(context.Background(), propagation.MapCarrier{"traceparent": values[0]})
			parent = trace.SpanContextFromContext(ctx)
		}
		mu.Lock()
		unsafeHop = unsafeHop || !parent.IsValid() || len(r.Header.Values("Tracestate")) != 0 ||
			len(r.Header.Values("Baggage")) != 0 || len(r.Header.Values("Authorization")) != 0
		hops = append(hops, parent)
		mu.Unlock()
		h.ServeHTTP(w, r)
	}))
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	output, err := exec.CommandContext(ctx, "node", "../../../tests/history-loopback.mjs", server.URL).Output()
	server.Close()
	if ctx.Err() == context.DeadlineExceeded {
		t.Fatal("Node history loopback fixture exceeded its deadline")
	}
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			switch phase := string(e.Stderr); phase {
			case "setup", "adapter response", "span validation", "parentage and attributes":
				t.Fatalf("Node loopback failed: %s", phase)
			}
		}
		t.Fatal("Node history loopback fixture failed")
	}
	var edges []struct {
		Trace   string `json:"trace"`
		Client  string `json:"client"`
		Outcome string `json:"outcome"`
	}
	if json.Unmarshal(output, &edges) != nil || len(edges) != 2 {
		t.Fatal("expected two sampled Node client edges")
	}
	if len(hops) != 3 || unsafeHop {
		t.Fatal("expected three private requests with a single valid traceparent and no private visitor headers")
	}

	sampled := make(map[trace.TraceID]trace.SpanID)
	unsampled := 0
	for _, parent := range hops {
		if !parent.IsSampled() {
			unsampled++
			continue
		}
		if _, exists := sampled[parent.TraceID()]; exists {
			t.Fatal("sampled requests shared a trace")
		}
		sampled[parent.TraceID()] = parent.SpanID()
	}
	if len(sampled) != 2 || unsampled != 1 {
		t.Fatal("expected two sampled requests and one unsampled request")
	}
	hist, ok := f.metrics(t)[httpDurationMetric].Data.(metricdata.Histogram[float64])
	if !ok || len(hist.DataPoints) != 1 || hist.DataPoints[0].Count != uint64(len(hops)) {
		t.Fatal("HTTP histogram did not include all three requests")
	}

	servers := make(map[trace.TraceID]sdktrace.ReadOnlySpan)
	reads := make(map[trace.TraceID]sdktrace.ReadOnlySpan)
	spans := f.recorder.Ended()
	if len(spans) != 4 {
		t.Fatal("expected exactly four sampled Go spans")
	}
	for _, span := range spans {
		if len(span.Events()) != 0 || len(span.Links()) != 0 {
			t.Fatal("Go span unexpectedly carried events or links")
		}
		id := span.SpanContext().TraceID()
		switch {
		case span.SpanKind() == trace.SpanKindServer && span.Name() == "GET "+historyRoute:
			servers[id] = span
		case span.SpanKind() == trace.SpanKindInternal && span.Name() == "history.read":
			reads[id] = span
		default:
			t.Fatal("unexpected Go span role")
		}
	}
	if len(servers) != 2 || len(reads) != 2 {
		t.Fatal("expected one server span and one history child per sampled trace")
	}
	outcomes := map[string]string{"available": "available", "unavailable": "reader_error"}
	seen := make(map[trace.TraceID]bool)
	for _, edge := range edges {
		traceID, traceErr := trace.TraceIDFromHex(edge.Trace)
		clientID, clientErr := trace.SpanIDFromHex(edge.Client)
		want, known := outcomes[edge.Outcome]
		if traceErr != nil || clientErr != nil || !known || seen[traceID] || sampled[traceID] != clientID {
			t.Fatal("Node edges did not match the distinct sampled requests")
		}
		seen[traceID] = true
		delete(outcomes, edge.Outcome)
		serverSpan, readSpan := servers[traceID], reads[traceID]
		if serverSpan == nil || readSpan == nil {
			t.Fatal("missing expected Go spans for a sampled request")
		}
		parent := serverSpan.Parent()
		if !parent.IsRemote() || !parent.IsSampled() || parent.TraceID() != traceID || parent.SpanID() != clientID {
			t.Fatal("Go server did not continue the Node client trace")
		}
		if parent := readSpan.Parent(); parent.IsRemote() || parent.TraceID() != traceID ||
			parent.SpanID() != serverSpan.SpanContext().SpanID() {
			t.Fatal("Go history read was not a child of the Go server span")
		}
		for _, span := range []sdktrace.ReadOnlySpan{serverSpan, readSpan} {
			matches := false
			for _, attr := range span.Attributes() {
				if attr.Key == "portfolio.history.outcome" && attr.Value.AsString() == want {
					matches = true
				}
			}
			if !matches {
				t.Fatal("Go history outcome did not match the Node result")
			}
		}
		t.Logf("HTTP 200 | adapter=%s | Go history=%s | Node server -> Node client -> Go server -> history.read", edge.Outcome, want)
	}
	t.Logf("Checked %d HTTP measurements: %d sampled Node client-to-Go server edges, %d Go history children, and %d unsampled request.",
		hist.DataPoints[0].Count, len(seen), len(reads), unsampled)
}

func testSyntheticHandoff(t *testing.T) {
	var mu sync.Mutex
	var visits []string
	handler := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get(syntheticRequestHeader) != "" || r.Header.Get(syntheticUpstreamHeader) != "" ||
				(r.Header.Get(traceparentHeader) != "") != (name == "synthetic") {
				t.Error("unexpected credential or trace context at handler")
			}
			mu.Lock()
			visits = append(visits, name)
			mu.Unlock()
			w.Header().Set("Content-Type", "application/json")
			io.WriteString(w, `{"slug":"portfolio","status":"available","history":[]}`)
		}
	}
	server := httptest.NewServer(WithSyntheticHistory(handler("ordinary"), handler("synthetic"), "preview", strings.Repeat("b", 64)))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if err := exec.CommandContext(ctx, "node", "../../../tests/synthetic-handoff.mjs", server.URL).Run(); err != nil {
		t.Fatal("synthetic handoff fixture failed", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(visits, ",") != "ordinary,synthetic,ordinary" {
		t.Fatal("expected only the request with both credentials to select synthetic handling")
	}
}
