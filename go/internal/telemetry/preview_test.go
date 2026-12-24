package telemetry

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestNewPreviewTracerDisabled(t *testing.T) {
	clearResourceEnv(t)
	t.Setenv("VERCEL_ENV", "preview")
	t.Setenv("OTEL_TRACES_EXPORTER", "otlp")
	rejected := testExporter{
		export: func(context.Context, []sdktrace.ReadOnlySpan) error {
			t.Error("rejected exporter received spans")
			return nil
		},
		shutdown: func(context.Context) error {
			t.Error("rejected exporter was shut down")
			return nil
		},
	}
	for _, tc := range []struct {
		name     string
		config   PreviewTraceConfig
		exporter sdktrace.SpanExporter
		wantErr  string
	}{
		{name: "zero value"},
		{"exporter alone", PreviewTraceConfig{}, rejected, "config"},
		{"missing environment", PreviewTraceConfig{SyntheticOnly: true}, rejected, "config"},
		{"missing opt-in", PreviewTraceConfig{Environment: "preview"}, rejected, "config"},
		{"missing exporter", PreviewTraceConfig{Environment: "preview", SyntheticOnly: true}, nil, "config"},
		{"production", PreviewTraceConfig{Environment: "production", SyntheticOnly: true}, rejected, "config"},
		{"ambiguous environment", PreviewTraceConfig{Environment: "preview,production", SyntheticOnly: true}, rejected, "config"},
		{"noncanonical environment", PreviewTraceConfig{Environment: "Preview ", SyntheticOnly: true}, rejected, "config"},
		{"ambient resource", PreviewTraceConfig{Environment: "preview", SyntheticOnly: true}, rejected, "resource"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var want string
			switch tc.wantErr {
			case "config":
				want = "preview tracing requires the preview environment, synthetic-only opt-in, and an exporter"
			case "resource":
				t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "synthetic.key=synthetic-resource-canary")
				want = "ambient OpenTelemetry resource configuration is not permitted"
			}
			tracer, shutdown, err := NewPreviewTracer(tc.config, tc.exporter)
			if want == "" && err != nil || want != "" && (err == nil || err.Error() != want) {
				t.Error("unexpected preview configuration result")
			}
			assertDisabled(t, tracer, shutdown)
		})
	}
}

func TestNewPreviewTracerExportsSyntheticSpan(t *testing.T) {
	clearResourceEnv(t)
	var exported tracetest.SpanStubs
	exporter := testExporter{export: func(_ context.Context, spans []sdktrace.ReadOnlySpan) error {
		exported = append(exported, tracetest.SpanStubsFromReadOnlySpans(spans)...)
		return nil
	}}
	tracer, shutdown, err := NewPreviewTracer(PreviewTraceConfig{Environment: "preview", SyntheticOnly: true}, exporter)
	if err != nil {
		t.Fatal(err)
	}
	_, span := tracer.Start(t.Context(), "synthetic preview")
	span.End()
	if err := shutdown(); err != nil {
		t.Fatal(err)
	}
	if len(exported) != 1 || exported[0].Name != "synthetic preview" || !exported[0].SpanContext.IsSampled() {
		t.Fatal("expected one sampled synthetic preview span")
	}
}

func TestNewPreviewTracerExportsSingleSpanOnTimer(t *testing.T) {
	clearResourceEnv(t)
	synctest.Test(t, func(t *testing.T) {
		exported := make(chan int, 1)
		exporter := testExporter{export: func(_ context.Context, spans []sdktrace.ReadOnlySpan) error {
			exported <- len(spans)
			return nil
		}}
		tracer, shutdown, err := NewPreviewTracer(PreviewTraceConfig{Environment: "preview", SyntheticOnly: true}, exporter)
		if err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := shutdown(); err != nil {
				t.Error(err)
			}
		}()
		_, span := tracer.Start(t.Context(), "synthetic preview")
		start := time.Now()
		span.End()
		select {
		case count := <-exported:
			if count != 1 || time.Since(start) != 200*time.Millisecond {
				t.Fatalf("exported %d spans after %v, want 1 after 200ms", count, time.Since(start))
			}
		case <-time.After(time.Second):
			t.Fatal("single span did not export on the batch timer")
		}
	})
}
