package telemetry

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	common "go.opentelemetry.io/proto/otlp/common/v1"
	otlp "go.opentelemetry.io/proto/otlp/trace/v1"
	"google.golang.org/protobuf/proto"
)

const previewCanary = "unreviewed-preview-canary"

func localPreviewExporter(t *testing.T, handler http.HandlerFunc) *previewTraceExporter {
	t.Helper()
	receiver := httptest.NewTLSServer(handler)
	t.Cleanup(receiver.Close)
	config, err := ParsePreviewTraceTransportConfig(func(key string) string { return syntheticTransportEnv()[key] })
	if err != nil {
		t.Fatal(err)
	}
	startup, cancel := context.WithCancel(t.Context())
	exporter, err := PreviewTraceExporterFactory(config)(startup)
	cancel()
	if err != nil {
		t.Fatal(err)
	}
	e := exporter.(*previewTraceExporter)
	transport := e.client.Transport.(*http.Transport)
	if transport.Proxy != nil || !transport.DisableKeepAlives || !transport.Protocols.HTTP1() || transport.Protocols.HTTP2() {
		t.Fatal("transport allows ambient routing or pooled connections")
	}
	transport.TLSClientConfig = receiver.Client().Transport.(*http.Transport).TLSClientConfig.Clone()
	transport.TLSClientConfig.ServerName = "example.com" // httptest certificate
	transport.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		if addr != "otlp-gateway-prod-us-west-0.grafana.net:443" {
			t.Error("unexpected dial destination")
			return nil, errors.New(previewCanary)
		}
		return (&net.Dialer{}).DialContext(ctx, network, receiver.Listener.Addr().String())
	}
	t.Cleanup(func() { _ = e.Shutdown(context.Background()) })
	return e
}

func previewTestSpan() tracetest.SpanStub {
	state, _ := trace.ParseTraceState("vendor=" + previewCanary)
	now := time.Now()
	return tracetest.SpanStub{
		Name: "GET " + previewHistoryRoute, SpanKind: trace.SpanKindServer,
		SpanContext: trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: trace.TraceID{1}, SpanID: trace.SpanID{2}, TraceFlags: trace.FlagsSampled, TraceState: state,
		}),
		Parent: trace.NewSpanContext(trace.SpanContextConfig{
			TraceID: trace.TraceID{1}, SpanID: trace.SpanID{1}, TraceFlags: trace.FlagsSampled, Remote: true,
		}),
		StartTime: now, EndTime: now.Add(time.Millisecond),
		InstrumentationScope: instrumentation.Scope{Name: traceScope, Version: previewCanary, SchemaURL: previewCanary,
			Attributes: attribute.NewSet(attribute.String("scope.private", previewCanary))},
		Resource: resource.NewSchemaless(attribute.String("service.name", previewCanary)),
		Events:   []sdktrace.Event{{Name: previewCanary}},
		Links:    []sdktrace.Link{{Attributes: []attribute.KeyValue{attribute.String("link.private", previewCanary)}}},
		Status:   sdktrace.Status{Code: codes.Error, Description: previewCanary},
		Attributes: []attribute.KeyValue{
			attribute.String("http.request.method", "GET"),
			attribute.String("http.route", previewHistoryRoute),
			attribute.Int("http.response.status_code", 200),
			attribute.String("portfolio.request.outcome", "success"),
			attribute.String("portfolio.history.outcome", "reader_error"),
			attribute.String("error.type", previewCanary),
			attribute.String("url.full", previewCanary),
		},
	}
}

func TestPreviewExporterProjectsSyntheticPayload(t *testing.T) {
	t.Setenv("HTTPS_PROXY", "http://127.0.0.1:1")
	t.Setenv("OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "https://ambient.invalid/v1/traces")
	t.Setenv("OTEL_EXPORTER_OTLP_HEADERS", "X-Unreviewed="+previewCanary)
	server := previewTestSpan()
	child := server
	child.Name, child.SpanKind = "history.read", trace.SpanKindInternal
	child.Parent = server.SpanContext
	child.SpanContext = trace.NewSpanContext(trace.SpanContextConfig{TraceID: trace.TraceID{1}, SpanID: trace.SpanID{3}, TraceFlags: trace.FlagsSampled})
	child.Attributes = append(append([]attribute.KeyValue{}, server.Attributes...), attribute.String("db.query.text", previewCanary))
	unknown := server
	unknown.Name = previewCanary
	var calls atomic.Int32
	e := localPreviewExporter(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		user, password, ok := r.BasicAuth()
		env := syntheticTransportEnv()
		if !ok || user != env["PORTFOLIO_OTLP_INSTANCE_ID"] || password != env["PORTFOLIO_OTLP_TOKEN"] ||
			r.Host != "otlp-gateway-prod-us-west-0.grafana.net" || r.URL.RequestURI() != "/otlp/v1/traces" ||
			r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-protobuf" ||
			r.Header.Get("X-Unreviewed") != "" {
			t.Error("unexpected trace request routing or headers")
		}
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error("failed to read trace request")
			return
		}
		var payload collector.ExportTraceServiceRequest
		if proto.Unmarshal(data, &payload) != nil || bytes.Contains(data, []byte(previewCanary)) ||
			bytes.Contains(data, []byte(password)) || bytes.Contains(data, []byte(user)) {
			t.Error("invalid payload or sensitive fields present")
			return
		}
		groups := payload.GetResourceSpans()
		if len(groups) != 1 || len(groups[0].GetScopeSpans()) != 1 {
			t.Error("expected one resource and scope")
			return
		}
		group := groups[0].GetScopeSpans()[0]
		wantResource := previewString("service.name", traceService)
		attrs := groups[0].GetResource().GetAttributes()
		if len(attrs) != 1 || !proto.Equal(attrs[0], wantResource) || groups[0].GetSchemaUrl() != "" ||
			group.GetSchemaUrl() != "" || !proto.Equal(group.GetScope(), &common.InstrumentationScope{Name: traceScope}) {
			t.Error("unexpected resource or scope")
		}
		spans := group.GetSpans()
		if len(spans) != 2 {
			t.Error("expected two approved spans")
			return
		}
		for i, want := range []tracetest.SpanStub{server, child} {
			span := spans[i]
			tid, sid, pid := want.SpanContext.TraceID(), want.SpanContext.SpanID(), want.Parent.SpanID()
			if span.GetName() != want.Name || !bytes.Equal(span.GetTraceId(), tid[:]) ||
				!bytes.Equal(span.GetSpanId(), sid[:]) || !bytes.Equal(span.GetParentSpanId(), pid[:]) ||
				span.GetStartTimeUnixNano() != uint64(want.StartTime.UnixNano()) ||
				span.GetEndTimeUnixNano() != uint64(want.EndTime.UnixNano()) ||
				span.GetStatus().GetCode() != otlp.Status_STATUS_CODE_ERROR || span.GetStatus().GetMessage() != "" ||
				len(span.GetLinks()) != 0 || len(span.GetEvents()) != 0 || span.GetTraceState() != "" {
				t.Error("unexpected span projection")
			}
		}
		if len(spans[0].GetAttributes()) != 5 || len(spans[1].GetAttributes()) != 1 ||
			spans[0].GetKind() != otlp.Span_SPAN_KIND_SERVER || spans[1].GetKind() != otlp.Span_SPAN_KIND_INTERNAL {
			t.Error("unexpected attributes or span kinds")
		}
		w.WriteHeader(http.StatusOK)
	})
	spans := []sdktrace.ReadOnlySpan{server.Snapshot(), child.Snapshot()}
	if err := e.ExportSpans(t.Context(), spans); err != nil {
		t.Fatal(err)
	}
	if err := e.ExportSpans(t.Context(), append(spans, unknown.Snapshot())); err != errPreviewExport {
		t.Fatal("mixed batch should report a dropped span")
	}
	if err := e.ExportSpans(t.Context(), []sdktrace.ReadOnlySpan{unknown.Snapshot()}); err != errPreviewExport || calls.Load() != 2 {
		t.Fatal("an unreviewed batch should never send")
	}
}

func TestPreviewExporterReceiverFailures(t *testing.T) {
	var redirected atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { redirected.Add(1) }))
	defer target.Close()
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"redirect", 302, previewCanary},
		{"reject", 400, previewCanary},
		{"rate limit", 429, previewCanary},
		{"unavailable", 503, previewCanary},
		{"malformed success", 200, previewCanary},
		{"oversized success", 200, strings.Repeat("x", maxPreviewResponse+1)},
		{"partial success", 200, string([]byte{0x0a, 0x02, 0x08, 0x01})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			e := localPreviewExporter(t, func(w http.ResponseWriter, r *http.Request) {
				if calls.Add(1) == 1 {
					w.Header().Set("Location", target.URL+"/"+previewCanary)
					w.Header().Set("Retry-After", "0")
					w.WriteHeader(tc.status)
					_, _ = io.WriteString(w, tc.body)
				}
			})
			spans := []sdktrace.ReadOnlySpan{previewTestSpan().Snapshot()}
			if err := e.ExportSpans(t.Context(), spans); err != errPreviewExport || calls.Load() != 1 || redirected.Load() != 0 {
				t.Fatal("expected one failed attempt with a fixed diagnostic and no redirect")
			}
			if err := e.ExportSpans(t.Context(), spans); err != nil || calls.Load() != 2 {
				t.Fatal("next independent export should succeed")
			}
		})
	}
}

func TestPreviewExporterCancellationAndShutdown(t *testing.T) {
	for _, shutdown := range []bool{false, true} {
		entered := make(chan struct{})
		e := localPreviewExporter(t, func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			close(entered)
			<-r.Context().Done()
		})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		spans := []sdktrace.ReadOnlySpan{previewTestSpan().Snapshot()}
		go func() { done <- e.ExportSpans(ctx, spans) }()
		select {
		case <-entered:
		case <-time.After(2 * time.Second):
			cancel()
			t.Fatal("receiver was not contacted")
		}
		if shutdown {
			if err := e.Shutdown(t.Context()); err != nil {
				t.Fatal(err)
			}
		} else {
			cancel()
		}
		select {
		case err := <-done:
			if err != context.Canceled {
				t.Fatal("expected cancellation")
			}
		case <-time.After(2 * time.Second):
			t.Fatal("export did not exit")
		}
		cancel()
		if shutdown && e.ExportSpans(t.Context(), spans) != context.Canceled {
			t.Fatal("shutdown exporter accepted a batch")
		}
	}
}

func TestPreviewExporterFactoryRejectsDisabledAndCanceledStartup(t *testing.T) {
	if e, err := PreviewTraceExporterFactory(PreviewTraceTransportConfig{})(t.Context()); e != nil || err == nil {
		t.Fatal("disabled transport created an exporter")
	}
	config, err := ParsePreviewTraceTransportConfig(func(key string) string { return syntheticTransportEnv()[key] })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if e, err := PreviewTraceExporterFactory(config)(ctx); e != nil || err != context.Canceled {
		t.Fatal("canceled startup created an exporter")
	}
}

func TestPreviewExporterBoundsStalledResponse(t *testing.T) {
	e := localPreviewExporter(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-r.Context().Done()
	})
	start := time.Now()
	err := e.ExportSpans(t.Context(), []sdktrace.ReadOnlySpan{previewTestSpan().Snapshot()})
	if err != context.DeadlineExceeded || time.Since(start) > 2*previewExportTimeout {
		t.Fatal("stalled response exceeded the export deadline or returned an unsafe error")
	}
}

func TestPreviewExporterFlushesAfterStartupContextEnds(t *testing.T) {
	clearResourceEnv(t)
	var calls atomic.Int32
	e := localPreviewExporter(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		data, err := io.ReadAll(r.Body)
		var payload collector.ExportTraceServiceRequest
		if err != nil || proto.Unmarshal(data, &payload) != nil {
			t.Error("invalid provider shutdown payload")
			return
		}
		resources := payload.GetResourceSpans()
		if len(resources) != 1 || len(resources[0].GetScopeSpans()) != 1 ||
			len(resources[0].GetScopeSpans()[0].GetSpans()) != 1 {
			t.Error("provider shutdown did not send the expected span")
		}
	})
	tracer, shutdown, err := NewPreviewTracer(PreviewTraceConfig{Environment: "preview", SyntheticOnly: true}, e)
	if err != nil {
		t.Fatal(err)
	}
	_, span := tracer.Start(t.Context(), "GET "+previewHistoryRoute, trace.WithSpanKind(trace.SpanKindServer))
	span.End()
	if err := shutdown(); err != nil || calls.Load() != 1 {
		t.Fatal("provider shutdown should flush the pending batch once")
	}
}
