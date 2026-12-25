package telemetry

import (
	"errors"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

// PreviewTraceConfig is explicit caller configuration for synthetic tracing.
// The zero value disables tracing.
type PreviewTraceConfig struct {
	Environment   string
	SyntheticOnly bool
}

// NewPreviewTracer enables tracing only for the exact environment "preview"
// with an explicit synthetic-only opt-in and an injected exporter. Disabled
// and rejected configurations return a no-op tracer and shutdown function.
// The caller must supply only synthetic spans and retains the exporter on rejection.
func NewPreviewTracer(config PreviewTraceConfig, exporter sdktrace.SpanExporter) (trace.Tracer, func() error, error) {
	return newPreviewTracer(config, exporter, batchTimeout)
}

func newPreviewTracer(config PreviewTraceConfig, exporter sdktrace.SpanExporter, timeout time.Duration) (trace.Tracer, func() error, error) {
	if config.Environment == "preview" && config.SyntheticOnly && exporter != nil {
		// A synthetic history read ends a reader span and a server span.
		return newTracer(exporter, 2, timeout)
	}

	tracer, shutdown, err := NewTracer(nil)
	if config != (PreviewTraceConfig{}) || exporter != nil {
		err = errors.New("preview tracing requires the preview environment, synthetic-only opt-in, and an exporter")
	}
	return tracer, shutdown, err
}
