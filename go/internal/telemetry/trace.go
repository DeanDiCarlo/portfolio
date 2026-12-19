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

// NewTracer is disabled unless the caller supplies an exporter. Even on a
// configuration error the returned tracer and shutdown function are safe to use.
func NewTracer(exporter sdktrace.SpanExporter) (trace.Tracer, func() error, error) {
	const scope = "portfolio/api"
	if exporter == nil || os.Getenv("OTEL_RESOURCE_ATTRIBUTES") != "" || os.Getenv("OTEL_SERVICE_NAME") != "" {
		// The SDK merges environment attributes even with an explicit resource.
		var err error
		if exporter != nil {
			err = errors.New("ambient OpenTelemetry resource configuration is not permitted")
		}
		return noop.NewTracerProvider().Tracer(scope), func() error { return nil }, err
	}
	provider := sdktrace.NewTracerProvider(
		sdktrace.WithResource(resource.NewSchemaless(attribute.String("service.name", "portfolio-api"))),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.AlwaysSample())),
		sdktrace.WithBatcher(exporter,
			sdktrace.WithMaxQueueSize(256),
			sdktrace.WithMaxExportBatchSize(64),
			sdktrace.WithBatchTimeout(200*time.Millisecond),
			sdktrace.WithExportTimeout(time.Second),
		),
	)
	return provider.Tracer(scope), func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		return provider.Shutdown(ctx)
	}, nil
}
