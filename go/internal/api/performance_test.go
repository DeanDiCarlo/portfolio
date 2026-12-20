//go:build integration && performance

package api

import (
	"context"
	"io"
	"log"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeanDiCarlo/portfolio/go/internal/telemetry"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

const requestsPerTrial = 2048

// The sender and receiver count independently. No retries or partial batches
// are configured in this experiment, so each attempted span must arrive once.
type measuredExporter struct {
	sdktrace.SpanExporter
	attempted atomic.Int64
	failed    atomic.Int64
}

func (e *measuredExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	e.attempted.Add(int64(len(spans)))
	err := e.SpanExporter.ExportSpans(ctx, spans)
	if err != nil {
		e.failed.Add(int64(len(spans)))
	}
	return err
}

type receipts struct {
	mu       sync.Mutex
	seen     map[trace.TraceID]bool
	accepted int
	rejected int
}

func (r *receipts) listener(t *testing.T, mode string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		batch := readOTLP(t, w, req)
		if batch == nil {
			return
		}
		count := 0
		r.mu.Lock()
		for _, resource := range batch.ResourceSpans {
			for _, scope := range resource.ScopeSpans {
				for _, span := range scope.Spans {
					if span.Name != "GET "+historyRoute || len(span.TraceId) != 16 || len(span.ParentSpanId) != 0 {
						t.Error("expected one root history span per request")
						continue
					}
					id := trace.TraceID(span.TraceId)
					if !id.IsValid() || r.seen[id] {
						t.Error("invalid or duplicate trace")
					}
					r.seen[id] = true
					count++
				}
			}
		}
		if mode == "reject" {
			r.rejected += count
		} else {
			r.accepted += count
		}
		r.mu.Unlock()
		if mode == "reject" {
			http.Error(w, "synthetic rejection", http.StatusBadRequest)
			return
		}
		if mode == "delay" {
			time.Sleep(20 * time.Millisecond)
		}
		acceptOTLP(w)
	}))
}

type trial struct {
	latency                []time.Duration
	setup, serving, drain  time.Duration
	bytes, allocations     uint64
	sent, accepted, denied int
}

func measureHistory(t *testing.T, mode string, workers, n int) trial {
	t.Helper()
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	var result trial
	result.latency = make([]time.Duration, n)
	var exporter *measuredExporter
	var receiver *httptest.Server
	wire := receipts{seen: make(map[trace.TraceID]bool, n)}
	if mode != "disabled" && mode != "record" {
		receiver = wire.listener(t, mode)
		defer receiver.Close()
	}

	var opts Options
	var stop func() error
	var reader *sdkmetric.ManualReader
	if mode != "disabled" {
		start := time.Now()
		var tracer trace.Tracer
		if receiver != nil {
			exporter = &measuredExporter{SpanExporter: localExporter(t, receiver, false)}
			tracer, stop, err = telemetry.NewTracer(exporter)
			if err != nil {
				t.Fatal("cannot initialize local tracer")
			}
		} else {
			tp := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.AlwaysSample())))
			tracer = tp.Tracer("portfolio/api")
			stop = func() error { return tp.Shutdown(t.Context()) }
		}
		reader = sdkmetric.NewManualReader()
		mp := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader), sdkmetric.WithExemplarFilter(exemplar.AlwaysOffFilter))
		defer mp.Shutdown(context.Background())
		opts.Signals, err = NewSignals(tracer, mp.Meter("portfolio/api"))
		result.setup = time.Since(start)
		if err != nil {
			_ = stop()
			t.Fatal("cannot initialize local instruments")
		}
	}

	// Pre-fund the test limiter without racing requests or measuring 429s.
	limit := &limiter{initialized: true, last: time.Now().Add(time.Hour), credit: time.Duration(n) * time.Second}
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	handler := lifecycle(routes(s, opts), logger, 2*time.Second, limit, opts.Signals)
	const body = `{"slug":"zeta","status":"unavailable","history":null}` + "\n"
	startGate := make(chan struct{})
	var ready, done sync.WaitGroup
	ready.Add(workers)
	var bad atomic.Int64
	for worker := range workers {
		done.Go(func() {
			req := httptest.NewRequest(http.MethodGet, "/api/v1/projects/zeta/history", nil)
			ready.Done()
			<-startGate
			for i := worker; i < n; i += workers {
				w := httptest.NewRecorder()
				start := time.Now()
				handler.ServeHTTP(w, req)
				result.latency[i] = time.Since(start)
				if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || w.Body.String() != body {
					bad.Add(1)
				}
			}
		})
	}
	ready.Wait()
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	serving := time.Now()
	close(startGate)
	done.Wait()
	result.serving = time.Since(serving)
	if stop != nil {
		start := time.Now()
		err = stop()
		result.drain = time.Since(start)
	}
	runtime.ReadMemStats(&after)
	result.bytes = after.TotalAlloc - before.TotalAlloc
	result.allocations = after.Mallocs - before.Mallocs
	if err != nil || bad.Load() != 0 {
		t.Fatal("tracer shutdown or HTTP response contract failed")
	}
	if reader != nil {
		metrics := (signalFixture{reader: reader}).metrics(t)
		hist := metrics[httpDurationMetric].Data.(metricdata.Histogram[float64])
		if len(hist.DataPoints) != 1 || hist.DataPoints[0].Count != uint64(n) {
			t.Fatal("HTTP histogram did not reconcile")
		}
	}
	if exporter != nil {
		wire.mu.Lock()
		defer wire.mu.Unlock()
		result.sent = int(exporter.attempted.Load())
		result.accepted, result.denied = wire.accepted, wire.rejected
		if result.sent == 0 || result.sent > n || result.sent != len(wire.seen) ||
			result.sent != result.accepted+result.denied || int(exporter.failed.Load()) != result.denied {
			t.Fatal("OTLP attempts, unique receipts and exporter results did not reconcile")
		}
	}
	return result
}

func TestHistoryPerformance(t *testing.T) {
	// Keep repeated SDK rejection diagnostics off the terminal. Count the
	// failed spans at the exporter boundary instead. Run this test serially.
	writer := log.Writer()
	log.SetOutput(io.Discard)
	defer log.SetOutput(writer)
	modes := []string{"disabled", "record", "accept", "delay", "reject"}
	for _, workers := range []int{1, 8} {
		for _, mode := range modes {
			measureHistory(t, mode, workers, 128)
		}
		all := make(map[string][]trial)
		// Rotate each mode through every position to avoid a fixed order bias.
		for round := range modes {
			for i := range modes {
				mode := modes[(i+round)%len(modes)]
				all[mode] = append(all[mode], measureHistory(t, mode, workers, requestsPerTrial))
			}
		}
		for _, mode := range modes {
			var total trial
			var setups, drains []time.Duration
			for _, run := range all[mode] {
				total.latency = append(total.latency, run.latency...)
				total.bytes += run.bytes
				total.allocations += run.allocations
				total.serving += run.serving
				total.sent += run.sent
				total.accepted += run.accepted
				total.denied += run.denied
				setups = append(setups, run.setup)
				drains = append(drains, run.drain)
			}
			slices.Sort(total.latency)
			slices.Sort(setups)
			slices.Sort(drains)
			n := len(total.latency)
			// Nearest rank over individual calls, not percentiles of run averages.
			us := func(p int) float64 { return float64(total.latency[(p*n+99)/100-1]) / 1e3 }
			t.Logf("workers=%d mode=%s n=%d p50/p95/p99_us=%.2f/%.2f/%.2f req/s=%.0f B/op=%.0f allocs/op=%.1f setup_us=%d drain_us=%d",
				workers, mode, n, us(50), us(95), us(99), float64(n)/total.serving.Seconds(),
				float64(total.bytes)/float64(n), float64(total.allocations)/float64(n),
				setups[len(setups)/2].Microseconds(), drains[len(drains)/2].Microseconds())
			if total.sent > 0 {
				t.Logf("workers=%d mode=%s sent=%d accepted=%d rejected=%d not_sent=%d",
					workers, mode, total.sent, total.accepted, total.denied, n-total.sent)
			}
		}
	}
}
