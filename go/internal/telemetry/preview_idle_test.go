package telemetry

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DeanDiCarlo/portfolio/generated"
	"github.com/DeanDiCarlo/portfolio/go/internal/api"
	"github.com/DeanDiCarlo/portfolio/go/internal/history"
	"go.opentelemetry.io/otel/metric/noop"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	otlp "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

// Keep the process alive but send no second request and do not flush on shutdown
// until the receiver has seen both spans.
func TestIdleSyntheticHistoryDelivery(t *testing.T) {
	clearResourceEnv(t)
	received := make(chan []*otlp.Span, 1)
	exporter := localPreviewExporter(t, func(w http.ResponseWriter, r *http.Request) {
		var batch collector.ExportTraceServiceRequest
		body, err := io.ReadAll(r.Body)
		if err != nil || proto.Unmarshal(body, &batch) != nil {
			t.Error("bad OTLP batch")
			return
		}
		var spans []*otlp.Span
		for _, resource := range batch.ResourceSpans {
			for _, scope := range resource.ScopeSpans {
				spans = append(spans, scope.Spans...)
			}
		}
		select {
		case received <- spans:
		default:
			t.Error("unexpected extra batch")
		}
	})
	exportStarted := make(chan struct{})
	releaseExport := make(chan struct{})
	markExportStarted := sync.OnceFunc(func() { close(exportStarted) })
	unblockExport := sync.OnceFunc(func() { close(releaseExport) })
	blockedExporter := testExporter{
		export: func(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
			markExportStarted()
			// Hold the exporter even if its context expires so a synchronous
			// caller could not return simply by waiting out the export timeout.
			<-releaseExport
			return exporter.ExportSpans(ctx, spans)
		},
		shutdown: exporter.Shutdown,
	}
	// A timeout much longer than the test deadline makes export depend on
	// reaching the batch threshold.
	tracer, shutdown, err := newPreviewTracer(PreviewTraceConfig{Environment: "preview", SyntheticOnly: true}, blockedExporter, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := shutdown(); err != nil {
			t.Error(err)
		}
	})
	defer unblockExport()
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
	handlerDone := make(chan struct{})
	go func() {
		handler.ServeHTTP(rec, req)
		close(handlerDone)
	}()
	deadline := time.After(3 * time.Second)
	select {
	case <-exportStarted:
	case <-deadline:
		t.Fatal("two spans did not trigger export before the batch timer")
	}
	select {
	case <-handlerDone:
	case <-deadline:
		t.Fatal("handler waited for the blocked exporter")
	}
	if rec.Code != 200 {
		t.Fatal(rec.Code)
	}
	unblockExport()

	spans := map[string]*otlp.Span{}
	select {
	case batch := <-received:
		if len(batch) != 2 {
			t.Fatalf("received %d spans in first batch, want 2", len(batch))
		}
		for _, span := range batch {
			spans[span.Name] = span
		}
	case <-deadline:
		t.Fatal("loopback receiver did not receive the batch")
	}
	server, child := spans["GET "+previewHistoryRoute], spans["history.read"]
	if server == nil || child == nil || !bytes.Equal(server.TraceId, child.TraceId) || !bytes.Equal(server.SpanId, child.ParentSpanId) || !bytes.Equal(server.ParentSpanId, []byte{1, 35, 69, 103, 137, 171, 205, 239}) {
		t.Fatal("missing or disconnected history spans")
	}
}
