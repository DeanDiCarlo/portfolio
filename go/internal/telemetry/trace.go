// Package telemetry configures private application tracing without global registration.
package telemetry

import (
	"context"
	"errors"
	"os"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
)

const (
	traceScope   = "portfolio/api"
	traceService = "portfolio-api"
	batchTimeout = 200 * time.Millisecond
)

// NewTracer is disabled unless the caller supplies an exporter. Even on a
// configuration error the returned tracer and shutdown function are safe to use.
func NewTracer(exporter sdktrace.SpanExporter) (trace.Tracer, func() error, error) {
	return newTracer(exporter, 64, batchTimeout)
}

func newTracer(exporter sdktrace.SpanExporter, batchSize int, timeout time.Duration) (trace.Tracer, func() error, error) {
	if exporter == nil || os.Getenv("OTEL_RESOURCE_ATTRIBUTES") != "" || os.Getenv("OTEL_SERVICE_NAME") != "" {
		// The SDK merges environment attributes even with an explicit resource.
		var err error
		if exporter != nil {
			err = errors.New("ambient OpenTelemetry resource configuration is not permitted")
		}
		return noop.NewTracerProvider().Tracer(traceScope), func() error { return nil }, err
	}
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", traceService))),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.AlwaysSample())),
		sdktrace.WithBatcher(privateExporter{exporter},
			sdktrace.WithMaxQueueSize(256),
			sdktrace.WithMaxExportBatchSize(batchSize),
			sdktrace.WithBatchTimeout(timeout),
			sdktrace.WithExportTimeout(time.Second),
		),
	)
	return provider.Tracer(traceScope), func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return provider.Shutdown(ctx)
	}, nil
}

// The SDK forwards export errors to its global error handler. Receiver bodies and URLs are not safe diagnostics.
type privateExporter struct{ sdktrace.SpanExporter }

func (e privateExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	return safeExportError(e.SpanExporter.ExportSpans(ctx, spans))
}

func (e privateExporter) Shutdown(ctx context.Context) error {
	return safeExportError(e.SpanExporter.Shutdown(ctx))
}

func safeExportError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	case errors.Is(err, context.Canceled):
		return context.Canceled
	default:
		return errors.New("trace export failed")
	}
}
