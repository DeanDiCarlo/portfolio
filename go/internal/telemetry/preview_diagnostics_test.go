package telemetry

import (
	"bytes"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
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
		if len(lines) != 2 || !strings.HasSuffix(lines[0], "stage=attempt") || !strings.HasSuffix(lines[1], "stage="+tc.stage) || strings.Contains(logs.String(), previewCanary) || strings.Contains(logs.String(), e.config.Authorization()) || strings.Contains(logs.String(), e.config.TraceURL()) {
			t.Fatal("unexpected preview diagnostics")
		}
	}
}
