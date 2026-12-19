package api

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// Measure recording and aggregation, not network delivery or span retention.
func BenchmarkHistoryRequest(b *testing.B) {
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		b.Fatal(err)
	}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	for _, mode := range []string{"disabled", "recording"} {
		b.Run(mode, func(b *testing.B) {
			var opts Options
			if mode == "recording" {
				tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.AlwaysSample()))
				mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(sdkmetric.NewManualReader()),
					sdkmetric.WithExemplarFilter(exemplar.AlwaysOffFilter))
				defer tp.Shutdown(context.Background())
				defer mp.Shutdown(context.Background())
				signals, err := NewSignals(tp.Tracer("benchmark"), mp.Meter("benchmark"))
				if err != nil {
					b.Fatal(err)
				}
				opts.Signals = signals
			}
			limit := &limiter{}
			h := lifecycle(routes(s, opts), logger, 2*time.Second, limit, opts.Signals)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/zeta/history", nil)
			b.ReportAllocs()
			for b.Loop() {
				// Exercise the history fallback on every iteration, not the 429 path.
				limit.initialized = false
				w := httptest.NewRecorder()
				h.ServeHTTP(w, req)
				if w.Code != http.StatusOK {
					b.Fatalf("unexpected status %d", w.Code)
				}
			}
		})
	}
}
