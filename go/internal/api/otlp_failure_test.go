//go:build integration

package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	collectortracepb "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

type otlpAttempts struct {
	mu  sync.Mutex
	ids []trace.SpanID
}

func (a *otlpAttempts) record(t *testing.T, w http.ResponseWriter, r *http.Request) int {
	t.Helper()
	batch := readOTLP(t, w, r)
	if batch == nil {
		return 0
	}
	var ids []trace.SpanID
	for _, resource := range batch.GetResourceSpans() {
		for _, scope := range resource.GetScopeSpans() {
			for _, span := range scope.GetSpans() {
				if len(span.GetSpanId()) == 8 {
					ids = append(ids, trace.SpanID(span.GetSpanId()))
				} else {
					ids = append(ids, trace.SpanID{})
				}
			}
		}
	}
	if len(ids) != 1 || !ids[0].IsValid() {
		t.Error("invalid synthetic attempt identity")
		http.Error(w, "invalid synthetic attempt", http.StatusBadRequest)
		return 0
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ids = append(a.ids, ids[0])
	return len(a.ids)
}

func (a *otlpAttempts) snapshot() []trace.SpanID {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.ids)
}

func exportOTLPAttempt(t *testing.T, exporter sdktrace.SpanExporter, id trace.SpanID, timeout time.Duration) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()
	start := time.Now()
	span := tracetest.SpanStub{
		Name: "synthetic",
		SpanContext: trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: trace.TraceID{1}, SpanID: id, TraceFlags: trace.FlagsSampled,
		}),
		StartTime: start, EndTime: start.Add(time.Millisecond),
		Resource: resource.NewSchemaless(attribute.String("service.name", "portfolio-api")),
	}.Snapshot()
	return exporter.ExportSpans(ctx, []sdktrace.ReadOnlySpan{span})
}

func shutdownOTLP(t *testing.T, exporter sdktrace.SpanExporter) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := exporter.Shutdown(ctx); err != nil {
		t.Error("synthetic exporter shutdown failed")
	}
}

func TestOTLPResponses(t *testing.T) {
	partial, err := proto.Marshal(&collectortracepb.ExportTraceServiceResponse{
		PartialSuccess: &collectortracepb.ExportTracePartialSuccess{RejectedSpans: 1, ErrorMessage: "synthetic-private"},
	})
	if err != nil {
		t.Fatal("could not encode synthetic partial success")
	}
	firstID, freshID := trace.SpanID{1}, trace.SpanID{2}
	for _, tc := range []struct {
		name     string
		status   int
		attempts int
		wantErr  bool
	}{
		{"bad request", http.StatusBadRequest, 1, true},
		{"rate limited", http.StatusTooManyRequests, 2, false},
		{"unavailable response", http.StatusServiceUnavailable, 2, false},
		{"partial success", http.StatusOK, 1, true},
		{"redirect denied", http.StatusTemporaryRedirect, 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var attempts otlpAttempts
			receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch attempts.record(t, w, r) {
				case 0:
					return
				case 1:
					if tc.status == http.StatusOK {
						acceptOTLP(w)
						_, _ = w.Write(partial)
						return
					}
					if tc.status == http.StatusTemporaryRedirect {
						w.Header().Set("Location", "/redirect")
					}
					http.Error(w, "synthetic-private", tc.status)
				default:
					acceptOTLP(w)
				}
			}))
			defer receiver.Close()
			exporter := localExporter(t, receiver, true)
			defer shutdownOTLP(t, exporter)

			if err := exportOTLPAttempt(t, exporter, firstID, 2*time.Second); (err != nil) != tc.wantErr {
				t.Fatalf("unexpected first export result; want error=%t", tc.wantErr)
			}
			first := attempts.snapshot()
			if len(first) != tc.attempts {
				t.Fatalf("first attempts=%d, want %d", len(first), tc.attempts)
			}
			for _, id := range first {
				if id != firstID {
					t.Fatal("retry changed the original span identity")
				}
			}
			if err := exportOTLPAttempt(t, exporter, freshID, 2*time.Second); err != nil {
				t.Fatal("fresh export did not recover")
			}
			recovery := attempts.snapshot()[len(first):]
			if !slices.Equal(recovery, []trace.SpanID{freshID}) {
				t.Fatal("recovery did not export just the new span once")
			}
			t.Logf("first attempts=%d | recovery attempts=%d", len(first), len(recovery))
		})
	}
}

func TestOTLPTimeout(t *testing.T) {
	var attempts otlpAttempts
	canceled := make(chan bool, 1)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch attempts.record(t, w, r) {
		case 0:
			return
		case 1:
			select {
			case <-r.Context().Done():
				canceled <- true
			case <-time.After(2 * time.Second):
				canceled <- false
			}
		default:
			acceptOTLP(w)
		}
	}))
	defer receiver.Close()
	exporter := localExporter(t, receiver, false)
	defer shutdownOTLP(t, exporter)
	firstID, freshID := trace.SpanID{1}, trace.SpanID{2}
	if err := exportOTLPAttempt(t, exporter, firstID, 100*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("stalled receiver did not reach the export deadline")
	}
	select {
	case observed := <-canceled:
		if !observed {
			t.Fatal("receiver did not observe cancellation")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("receiver did not finish")
	}
	if err := exportOTLPAttempt(t, exporter, freshID, 2*time.Second); err != nil {
		t.Fatal("fresh export did not recover")
	}
	if !slices.Equal(attempts.snapshot(), []trace.SpanID{firstID, freshID}) {
		t.Fatal("expected one attempt per span")
	}
}

func TestOTLPUnavailable(t *testing.T) {
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("closed receiver accepted an export")
	}))
	receiver.Close()
	exporter := localExporter(t, receiver, false)
	defer shutdownOTLP(t, exporter)
	if err := exportOTLPAttempt(t, exporter, trace.SpanID{1}, 2*time.Second); err == nil {
		t.Fatal("export to closed receiver did not fail")
	}
}
