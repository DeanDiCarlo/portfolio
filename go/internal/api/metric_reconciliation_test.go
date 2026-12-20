//go:build integration

package api

import (
	"math"
	"net/http"
	"slices"
	"strconv"
	"testing"

	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	metricpb "go.opentelemetry.io/proto/otlp/metrics/v1"
)

// checkMetricWire fixes the resource, scope and all labels except history outcome.
type stream struct{ name, outcome string }
type observation struct {
	start, end, count uint64
	buckets           []uint64
}
type snapshotPoints map[stream]observation

func (w *metricWriter) exercise(t *testing.T, available, failed int) {
	t.Helper()
	for i := range available + failed {
		slug, body := "zeta", `{"slug":"zeta","status":"available","history":[]}`
		if i >= available {
			slug, body = "alpha", `{"slug":"alpha","status":"unavailable","history":null}`
		}
		got := request(w.handler, http.MethodGet, "/api/v1/projects/"+slug+"/history?q=synthetic-private-"+strconv.Itoa(i))
		if got.Code != http.StatusOK || got.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("history response changed")
		}
		assertJSON(t, got.Body.Bytes(), body)
	}
}

func readPoints(t *testing.T, scope *metricpb.ScopeMetrics, want metricpb.AggregationTemporality) snapshotPoints {
	t.Helper()
	bounds := []float64{.005, .01, .025, .05, .075, .1, .25, .5, .75, 1, 2.5, 5, 7.5, 10}
	points := make(snapshotPoints)
	add := func(key stream, point observation) {
		if _, exists := points[key]; exists || point.start == 0 || point.start >= point.end {
			t.Fatal("duplicate metric stream or invalid collection interval")
		}
		points[key] = point
	}
	for _, m := range scope.Metrics {
		if sum := m.GetSum(); sum != nil {
			if sum.AggregationTemporality != want {
				t.Fatal("unexpected counter temporality")
			}
			for _, p := range sum.DataPoints {
				if p.GetAsInt() <= 0 {
					t.Fatal("expected a positive history result count")
				}
				key := stream{m.Name, p.Attributes[0].Value.GetStringValue()}
				add(key, observation{p.StartTimeUnixNano, p.TimeUnixNano, uint64(p.GetAsInt()), nil})
			}
			continue
		}
		h := m.GetHistogram()
		if h.AggregationTemporality != want {
			t.Fatal("unexpected histogram temporality")
		}
		for _, p := range h.DataPoints {
			if !slices.Equal(p.ExplicitBounds, bounds) || len(p.BucketCounts) != len(bounds)+1 ||
				p.Sum == nil || math.IsNaN(*p.Sum) || math.IsInf(*p.Sum, 0) || *p.Sum <= 0 {
				t.Fatal("invalid duration histogram")
			}
			var count uint64
			for _, n := range p.BucketCounts {
				count += n
			}
			if count != p.Count {
				t.Fatal("bucket counts do not reconcile with histogram count")
			}
			key := stream{name: m.Name}
			if m.Name == historyDurationMetric {
				key.outcome = p.Attributes[0].Value.GetStringValue()
			}
			add(key, observation{p.StartTimeUnixNano, p.TimeUnixNano, count, p.BucketCounts})
		}
	}
	return points
}

func (points snapshotPoints) checkCounts(t *testing.T, available, failed uint64) uint64 {
	t.Helper()
	want := map[stream]uint64{
		{httpDurationMetric, ""}:             available + failed,
		{historyDurationMetric, "available"}: available,
		{historyResultsMetric, "available"}:  available,
	}
	if failed > 0 {
		want[stream{historyDurationMetric, "reader_error"}] = failed
		want[stream{historyResultsMetric, "reader_error"}] = failed
	}
	if len(points) != len(want) {
		t.Fatalf("got %d streams, want %d", len(points), len(want))
	}
	for key, n := range want {
		if got := points[key].count; got != n {
			t.Fatalf("%s %s count=%d, want %d", key.name, key.outcome, got, n)
		}
	}
	return points[stream{name: httpDurationMetric}].count
}

func TestOTLPMetricWindows(t *testing.T) {
	for _, tc := range []struct {
		name string
		sdk  metricdata.Temporality
		wire metricpb.AggregationTemporality
	}{
		{"cumulative", metricdata.CumulativeTemporality, metricpb.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE},
		{"delta", metricdata.DeltaTemporality, metricpb.AggregationTemporality_AGGREGATION_TEMPORALITY_DELTA},
	} {
		for _, reject := range []bool{false, true} {
			name := tc.name + "/accepted"
			if reject {
				name = tc.name + "/first_rejected"
			}
			t.Run(name, func(t *testing.T) {
				w := newMetricWriter(t, tc.sdk)
				w.exercise(t, 2, 1)
				first := readPoints(t, w.export(t, reject), tc.wire)
				a := first.checkCounts(t, 2, 1)
				w.exercise(t, 1, 1)
				second := readPoints(t, w.export(t, false), tc.wire)
				var b uint64
				if tc.sdk == metricdata.CumulativeTemporality {
					b = second.checkCounts(t, 3, 2)
				} else {
					b = second.checkCounts(t, 1, 1)
				}
				represented := b
				if tc.sdk == metricdata.DeltaTemporality && !reject {
					represented += a
				}
				for key, prev := range first {
					next := second[key]
					if next.end <= prev.end {
						t.Fatal("collection endpoint did not advance")
					}
					if tc.sdk == metricdata.DeltaTemporality {
						if next.start != prev.end {
							t.Fatal("delta windows are not contiguous")
						}
						continue
					}
					if next.start != prev.start {
						t.Fatal("unexpected cumulative reset")
					}
					for i, n := range prev.buckets {
						if next.buckets[i] < n {
							t.Fatal("cumulative bucket decreased")
						}
					}
				}
				t.Logf("%s | HTTP counts on wire=%d,%d | represented by accepted points=%d/5", name, a, b, represented)
			})
		}
	}
}

func (points snapshotPoints) classicSeries() int {
	// Classic Prometheus projection only: buckets include +Inf, plus sum and count.
	n := 0
	for _, point := range points {
		if point.buckets != nil {
			n += len(point.buckets) + 2
		} else {
			n++
		}
	}
	return n
}

func TestOTLPMetricCardinality(t *testing.T) {
	const cumulative = metricpb.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE
	w := newMetricWriter(t, metricdata.CumulativeTemporality)
	w.exercise(t, 32, 0)
	first := readPoints(t, w.export(t, false), cumulative)
	first.checkCounts(t, 32, 0)
	w.exercise(t, 0, 1)
	next := readPoints(t, w.export(t, false), cumulative)
	next.checkCounts(t, 32, 1)
	t.Logf("distinct queries=32 | streams after new outcome=%d->%d | projected classic series=%d->%d",
		len(first), len(next), first.classicSeries(), next.classicSeries())
}

func TestOTLPMetricWriters(t *testing.T) {
	const cumulative = metricpb.AggregationTemporality_AGGREGATION_TEMPORALITY_CUMULATIVE
	a := newMetricWriter(t, metricdata.CumulativeTemporality)
	b := newMetricWriter(t, metricdata.CumulativeTemporality)
	a.exercise(t, 2, 1)
	b.exercise(t, 1, 1)
	left := readPoints(t, a.export(t, false), cumulative)
	right := readPoints(t, b.export(t, false), cumulative)
	before := left.checkCounts(t, 2, 1)
	right.checkCounts(t, 1, 1)
	a.stop()
	b.stop()

	fresh := newMetricWriter(t, metricdata.CumulativeTemporality)
	fresh.exercise(t, 1, 1)
	reset := readPoints(t, fresh.export(t, false), cumulative)
	after := reset.checkCounts(t, 1, 1)
	for key, x := range left {
		y := right[key]
		if max(x.start, y.start) >= min(x.end, y.end) {
			t.Fatal("expected overlapping intervals for the same series identity")
		}
		if reset[key].start < max(x.end, y.end) {
			t.Fatal("replacement provider reused a previous collection interval")
		}
	}
	t.Logf("overlapping identities=%d | HTTP count across provider reset=%d->%d", len(left), before, after)
}
