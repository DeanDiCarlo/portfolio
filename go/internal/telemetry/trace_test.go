package telemetry

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
)

type testExporter struct {
	export   func(context.Context, []sdktrace.ReadOnlySpan) error
	shutdown func(context.Context) error
}

func (e testExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	return e.export(ctx, spans)
}

func (e testExporter) Shutdown(ctx context.Context) error {
	if e.shutdown != nil {
		return e.shutdown(ctx)
	}
	return nil
}

func clearResourceEnv(t *testing.T) {
	t.Helper()
	t.Setenv("OTEL_RESOURCE_ATTRIBUTES", "")
	t.Setenv("OTEL_SERVICE_NAME", "")
}

func assertDisabled(t *testing.T, tracer trace.Tracer, shutdown func() error) {
	t.Helper()
	_, span := tracer.Start(t.Context(), "synthetic disabled")
	defer span.End()
	if span.IsRecording() || span.SpanContext().IsValid() {
		t.Error("disabled tracer started an active span")
	}
	if err := shutdown(); err != nil {
		t.Errorf("disabled shutdown: %v", err)
	}
}

func TestNewTracerDisabled(t *testing.T) {
	clearResourceEnv(t)
	tracer, shutdown, err := NewTracer(nil)
	if err != nil {
		t.Fatalf("NewTracer(nil): %v", err)
	}
	assertDisabled(t, tracer, shutdown)
}

func TestNewTracerRejectsAmbientResources(t *testing.T) {
	for _, tc := range []struct {
		key   string
		value string
	}{
		{"OTEL_RESOURCE_ATTRIBUTES", "synthetic.key=synthetic-resource-canary"},
		{"OTEL_SERVICE_NAME", "synthetic-service-canary"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			clearResourceEnv(t)
			t.Setenv(tc.key, tc.value)
			exporter := testExporter{export: func(context.Context, []sdktrace.ReadOnlySpan) error {
				t.Error("rejected exporter received spans")
				return nil
			}}
			tracer, shutdown, err := NewTracer(exporter)
			if err == nil || err.Error() != "ambient OpenTelemetry resource configuration is not permitted" {
				t.Fatal("expected the fixed resource configuration error")
			}
			assertDisabled(t, tracer, shutdown)
		})
	}
}

func TestNewTracerFlushesLinkedSpans(t *testing.T) {
	clearResourceEnv(t)
	var exported tracetest.SpanStubs
	exporter := testExporter{export: func(_ context.Context, spans []sdktrace.ReadOnlySpan) error {
		exported = append(exported, tracetest.SpanStubsFromReadOnlySpans(spans)...)
		return nil
	}}
	tracer, shutdown, err := NewTracer(exporter)
	if err != nil {
		t.Fatalf("NewTracer: %v", err)
	}
	ctx, parent := tracer.Start(t.Context(), "synthetic parent")
	_, child := tracer.Start(ctx, "synthetic child")
	child.End()
	parent.End()
	remote := trace.NewSpanContext(trace.SpanContextConfig{
		TraceID: trace.TraceID{1}, SpanID: trace.SpanID{1}, Remote: true,
	})
	_, dropped := tracer.Start(trace.ContextWithRemoteSpanContext(t.Context(), remote), "synthetic unsampled")
	dropped.End()
	if err := shutdown(); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	if len(exported) != 2 {
		t.Fatalf("exported %d spans, want 2", len(exported))
	}
	wantResource := resource.NewSchemaless(attribute.String("service.name", "portfolio-api"))
	byName := make(map[string]tracetest.SpanStub, len(exported))
	for _, span := range exported {
		byName[span.Name] = span
		if !span.SpanContext.IsValid() || !span.SpanContext.IsSampled() {
			t.Errorf("%s: want valid sampled span context", span.Name)
		}
		if !span.Resource.Equal(wantResource) {
			t.Errorf("%s: want only the portfolio-api service resource", span.Name)
		}
	}
	root, rootOK := byName["synthetic parent"]
	leaf, leafOK := byName["synthetic child"]
	if !rootOK || !leafOK {
		t.Fatal("expected both synthetic parent and synthetic child")
	}
	if root.Parent.IsValid() ||
		leaf.Parent.SpanID() != root.SpanContext.SpanID() ||
		leaf.Parent.TraceID() != root.SpanContext.TraceID() ||
		leaf.SpanContext.TraceID() != root.SpanContext.TraceID() ||
		leaf.SpanContext.SpanID() == root.SpanContext.SpanID() {
		t.Error("exported spans do not form the expected parent-child trace")
	}
}

func TestNewTracerBoundsStalledExport(t *testing.T) {
	clearResourceEnv(t)
	guard, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	exportTimedOut := make(chan struct{})
	var exportErr error
	exporter := testExporter{export: func(ctx context.Context, _ []sdktrace.ReadOnlySpan) error {
		<-ctx.Done()
		exportErr = ctx.Err()
		close(exportTimedOut)
		return errors.New("synthetic export failure")
	}}
	tracer, shutdown, err := NewTracer(exporter)
	if err != nil {
		t.Fatalf("NewTracer: %v", err)
	}

	_, span := tracer.Start(t.Context(), "synthetic stalled export")
	ended := make(chan bool, 1)
	go func() {
		span.End()
		select {
		case <-exportTimedOut:
			ended <- false
		default:
			ended <- true
		}
	}()
	select {
	case beforeTimeout := <-ended:
		if !beforeTimeout {
			t.Error("span End waited for export")
		}
	case <-guard.Done():
		t.Fatal("span End did not return")
	}

	stopped := make(chan struct{})
	go func() {
		_ = shutdown()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-guard.Done():
		t.Fatal("shutdown did not return")
	}
	select {
	case <-exportTimedOut:
		if !errors.Is(exportErr, context.DeadlineExceeded) {
			t.Errorf("export context ended with %v, want deadline exceeded", exportErr)
		}
	default:
		t.Error("shutdown returned before the exporter observed its deadline")
	}
}

func TestPrivateExporter(t *testing.T) {
	for _, tc := range []struct {
		name    string
		input   error
		want    error
		message string
	}{
		{"success", nil, nil, ""},
		{"receiver diagnostic", errors.New("synthetic-private"), nil, "trace export failed"},
		{"wrapped deadline", fmt.Errorf("synthetic-private: %w", context.DeadlineExceeded), context.DeadlineExceeded, ""},
		{"wrapped cancellation", fmt.Errorf("synthetic-private: %w", context.Canceled), context.Canceled, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exporter := privateExporter{testExporter{
				export:   func(context.Context, []sdktrace.ReadOnlySpan) error { return tc.input },
				shutdown: func(context.Context) error { return tc.input },
			}}
			for _, got := range []error{exporter.ExportSpans(t.Context(), nil), exporter.Shutdown(t.Context())} {
				if tc.message != "" {
					if got == nil || got.Error() != tc.message {
						t.Fatal("exporter did not replace the private diagnostic")
					}
				} else if got != tc.want {
					t.Fatal("exporter did not return the expected sentinel or nil")
				}
			}
		})
	}
}

func TestOTLPQueuePressure(t *testing.T) {
	clearResourceEnv(t)
	guard, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	firstBatch := make(chan int, 1)
	firstResult := make(chan error, 1)
	release := make(chan struct{})
	var mu sync.Mutex
	var batches []int
	ids := make(map[trace.SpanID]bool)
	duplicate := false
	exporter := testExporter{export: func(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
		mu.Lock()
		first := len(batches) == 0
		batches = append(batches, len(spans))
		for _, span := range spans {
			id := span.SpanContext().SpanID()
			duplicate = duplicate || ids[id]
			ids[id] = true
		}
		mu.Unlock()
		if !first {
			return nil
		}
		firstBatch <- len(spans)
		select {
		case <-release:
		case <-ctx.Done():
		}
		err := ctx.Err()
		firstResult <- err
		return err
	}}
	tracer, shutdown, err := NewTracer(exporter)
	if err != nil {
		t.Fatal("local tracer init failed")
	}
	stop := sync.OnceValue(func() error {
		close(release)
		return shutdown()
	})
	defer stop()
	_, span := tracer.Start(t.Context(), "synthetic idle")
	span.End()
	select {
	case n := <-firstBatch:
		if n != 1 {
			t.Fatalf("idle batch contained %d spans, want one", n)
		}
	case <-guard.Done():
		t.Fatal("idle span did not reach exporter")
	}

	const pressure = 300
	ended := make(chan struct{})
	go func() {
		for range pressure {
			_, span := tracer.Start(guard, "synthetic pressure")
			span.End()
		}
		close(ended)
	}()
	select {
	case <-ended:
	case <-guard.Done():
		t.Fatal("ending spans blocked on a full export queue")
	}
	if err := stop(); err != nil {
		t.Fatal("tracer shutdown failed")
	}
	select {
	case err := <-firstResult:
		if err != nil {
			t.Fatal("first export reached its deadline")
		}
	default:
		t.Fatal("first export did not complete")
	}
	mu.Lock()
	defer mu.Unlock()
	exported := 0
	for _, batch := range batches {
		if batch < 1 || batch > 64 {
			t.Fatalf("unexpected batch size %d", batch)
		}
		exported += batch
	}
	if exported != 1+256 || duplicate {
		t.Fatalf("exported=%d, want 257 without retries", exported)
	}
	t.Logf("ended=%d | exported=%d | missing=%d", 1+pressure, exported, 1+pressure-exported)
}
