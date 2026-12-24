package telemetry

import (
	"strconv"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	resource "go.opentelemetry.io/proto/otlp/resource/v1"
	otlp "go.opentelemetry.io/proto/otlp/trace/v1"
)

const previewHistoryRoute = "/api/v1/projects/{slug}/history"

func projectPreviewBatch(spans []sdktrace.ReadOnlySpan) (*collector.ExportTraceServiceRequest, bool) {
	scope := &otlp.ScopeSpans{Scope: &common.InstrumentationScope{Name: traceScope}}
	dropped := false
	for _, span := range spans {
		projected := projectPreviewSpan(span)
		if projected == nil {
			dropped = true
			continue
		}
		scope.Spans = append(scope.Spans, projected)
	}
	if len(scope.Spans) == 0 {
		return nil, dropped
	}
	return &collector.ExportTraceServiceRequest{ResourceSpans: []*otlp.ResourceSpans{{
		Resource:   &resource.Resource{Attributes: []*common.KeyValue{previewString("service.name", traceService)}},
		ScopeSpans: []*otlp.ScopeSpans{scope},
	}}}, dropped
}

func projectPreviewSpan(span sdktrace.ReadOnlySpan) *otlp.Span {
	if span == nil || span.InstrumentationScope().Name != traceScope {
		return nil
	}
	sc := span.SpanContext()
	start, end := span.StartTime().UnixNano(), span.EndTime().UnixNano()
	if !sc.IsValid() || !sc.IsSampled() || start <= 0 || end < start {
		return nil
	}
	name := span.Name()
	traceID, spanID := sc.TraceID(), sc.SpanID()
	projected := &otlp.Span{
		Name: name, TraceId: traceID[:], SpanId: spanID[:],
		StartTimeUnixNano: uint64(start), EndTimeUnixNano: uint64(end),
		Flags: uint32(trace.FlagsSampled),
	}
	if parent := span.Parent(); parent.IsValid() && parent.TraceID() == traceID {
		id := parent.SpanID()
		projected.ParentSpanId = id[:]
	}
	switch {
	case name == "GET "+previewHistoryRoute && span.SpanKind() == trace.SpanKindServer:
		projected.Kind = otlp.Span_SPAN_KIND_SERVER
	case name == "history.read" && span.SpanKind() == trace.SpanKindInternal:
		projected.Kind = otlp.Span_SPAN_KIND_INTERNAL
	default:
		return nil
	}
	if span.Status().Code == codes.Error {
		projected.Status = &otlp.Status{Code: otlp.Status_STATUS_CODE_ERROR}
	}
	for _, attr := range span.Attributes() {
		if field := projectPreviewAttribute(projected.Kind, attr); field != nil {
			projected.Attributes = append(projected.Attributes, field)
		}
	}
	return projected
}

func projectPreviewAttribute(kind otlp.Span_SpanKind, attr attribute.KeyValue) *common.KeyValue {
	server := kind == otlp.Span_SPAN_KIND_SERVER
	key, value := string(attr.Key), attr.Value
	if key == "http.response.status_code" && server && value.Type() == attribute.INT64 {
		status := value.AsInt64()
		if status >= 100 && status <= 599 {
			return &common.KeyValue{Key: key, Value: &common.AnyValue{Value: &common.AnyValue_IntValue{IntValue: status}}}
		}
	}
	if value.Type() != attribute.STRING {
		return nil
	}
	field := value.AsString()
	switch key {
	case "http.request.method":
		if server && field == "GET" {
			return previewString(key, field)
		}
	case "http.route":
		if server && field == previewHistoryRoute {
			return previewString(key, field)
		}
	case "error.type":
		if server && len(field) == 3 {
			if status, err := strconv.Atoi(field); err == nil && status >= 500 && status <= 599 {
				return previewString(key, field)
			}
		}
	case "portfolio.request.outcome":
		if server {
			switch field {
			case "success", "client_error", "server_error", "rate_limited", "panic", "timeout", "canceled":
				return previewString(key, field)
			}
		}
	case "portfolio.history.outcome":
		switch field {
		case "available", "reader_error", "panic", "timeout", "canceled":
			return previewString(key, field)
		case "not_configured", "configuration_invalid":
			if server {
				return previewString(key, field)
			}
		}
	}
	return nil
}

func previewString(key, value string) *common.KeyValue {
	return &common.KeyValue{Key: key, Value: &common.AnyValue{Value: &common.AnyValue_StringValue{StringValue: value}}}
}
