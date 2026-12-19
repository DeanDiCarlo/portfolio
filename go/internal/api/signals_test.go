package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DeanDiCarlo/portfolio/go/internal/history"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

const (
	httpDurationMetric    = "http.server.request.duration"
	historyDurationMetric = "portfolio.history.read.duration"
	historyResultsMetric  = "portfolio.history.results"
	historyRoute          = "/api/v1/projects/{slug}/history"
)

type signalFixture struct {
	signals  *Signals
	recorder *tracetest.SpanRecorder
	reader   *sdkmetric.ManualReader
}

func newTestSignals(t *testing.T, opts ...sdktrace.TracerProviderOption) signalFixture {
	t.Helper()
	recorder := tracetest.NewSpanRecorder()
	defaults := []sdktrace.TracerProviderOption{sdktrace.WithSampler(sdktrace.AlwaysSample()), sdktrace.WithSpanProcessor(recorder)}
	tp := sdktrace.NewTracerProvider(append(defaults, opts...)...)
	reader := sdkmetric.NewManualReader()
	mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader), sdkmetric.WithExemplarFilter(exemplar.AlwaysOffFilter))
	for _, shutdown := range []func(context.Context) error{tp.Shutdown, mp.Shutdown} {
		t.Cleanup(func() {
			if err := shutdown(context.Background()); err != nil {
				t.Error(err)
			}
		})
	}
	signals, err := NewSignals(tp.Tracer("test"), mp.Meter("test"))
	if err != nil {
		t.Fatal(err)
	}
	return signalFixture{signals, recorder, reader}
}

func (f signalFixture) metrics(t *testing.T) map[string]metricdata.Metrics {
	t.Helper()
	var data metricdata.ResourceMetrics
	if err := f.reader.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	metrics := make(map[string]metricdata.Metrics)
	for _, scope := range data.ScopeMetrics {
		for _, measurement := range scope.Metrics {
			metrics[measurement.Name] = measurement
		}
	}
	return metrics
}

type httpObservation struct {
	name, method, route, outcome string
	status                       int
}

func (want httpObservation) attributes() []attribute.KeyValue {
	attrs := []attribute.KeyValue{
		attribute.String("http.request.method", want.method),
		attribute.Int("http.response.status_code", want.status),
		attribute.String("portfolio.request.outcome", want.outcome),
	}
	if want.route != "" {
		attrs = append(attrs, attribute.String("http.route", want.route))
	}
	if want.status >= 500 {
		attrs = append(attrs, attribute.String("error.type", strconv.Itoa(want.status)))
	}
	return attrs
}

func assertHistogram(t *testing.T, measurement metricdata.Metrics, attrs []attribute.KeyValue, elapsed time.Duration) {
	t.Helper()
	hist, ok := measurement.Data.(metricdata.Histogram[float64])
	if !ok || measurement.Unit != "s" || len(hist.DataPoints) != 1 {
		t.Fatalf("want one histogram point in seconds, got %+v", measurement)
	}
	point := hist.DataPoints[0]
	set := attribute.NewSet(attrs...)
	if point.Count != 1 || !point.Attributes.Equals(&set) || len(point.Exemplars) != 0 ||
		point.Sum <= 0 || (elapsed > 0 && point.Sum != elapsed.Seconds()) {
		t.Fatalf("%s point=%+v, want labels %v, count 1, duration %v and no exemplars",
			measurement.Name, point, set, elapsed)
	}
}

func assertSignalSpan(t *testing.T, span sdktrace.ReadOnlySpan, name string, status codes.Code, attrs []attribute.KeyValue) {
	t.Helper()
	got, want := attribute.NewSet(span.Attributes()...), attribute.NewSet(attrs...)
	if span.Name() != name || span.Status() != (sdktrace.Status{Code: status}) ||
		len(span.Events()) != 0 || len(span.Links()) != 0 ||
		!span.SpanContext().IsValid() || !span.SpanContext().IsSampled() || !got.Equals(&want) {
		t.Fatalf("span=%q status=%+v attributes=%v events=%d links=%d; want %q %v %v with no events or links",
			span.Name(), span.Status(), got, len(span.Events()), len(span.Links()), name, status, want)
	}
}

func (f signalFixture) assertHTTP(t *testing.T, want httpObservation, historyOutcome string) (sdktrace.ReadOnlySpan, map[string]metricdata.Metrics) {
	t.Helper()
	metrics := f.metrics(t)
	ended := f.recorder.Ended()
	var server sdktrace.ReadOnlySpan
	for _, span := range ended {
		if span.SpanKind() == trace.SpanKindServer {
			if server != nil {
				t.Fatal("multiple terminal HTTP spans")
			}
			server = span
		}
	}
	if server == nil || server.Parent().IsValid() {
		t.Fatal("expected a terminal root server span")
	}
	attrs := want.attributes()
	assertHistogram(t, metrics[httpDurationMetric], attrs, server.EndTime().Sub(server.StartTime()))
	status := codes.Unset
	if want.status >= 500 {
		status = codes.Error
	}
	if historyOutcome != "" {
		attrs = append(attrs, attribute.String("portfolio.history.outcome", historyOutcome))
	} else if len(ended) != 1 || len(metrics) != 1 {
		t.Fatalf("got %d spans and %d metrics, want only one HTTP span and metric", len(ended), len(metrics))
	}
	assertSignalSpan(t, server, want.name, status, attrs)
	return server, metrics
}

func (f signalFixture) assertHistory(t *testing.T, want httpObservation, outcome string, read bool) {
	t.Helper()
	server, metrics := f.assertHTTP(t, want, outcome)
	attrs := []attribute.KeyValue{attribute.String("portfolio.history.outcome", outcome)}
	assertHistoryCount(t, metrics[historyResultsMetric], attrs)
	ended := f.recorder.Ended()
	if !read {
		if len(ended) != 1 || len(metrics) != 2 {
			t.Fatalf("unconfigured history emitted extra signals: %d spans, %d metrics", len(ended), len(metrics))
		}
		return
	}
	if len(ended) != 2 || len(metrics) != 3 {
		t.Fatalf("history read emitted %d spans, %d metrics; want 2 spans, 3 metrics", len(ended), len(metrics))
	}
	child := ended[0]
	if child.SpanKind() != trace.SpanKindInternal ||
		child.Parent().SpanID() != server.SpanContext().SpanID() ||
		child.SpanContext().TraceID() != server.SpanContext().TraceID() {
		t.Fatal("history read was not a child of the HTTP span")
	}
	status := codes.Unset
	if outcome != "available" {
		status = codes.Error
	}
	assertSignalSpan(t, child, "history.read", status, attrs)
	assertHistogram(t, metrics[historyDurationMetric], attrs, child.EndTime().Sub(child.StartTime()))
}

func assertHistoryCount(t *testing.T, measurement metricdata.Metrics, attrs []attribute.KeyValue) {
	t.Helper()
	counter, ok := measurement.Data.(metricdata.Sum[int64])
	if !ok || !counter.IsMonotonic || len(counter.DataPoints) != 1 {
		t.Fatalf("want one history result counter point, got %+v", measurement)
	}
	point := counter.DataPoints[0]
	set := attribute.NewSet(attrs...)
	if point.Value != 1 || !point.Attributes.Equals(&set) || len(point.Exemplars) != 0 {
		t.Fatalf("history results point=%+v, want labels %v, count 1 and no exemplars", point, set)
	}
}

func TestHTTPSignals(t *testing.T) {
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	const project = "/api/v1/projects/{slug}"
	for _, tc := range []struct {
		method, path string
		want         httpObservation
	}{
		{"GET", "/api/v1/projects/zeta", httpObservation{"GET " + project, "GET", project, "success", 200}},
		{"HEAD", "/api/v1/projects/zeta", httpObservation{"HEAD " + project, "HEAD", project, "success", 304}},
		{"GET", "/api/v1/projects/synthetic-slug/history", httpObservation{"GET " + historyRoute, "GET", historyRoute, "client_error", 404}},
		{"GET", "/synthetic-path", httpObservation{"GET", "GET", "", "client_error", 404}},
		{"SYNTHETICMETHOD", "/api/v1/projects/zeta/history", httpObservation{"HTTP " + historyRoute, "_OTHER", historyRoute, "client_error", 405}},
		{"GET", "/api/v1/projects/zeta", httpObservation{"GET " + project, "GET", project, "rate_limited", 429}},
	} {
		t.Run(tc.want.outcome+"/"+strconv.Itoa(tc.want.status)+"/"+tc.path, func(t *testing.T) {
			f := newTestSignals(t)
			limit := &limiter{}
			if tc.want.status == 429 {
				limit = &limiter{initialized: true, last: time.Now().Add(time.Hour)}
			}
			opts := Options{Signals: f.signals, History: func(context.Context, string) ([]history.Entry, error) {
				t.Error("unexpected history read")
				return nil, nil
			}}
			h := lifecycle(routes(s, opts), slog.New(slog.NewTextHandler(io.Discard, nil)), time.Second, limit, f.signals)
			inherited := trace.NewSpanContext(trace.SpanContextConfig{
				TraceID: trace.TraceID{1}, SpanID: trace.SpanID{1}, TraceFlags: trace.FlagsSampled, Remote: true,
			})
			headerTrace := trace.TraceID{2}
			ctx := trace.ContextWithRemoteSpanContext(t.Context(), inherited)
			r := httptest.NewRequestWithContext(ctx, tc.method, tc.path+"?test=synthetic-query", nil)
			r.Header.Set("Traceparent", "00-"+headerTrace.String()+"-0200000000000000-01")
			r.Header.Set("Tracestate", "vendor=synthetic-state")
			r.Header.Set("User-Agent", "synthetic-agent")
			if tc.want.status == 304 {
				r.Header.Set("If-None-Match", "*")
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != tc.want.status || w.Header().Get("Traceparent") != "" {
				t.Fatalf("response status=%d traceparent=%q", w.Code, w.Header().Get("Traceparent"))
			}
			server, _ := f.assertHTTP(t, tc.want, "")
			if sc := server.SpanContext(); sc.TraceID() == inherited.TraceID() ||
				sc.TraceID() == headerTrace || sc.TraceState().Len() != 0 {
				t.Fatal("server span inherited request trace context")
			}
		})
	}
}

func TestTrustedHistoryParent(t *testing.T) {
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	forged := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: trace.TraceID{1}, SpanID: trace.SpanID{1}, TraceFlags: trace.FlagsSampled, Remote: true,
	})
	headerTrace, headerSpan := trace.TraceID{2}, trace.SpanID{2}
	header := "00-" + headerTrace.String() + "-" + headerSpan.String() + "-01"
	const historyPath = "/api/v1/projects/zeta/history"
	const unavailable = `{"slug":"zeta","status":"unavailable","history":null}`
	for _, tc := range []struct {
		name, method, path string
		headers            []string
		body               string
		continues          bool
	}{
		{"missing", "GET", historyPath, nil, unavailable, false},
		{"malformed", "GET", historyPath, []string{"invalid"}, unavailable, false},
		{"duplicate", "GET", historyPath, []string{header, header}, unavailable, false},
		{"other route", "GET", "/api/v1/health", []string{header}, `{"status":"ready"}`, false},
		{"wrong method", "HEAD", historyPath, []string{header}, "", false},
		{"trusted history", "GET", historyPath, []string{header}, unavailable, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTestSignals(t, sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.AlwaysSample())))
			opts := Options{Signals: f.signals.WithTrustedHistoryParent()}
			h := lifecycle(routes(s, opts), slog.New(slog.NewTextHandler(io.Discard, nil)), time.Second, &limiter{}, opts.Signals)
			ctx := trace.ContextWithRemoteSpanContext(t.Context(), forged)
			r := httptest.NewRequestWithContext(ctx, tc.method, tc.path, nil)
			for _, value := range tc.headers {
				r.Header.Add("Traceparent", value)
			}
			r.Header.Set("Tracestate", "synthetic=private")
			r.Header.Set("Baggage", "synthetic=visitor")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusOK {
				t.Fatalf("response status=%d", w.Code)
			}
			if tc.body != "" {
				assertJSON(t, w.Body.Bytes(), tc.body)
			} else if w.Body.Len() != 0 {
				t.Fatal("HEAD returned a body")
			}
			spans := f.recorder.Ended()
			if len(spans) != 1 || spans[0].SpanKind() != trace.SpanKindServer {
				t.Fatal("expected a single server span")
			}
			sc, parent := spans[0].SpanContext(), spans[0].Parent()
			if sc.TraceState().Len() != 0 || parent.TraceState().Len() != 0 {
				t.Fatal("tracestate crossed the trust boundary")
			}
			if tc.continues {
				if !parent.IsRemote() || !parent.IsSampled() || parent.SpanID() != headerSpan ||
					parent.TraceID() != headerTrace || sc.TraceID() != headerTrace {
					t.Fatal("server span did not continue the trusted traceparent")
				}
			} else if parent.IsValid() || sc.TraceID() == forged.TraceID() || sc.TraceID() == headerTrace {
				t.Fatal("server span accepted an untrusted parent")
			}
		})
	}
}

func TestRequestLogCorrelation(t *testing.T) {
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		sampler sdktrace.Sampler
	}{
		{"sampled", sdktrace.AlwaysSample()},
		{"unsampled", sdktrace.NeverSample()},
		{"noop", sdktrace.AlwaysSample()},
		{"disabled", sdktrace.AlwaysSample()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newTestSignals(t, sdktrace.WithSampler(tc.sampler))
			opts := Options{Signals: f.signals, History: func(context.Context, string) ([]history.Entry, error) {
				return nil, errors.New("synthetic-private-error")
			}}
			switch tc.name {
			case "noop":
				f.signals.tracer = noop.NewTracerProvider().Tracer("test")
			case "disabled":
				opts.Signals = nil
			}
			var logs bytes.Buffer
			h := lifecycle(routes(s, opts), slog.New(slog.NewJSONHandler(&logs, nil)), time.Second, &limiter{}, opts.Signals)
			inherited := trace.NewSpanContext(trace.SpanContextConfig{
				TraceID: trace.TraceID{1}, SpanID: trace.SpanID{1}, TraceFlags: trace.FlagsSampled, Remote: true,
			})
			headerTrace, headerSpan := trace.TraceID{2}, trace.SpanID{2}
			ctx := trace.ContextWithRemoteSpanContext(t.Context(), inherited)
			r := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/projects/zeta/history?test=synthetic-query", nil)
			r.Header.Set("Traceparent", "00-"+headerTrace.String()+"-"+headerSpan.String()+"-01")
			r.Header.Set("Tracestate", "vendor=synthetic-state")
			r.Header.Set("User-Agent", "synthetic-agent")
			r.Header.Set("X-Request-ID", "synthetic-injected-id")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != http.StatusOK {
				t.Fatalf("response status=%d", w.Code)
			}
			assertJSON(t, w.Body.Bytes(), `{"slug":"zeta","status":"unavailable","history":null}`)

			if raw := logs.String(); strings.Contains(raw, "synthetic-") || strings.Contains(raw, "zeta") {
				t.Fatal("terminal log exposed request or history data")
			}
			dec := json.NewDecoder(bytes.NewReader(logs.Bytes()))
			entry := readLog(t, dec)
			assertEndOfLog(t, dec)
			if entry.RequestID == "" || entry.RequestID != w.Header().Get("X-Request-ID") ||
				entry.Method != "GET" || entry.Route != historyRoute || entry.Status != w.Code || entry.Outcome != "success" {
				t.Fatalf("unexpected terminal log: %+v", entry)
			}

			wantFields := []string{"time", "level", "msg", "request_id", "method", "route", "status", "duration_ms", "outcome"}
			privateIDs := []string{inherited.TraceID().String(), inherited.SpanID().String(), headerTrace.String(), headerSpan.String()}
			if tc.name == "sampled" {
				wantFields = append(wantFields, "trace_id", "span_id")
				server, _ := f.assertHTTP(t, httpObservation{"GET " + historyRoute, "GET", historyRoute, "success", 200}, "reader_error")
				sc := server.SpanContext()
				if entry.TraceID != sc.TraceID().String() || entry.SpanID != sc.SpanID().String() {
					t.Fatal("terminal log did not correlate with the server span")
				}
				if len(f.recorder.Ended()) != 2 {
					t.Fatal("expected the HTTP span and a history child")
				}
				for _, span := range f.recorder.Ended() {
					sc := span.SpanContext()
					privateIDs = append(privateIDs, sc.TraceID().String(), sc.SpanID().String())
				}
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(logs.Bytes(), &fields); err != nil {
				t.Fatal(err)
			}
			if len(fields) != len(wantFields) {
				t.Fatalf("log has %d fields, want %d", len(fields), len(wantFields))
			}
			for _, field := range wantFields {
				if _, ok := fields[field]; !ok {
					t.Fatalf("log is missing %q", field)
				}
			}
			response := fmt.Sprint(w.Header()) + w.Body.String()
			for _, id := range privateIDs {
				if strings.Contains(response, id) {
					t.Fatal("response exposed a trace or span ID")
				}
			}
		})
	}
}

func TestProjectMetricsGroupByTemplate(t *testing.T) {
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	f := newTestSignals(t)
	h := NewHandlerWithOptions(s, Options{Signals: f.signals})
	for _, slug := range []string{"zeta", "alpha"} {
		if w := request(h, http.MethodGet, "/api/v1/projects/"+slug+"?q="+slug); w.Code != 200 {
			t.Fatalf("unexpected status %d", w.Code)
		}
	}
	hist, ok := f.metrics(t)[httpDurationMetric].Data.(metricdata.Histogram[float64])
	if !ok || len(hist.DataPoints) != 1 || hist.DataPoints[0].Count != 2 {
		t.Fatalf("want two requests in one histogram series, got %+v", hist.DataPoints)
	}
}

func TestSignalsRecordMetricsWithoutSampledSpans(t *testing.T) {
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	f := newTestSignals(t, sdktrace.WithSampler(sdktrace.NeverSample()))
	h := NewHandlerWithOptions(s, Options{Signals: f.signals, History: func(context.Context, string) ([]history.Entry, error) {
		return nil, nil
	}})
	if w := request(h, http.MethodGet, "/api/v1/projects/zeta/history"); w.Code != 200 {
		t.Fatalf("response status=%d", w.Code)
	}
	if got := len(f.recorder.Ended()); got != 0 {
		t.Fatalf("sampled %d spans with NeverSample", got)
	}
	metrics := f.metrics(t)
	if len(metrics) != 3 {
		t.Fatalf("got %d metrics, want 3", len(metrics))
	}
	want := httpObservation{"GET " + historyRoute, "GET", historyRoute, "success", 200}
	assertHistogram(t, metrics[httpDurationMetric], want.attributes(), 0)
	attrs := []attribute.KeyValue{attribute.String("portfolio.history.outcome", "available")}
	assertHistogram(t, metrics[historyDurationMetric], attrs, 0)
	assertHistoryCount(t, metrics[historyResultsMetric], attrs)
}
