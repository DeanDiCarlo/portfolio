package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/DeanDiCarlo/portfolio/generated"
	"github.com/DeanDiCarlo/portfolio/go/internal/history"
	"go.opentelemetry.io/otel/trace"
)

const testSyntheticParent = "00-10000000000000000000000000000000-2000000000000000-01"

func assertSyntheticIsolation(t *testing.T, r *http.Request, wantParent string) {
	t.Helper()
	for name := range r.Header {
		switch strings.ToLower(name) {
		case "x-portfolio-synthetic", "x-portfolio-synthetic-upstream", "tracestate", "baggage":
			t.Errorf("forwarded header %s", name)
		}
	}
	values := r.Header.Values(traceparentHeader)
	if (wantParent == "" && len(values) != 0) ||
		(wantParent != "" && (len(values) != 1 || values[0] != wantParent)) ||
		trace.SpanContextFromContext(r.Context()).IsValid() {
		t.Error("unexpected trace context")
	}
	if r.Header.Get("Accept") != "application/json" {
		t.Error("lost ordinary request header")
	}
}

func syntheticTestRequest(ctx context.Context, method, target, token string) *http.Request {
	inherited := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: trace.TraceID{3}, SpanID: trace.SpanID{3}, Remote: true,
	})
	r := httptest.NewRequestWithContext(trace.ContextWithRemoteSpanContext(ctx, inherited), method, target, nil)
	r.Header.Set("Accept", "application/json")
	r.Header.Set(syntheticRequestHeader, "synthetic-canary")
	r.Header.Set(syntheticUpstreamHeader, token)
	r.Header.Set(traceparentHeader, testSyntheticParent)
	r.Header.Set("Tracestate", "vendor=canary")
	r.Header.Set("Baggage", "visitor=canary")
	return r
}

func TestSyntheticHistoryGate(t *testing.T) {
	token := strings.Repeat("a", 64)
	for _, tc := range []struct {
		name   string
		change func(*http.Request)
	}{
		{"authorized", nil},
		{"forged context alone", func(r *http.Request) { r.Header.Del(syntheticUpstreamHeader) }},
		{"wrong token", func(r *http.Request) { r.Header.Set(syntheticUpstreamHeader, strings.Repeat("b", 64)) }},
		{"duplicate credential", func(r *http.Request) { r.Header.Add(syntheticUpstreamHeader, token) }},
		{"mixed-case duplicate credential", func(r *http.Request) { r.Header["x-portfolio-synthetic-upstream"] = []string{token} }},
		{"combined credential", func(r *http.Request) { r.Header.Set(syntheticUpstreamHeader, token+","+token) }},
		{"missing traceparent", func(r *http.Request) { r.Header.Del(traceparentHeader) }},
		{"duplicate traceparent", func(r *http.Request) { r.Header.Add(traceparentHeader, testSyntheticParent) }},
		{"mixed-case duplicate traceparent", func(r *http.Request) { r.Header["traceparent"] = []string{testSyntheticParent} }},
		{"combined traceparent", func(r *http.Request) { r.Header.Set(traceparentHeader, testSyntheticParent+","+testSyntheticParent) }},
		{"zero trace ID", func(r *http.Request) {
			r.Header.Set(traceparentHeader, "00-00000000000000000000000000000000-2000000000000000-01")
		}},
		{"zero span ID", func(r *http.Request) {
			r.Header.Set(traceparentHeader, "00-10000000000000000000000000000000-0000000000000000-01")
		}},
		{"malformed traceparent", func(r *http.Request) { r.Header.Set(traceparentHeader, testSyntheticParent+"-extra") }},
		{"wrong method", func(r *http.Request) { r.Method = http.MethodHead }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := syntheticTestRequest(t.Context(), http.MethodGet, syntheticHistoryPath, token)
			if tc.change != nil {
				tc.change(r)
			}
			w := httptest.NewRecorder()
			testSyntheticDispatch(t, "preview", token).ServeHTTP(w, r)
			want := "ordinary"
			if tc.change == nil {
				want = "synthetic"
			}
			if w.Body.String() != want || w.Code != http.StatusOK {
				t.Fatalf("expected %s handler, got %d %q", want, w.Code, w.Body.String())
			}
			if r.Header.Get(syntheticRequestHeader) != "synthetic-canary" {
				t.Fatal("dispatch mutated the original request")
			}
		})
	}
}

func testSyntheticDispatch(t *testing.T, environment, token string) http.Handler {
	t.Helper()
	ordinary := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertSyntheticIsolation(t, r, "")
		w.Write([]byte("ordinary"))
	})
	synthetic := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assertSyntheticIsolation(t, r, testSyntheticParent)
		w.Write([]byte("synthetic"))
	})
	return WithSyntheticHistory(ordinary, synthetic, environment, token)
}

func TestSyntheticHistoryRequiresCanonicalTarget(t *testing.T) {
	token := strings.Repeat("a", 64)
	h := testSyntheticDispatch(t, "preview", token)
	for _, target := range []string{
		syntheticHistoryPath + "?",
		syntheticHistoryPath + "?flag=1",
		syntheticHistoryPath + "/",
		"http://preview.example" + syntheticHistoryPath,
		"/api/v1/projects/%70ortfolio/history",
		"/api/v1/projects/portfolio%2Fhistory",
		"/api/v1/projects//portfolio/history",
		"/api/v1/projects/./portfolio/history",
		"/api/v1/projects/zeta/../portfolio/history",
		"/api/v1/projects/zeta/history",
	} {
		t.Run(target, func(t *testing.T) {
			w := httptest.NewRecorder()
			h.ServeHTTP(w, syntheticTestRequest(t.Context(), http.MethodGet, target, token))
			if w.Body.String() != "ordinary" {
				t.Fatal("noncanonical target reached synthetic handler")
			}
		})
	}
}

func TestSyntheticHistoryRequiresExplicitConfiguration(t *testing.T) {
	token := strings.Repeat("a", 64)
	for _, tc := range []struct{ environment, token string }{
		{"", token}, {"production", token}, {"Preview", token}, {"preview ", token},
		{"preview", ""}, {"preview", token[:63]}, {"preview", strings.ToUpper(token)},
	} {
		w := httptest.NewRecorder()
		r := syntheticTestRequest(t.Context(), http.MethodGet, syntheticHistoryPath, tc.token)
		testSyntheticDispatch(t, tc.environment, tc.token).ServeHTTP(w, r)
		if w.Body.String() != "ordinary" {
			t.Fatal("invalid configuration enabled synthetic handling")
		}
	}
}

func TestSyntheticHistoryConcurrentReads(t *testing.T) {
	token := strings.Repeat("a", 64)
	h := testSyntheticDispatch(t, "preview", token)
	for i := range 24 {
		t.Run("request", func(t *testing.T) {
			t.Parallel()
			r := syntheticTestRequest(t.Context(), http.MethodGet, syntheticHistoryPath, token)
			want := "synthetic"
			if i%2 == 0 {
				r.Header.Del(syntheticUpstreamHeader)
				want = "ordinary"
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Body.String() != want {
				t.Fatalf("expected %s handler, got %q", want, w.Body.String())
			}
		})
	}
}

func TestSyntheticHistoryAPITrace(t *testing.T) {
	token := strings.Repeat("a", 64)
	snapshot, err := LoadSnapshot(strings.NewReader(generated.Snapshot))
	if err != nil {
		t.Fatal(err)
	}
	f := newTestSignals(t)
	reader := func(context.Context, string) ([]history.Entry, error) { return []history.Entry{}, nil }
	ordinary := NewHandlerWithOptions(snapshot, Options{History: reader})
	synthetic := NewHandlerWithOptions(snapshot, Options{History: reader, Signals: f.signals.WithTrustedHistoryParent()})
	h := WithSyntheticHistory(ordinary, synthetic, "preview", token)

	for _, credential := range []string{"", token} {
		r := syntheticTestRequest(t.Context(), http.MethodGet, syntheticHistoryPath, credential)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected history response status %d", w.Code)
		}
		assertJSON(t, w.Body.Bytes(), `{"slug":"portfolio","status":"available","history":[]}`)
		if credential == "" && len(f.recorder.Ended()) != 0 {
			t.Fatal("ordinary request produced telemetry")
		}
	}
	spans := f.recorder.Ended()
	if len(spans) != 2 {
		t.Fatalf("expected one server span and one reader span, got %d spans", len(spans))
	}
	read, server := spans[0], spans[1]
	parent := server.Parent()
	if server.SpanKind() != trace.SpanKindServer || !parent.IsRemote() ||
		parent.TraceID() != (trace.TraceID{0x10}) || parent.SpanID() != (trace.SpanID{0x20}) ||
		read.Name() != "history.read" || read.Parent().SpanID() != server.SpanContext().SpanID() {
		t.Fatal("synthetic history trace did not continue the Node parent")
	}
}
