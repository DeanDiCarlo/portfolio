//go:build integration

package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeanDiCarlo/portfolio/go/internal/history"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/exemplar"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/trace/noop"
	collectorpb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	metricpb "go.opentelemetry.io/proto/otlp/metrics/v1"
)

type metricWriter struct {
	handler  http.Handler
	reader   *sdkmetric.ManualReader
	exporter *otlpmetrichttp.Exporter
	batches  chan *collectorpb.ExportMetricsServiceRequest
	reject   atomic.Bool
	stop     func()
}

func newMetricWriter(t *testing.T, temporality metricdata.Temporality) *metricWriter {
	t.Helper()
	w := &metricWriter{batches: make(chan *collectorpb.ExportMetricsServiceRequest, 1)}
	receiver := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		batch := &collectorpb.ExportMetricsServiceRequest{}
		if !decodeOTLP(t, rw, r, "/v1/metrics", batch) {
			return
		}
		select {
		case w.batches <- batch:
		default:
			t.Error("unexpected repeated metric export")
			http.Error(rw, "unexpected repeat", http.StatusBadRequest)
			return
		}
		if w.reject.Load() {
			http.Error(rw, "synthetic-private", http.StatusBadRequest)
			return
		}
		acceptOTLP(rw)
	}))
	t.Cleanup(receiver.Close)

	client := localOTLPClient(t, receiver)
	exporter, err := otlpmetrichttp.New(t.Context(),
		otlpmetrichttp.WithHTTPClient(client),
		otlpmetrichttp.WithEndpointURL(receiver.URL+"/v1/metrics"),
		otlpmetrichttp.WithHeaders(map[string]string{}),
		otlpmetrichttp.WithRetry(otlpmetrichttp.RetryConfig{Enabled: false}),
		otlpmetrichttp.WithTemporalitySelector(func(sdkmetric.InstrumentKind) metricdata.Temporality { return temporality }),
	)
	if err != nil {
		t.Fatal("metric exporter init failed")
	}
	w.exporter = exporter
	w.reader = sdkmetric.NewManualReader(
		sdkmetric.WithTemporalitySelector(exporter.Temporality),
		sdkmetric.WithAggregationSelector(exporter.Aggregation),
	)
	mp := sdkmetric.NewMeterProvider(
		sdkmetric.WithReader(w.reader),
		sdkmetric.WithResource(resource.NewSchemaless(attribute.String("service.name", "portfolio-api"))),
		sdkmetric.WithExemplarFilter(exemplar.AlwaysOffFilter),
	)
	w.stop = sync.OnceFunc(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if err := mp.Shutdown(ctx); err != nil {
			t.Error("metric provider shutdown failed")
		}
		if err := exporter.Shutdown(ctx); err != nil {
			t.Error("metric exporter shutdown failed")
		}
	})
	t.Cleanup(w.stop)

	signals, err := NewSignals(noop.NewTracerProvider().Tracer("test"), mp.Meter("portfolio/api"))
	if err != nil {
		t.Fatal("metric signals init failed")
	}
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal("synthetic snapshot load failed")
	}
	opts := Options{
		Signals: signals,
		History: func(_ context.Context, slug string) ([]history.Entry, error) {
			if slug == "zeta" {
				return nil, nil
			}
			return nil, errors.New("synthetic-private")
		},
	}
	w.handler = lifecycle(routes(s, opts), slog.New(slog.NewJSONHandler(io.Discard, nil)), 2*time.Second, &limiter{}, signals)
	return w
}

// export returns a captured and validated wire payload, including rejected batches. Never log raw exporter failures.
func (w *metricWriter) export(t *testing.T, reject bool) *metricpb.ScopeMetrics {
	t.Helper()
	w.reject.Store(reject)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	var data metricdata.ResourceMetrics
	if w.reader.Collect(ctx, &data) != nil {
		t.Fatal("metric collection failed")
	}
	if err := w.exporter.Export(ctx, &data); (err != nil) != reject {
		t.Fatal("unexpected metric export result")
	}
	select {
	case batch := <-w.batches:
		return checkMetricWire(t, batch)
	default:
		t.Fatal("missing OTLP batch")
		return nil
	}
}

func checkMetricWire(t *testing.T, batch *collectorpb.ExportMetricsServiceRequest) *metricpb.ScopeMetrics {
	t.Helper()
	resources := batch.GetResourceMetrics()
	if len(resources) != 1 {
		t.Fatal("expected one metric resource")
	}
	rm := resources[0]
	res := rm.GetResource()
	if rm.GetSchemaUrl() != "" || res.GetDroppedAttributesCount() != 0 || len(res.GetEntityRefs()) != 0 ||
		!otlpAttributesMatch(res.GetAttributes(), map[string]any{"service.name": "portfolio-api"}) {
		t.Fatal("unapproved metric resource")
	}
	scopes := rm.GetScopeMetrics()
	if len(scopes) != 1 {
		t.Fatal("expected one metric scope")
	}
	sm := scopes[0]
	scope := sm.GetScope()
	if sm.GetSchemaUrl() != "" || scope.GetName() != "portfolio/api" || scope.GetVersion() != "" ||
		len(scope.GetAttributes()) != 0 || scope.GetDroppedAttributesCount() != 0 {
		t.Fatal("unapproved metric scope")
	}
	metrics := sm.GetMetrics()
	if len(metrics) != 3 {
		t.Fatal("expected exactly three metrics")
	}
	seen := make(map[string]bool, len(metrics))
	for _, m := range metrics {
		name := m.GetName()
		if seen[name] || m.GetDescription() != "" || len(m.GetMetadata()) != 0 {
			t.Fatal("duplicate metric or unapproved metadata")
		}
		seen[name] = true
		switch name {
		case httpDurationMetric, historyDurationMetric:
			points := m.GetHistogram().GetDataPoints()
			if m.GetUnit() != "s" || len(points) == 0 {
				t.Fatal("expected a nonempty explicit histogram in seconds")
			}
			for _, point := range points {
				checkPoint(t, name, point.GetAttributes(), point.GetFlags(), len(point.GetExemplars()))
			}
		case historyResultsMetric:
			sum := m.GetSum()
			if m.GetUnit() != "" || !sum.GetIsMonotonic() || len(sum.GetDataPoints()) == 0 {
				t.Fatal("expected a nonempty monotonic sum with no unit")
			}
			for _, point := range sum.GetDataPoints() {
				if _, ok := point.GetValue().(*metricpb.NumberDataPoint_AsInt); !ok {
					t.Fatal("expected an integer sum point")
				}
				checkPoint(t, name, point.GetAttributes(), point.GetFlags(), len(point.GetExemplars()))
			}
		default:
			t.Fatal("unapproved metric name")
		}
	}
	return sm
}

func checkPoint(t *testing.T, name string, attrs []*commonpb.KeyValue, flags uint32, exemplars int) {
	t.Helper()
	if flags != 0 || exemplars != 0 {
		t.Fatal("unapproved metric flag or exemplar")
	}
	if name == httpDurationMetric {
		if !otlpAttributesMatch(attrs, map[string]any{
			"http.request.method": "GET", "http.route": historyRoute,
			"http.response.status_code": int64(200), "portfolio.request.outcome": "success",
		}) {
			t.Fatal("unapproved HTTP metric attributes")
		}
		return
	}
	if !otlpAttributesMatch(attrs, map[string]any{"portfolio.history.outcome": "available"}) &&
		!otlpAttributesMatch(attrs, map[string]any{"portfolio.history.outcome": "reader_error"}) {
		t.Fatal("unapproved history metric attributes")
	}
}
