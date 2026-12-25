package telemetry

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

func TestPreviewDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		status int
		stage  string
	}{{200, "acknowledged"}, {403, "http_failure"}} {
		e := localPreviewExporter(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			if tc.status != 200 {
				w.Write([]byte(previewCanary))
			}
		})
		var logs bytes.Buffer
		e.logger = slog.New(slog.NewTextHandler(&logs, nil))
		span := previewTestSpan()
		err := e.ExportSpans(t.Context(), []sdktrace.ReadOnlySpan{span.Snapshot()})
		if (err == nil) != (tc.status == 200) {
			t.Fatal("unexpected export result")
		}
		lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
		if !hasExportStages(lines, tc.stage) || strings.Contains(logs.String(), previewCanary) || strings.Contains(logs.String(), e.config.Authorization()) || strings.Contains(logs.String(), e.config.TraceURL()) {
			t.Fatal("unexpected preview diagnostics")
		}
	}
}

// A receiver can read the entire batch before the client sees any response.
// Retrying on this ambiguous outcome could duplicate spans.
func TestPreviewTimeoutAfterBatchReceipt(t *testing.T) {
	var calls atomic.Int32
	release := make(chan struct{})
	e := localPreviewExporter(t, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		var batch collector.ExportTraceServiceRequest
		if err != nil || proto.Unmarshal(body, &batch) != nil || len(batch.ResourceSpans) == 0 {
			t.Error("expected a complete OTLP batch")
			return
		}
		calls.Add(1)
		<-release
		w.WriteHeader(http.StatusOK)
	})
	defer close(release)
	var logs bytes.Buffer
	e.logger = slog.New(slog.NewTextHandler(&logs, nil))
	start := time.Now()
	err := e.ExportSpans(t.Context(), []sdktrace.ReadOnlySpan{previewTestSpan().Snapshot()})
	if err == nil || time.Since(start) > 2*previewExportTimeout || calls.Load() != 1 {
		t.Fatal("expected one received batch and a bounded export failure")
	}
	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	if !hasExportStages(lines, "transport_failure") {
		t.Fatal("missing response must not be recorded as acknowledgment")
	}
}

func hasExportStages(lines []string, result string) bool {
	want := []string{"attempt", "connected", "request_written", result}
	if len(lines) != len(want) {
		return false
	}
	for i, stage := range want {
		if !strings.HasSuffix(lines[i], "stage="+stage) {
			return false
		}
	}
	return true
}
