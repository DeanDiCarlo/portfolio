package telemetry

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/DeanDiCarlo/portfolio/generated"
	"github.com/DeanDiCarlo/portfolio/go/internal/api"
	"github.com/DeanDiCarlo/portfolio/go/internal/history"
	"go.opentelemetry.io/otel/metric/noop"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	otlp "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

// Keep the process alive but send no second request and do not flush on shutdown
// until the receiver has seen both spans.
func TestIdleSyntheticHistoryDelivery(t *testing.T) {
	clearResourceEnv(t)
	received := make(chan *otlp.Span, 2)
	exporter := localPreviewExporter(t, func(w http.ResponseWriter, r *http.Request) {
		var batch collector.ExportTraceServiceRequest
		body, err := io.ReadAll(r.Body)
		if err != nil || proto.Unmarshal(body, &batch) != nil {
			t.Error("bad OTLP batch")
			return
		}
		for _, resource := range batch.ResourceSpans {
			for _, scope := range resource.ScopeSpans {
				for _, span := range scope.Spans {
					select {
					case received <- span:
					default:
						t.Error("unexpected extra span")
					}
				}
			}
		}
	})
	tracer, shutdown, err := NewPreviewTracer(PreviewTraceConfig{Environment: "preview", SyntheticOnly: true}, exporter)
	if err != nil {
		t.Fatal(err)
	}
	defer shutdown()
	signals, err := api.NewSignals(tracer, noop.NewMeterProvider().Meter("test"))
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := api.LoadSnapshot(strings.NewReader(generated.Snapshot))
	if err != nil {
		t.Fatal(err)
	}
	token := strings.Repeat("b", 64)
	handler := api.NewSyntheticHistoryHandler(snapshot, api.Options{}, api.Options{Signals: signals.WithTrustedHistoryParent(), History: func(context.Context, string) ([]history.Entry, error) { return nil, nil }}, "preview", token)
	req := httptest.NewRequest("GET", "/api/v1/projects/portfolio/history", nil)
	req.Header.Set("X-Portfolio-Synthetic-Upstream", token)
	req.Header.Set("Traceparent", "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	start := time.Now()
	deadline := time.After(3 * time.Second)
	spans := map[string]*otlp.Span{}
	for range 2 {
		select {
		case span := <-received:
			spans[span.Name] = span
		case <-deadline:
			t.Fatalf("received %d spans before timeout", len(spans))
		}
	}
	server, child := spans["GET "+previewHistoryRoute], spans["history.read"]
	if server == nil || child == nil || !bytes.Equal(server.TraceId, child.TraceId) || !bytes.Equal(server.SpanId, child.ParentSpanId) || !bytes.Equal(server.ParentSpanId, []byte{1, 35, 69, 103, 137, 171, 205, 239}) {
		t.Fatal("missing or disconnected history spans")
	}
	t.Logf("both spans observed %v after handler return", time.Since(start))
}
