package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/DeanDiCarlo/portfolio/go/internal/history"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type Signals struct {
	tracer                     trace.Tracer
	httpDuration, readDuration metric.Float64Histogram
	historyResults             metric.Int64Counter
	trustHistoryParent         bool
}

func NewSignals(tracer trace.Tracer, meter metric.Meter) (*Signals, error) {
	if tracer == nil || meter == nil {
		return nil, errors.New("HTTP telemetry requires a tracer and meter")
	}
	seconds := []metric.Float64HistogramOption{
		metric.WithUnit("s"),
		metric.WithExplicitBucketBoundaries(.005, .01, .025, .05, .075, .1, .25, .5, .75, 1, 2.5, 5, 7.5, 10),
	}
	httpDuration, err := meter.Float64Histogram("http.server.request.duration", seconds...)
	if err != nil {
		return nil, err
	}
	readDuration, err := meter.Float64Histogram("portfolio.history.read.duration", seconds...)
	if err != nil {
		return nil, err
	}
	results, err := meter.Int64Counter("portfolio.history.results")
	if err != nil {
		return nil, err
	}
	return &Signals{tracer: tracer, httpDuration: httpDuration, readDuration: readDuration, historyResults: results}, nil
}

// WithTrustedHistoryParent is for a listener isolated to the trusted adapter. A route alone cannot authenticate callers.
func (s Signals) WithTrustedHistoryParent() *Signals {
	s.trustHistoryParent = true
	return &s
}

func (s *Signals) startHTTP(ctx context.Context, r *http.Request, mux *http.ServeMux, start time.Time) (context.Context, trace.Span) {
	opts := []trace.SpanStartOption{trace.WithSpanKind(trace.SpanKindServer), trace.WithTimestamp(start)}
	if s.trustHistoryParent && r.Method == http.MethodGet && canonicalPath(r) {
		_, pattern := mux.Handler(r)
		values := r.Header.Values("Traceparent")
		if pattern == "/api/v1/projects/{slug}/history" && len(values) == 1 {
			parent := propagation.TraceContext{}.Extract(context.Background(), propagation.MapCarrier{"traceparent": values[0]})
			if sc := trace.SpanContextFromContext(parent); sc.IsValid() {
				return s.tracer.Start(trace.ContextWithRemoteSpanContext(ctx, sc), "HTTP", opts...)
			}
		}
	}
	return s.tracer.Start(ctx, "HTTP", append(opts, trace.WithNewRoot())...)
}

func (s *Signals) finishHTTP(ctx context.Context, span trace.Span, method, route string, status int, outcome string, recovered bool, start, end time.Time) {
	if method == "OTHER" {
		method = "_OTHER"
	}
	if recovered {
		outcome = "panic"
	}
	attrs := []attribute.KeyValue{
		attribute.String("http.request.method", method),
		attribute.Int("http.response.status_code", status),
		attribute.String("portfolio.request.outcome", outcome),
	}
	name := method
	if method == "_OTHER" {
		name = "HTTP"
	}
	if route != "unmatched" {
		name += " " + route
		attrs = append(attrs, attribute.String("http.route", route))
	}
	if status >= 500 {
		span.SetStatus(codes.Error, "")
		attrs = append(attrs, attribute.String("error.type", strconv.Itoa(status)))
	}
	span.SetName(name)
	span.SetAttributes(attrs...)
	s.httpDuration.Record(ctx, end.Sub(start).Seconds(), metric.WithAttributes(attrs...))
	span.End(trace.WithTimestamp(end))
}

func (s *Signals) historyResult(ctx context.Context, outcome string) {
	attr := attribute.String("portfolio.history.outcome", outcome)
	trace.SpanFromContext(ctx).SetAttributes(attr)
	s.historyResults.Add(ctx, 1, metric.WithAttributes(attr))
}

func (o Options) readHistory(ctx context.Context, slug string) ([]history.Entry, bool) {
	readCtx := ctx
	outcome := "panic"
	if s := o.Signals; s != nil {
		start := time.Now()
		var span trace.Span
		readCtx, span = s.tracer.Start(ctx, "history.read", trace.WithTimestamp(start))
		// Never defer span.End directly: it can record the recovered panic value.
		defer func() {
			end := time.Now()
			attr := attribute.String("portfolio.history.outcome", outcome)
			span.SetAttributes(attr)
			if outcome != "available" {
				span.SetStatus(codes.Error, "")
			}
			s.readDuration.Record(readCtx, end.Sub(start).Seconds(), metric.WithAttributes(attr))
			span.End(trace.WithTimestamp(end))
			s.historyResult(ctx, outcome)
		}()
	}
	records, err := o.History(readCtx, slug)
	if cause := ctx.Err(); cause != nil {
		err = cause
	}
	if o.Signals != nil {
		switch {
		case err == nil:
			outcome = "available"
		case errors.Is(err, context.DeadlineExceeded):
			outcome = "timeout"
		case errors.Is(err, context.Canceled):
			outcome = "canceled"
		default:
			outcome = "reader_error"
		}
	}
	return records, err == nil
}
