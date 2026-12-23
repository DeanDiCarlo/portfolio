//go:build integration

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DeanDiCarlo/portfolio/go/internal/history"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	collectorlogpb "go.opentelemetry.io/proto/otlp/collector/logs/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	logpb "go.opentelemetry.io/proto/otlp/logs/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	"google.golang.org/protobuf/proto"
)

type historyLogLine struct {
	requestLog
	Time    time.Time `json:"time"`
	Message string    `json:"msg"`
	Level   string    `json:"level"`
}

func logString(value string) *commonpb.AnyValue {
	return &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: value}}
}

// projectHistoryLog is a local experiment for the history fallback only.
func projectHistoryLog(line historyLogLine) *logpb.LogRecord {
	if line.Message != "http request" || line.Level != "INFO" || line.Method != http.MethodGet ||
		line.Route != historyRoute || line.Status != http.StatusOK || line.Outcome != "success" ||
		line.Time.UnixNano() <= 0 || line.Duration < 0 {
		return nil
	}
	record := &logpb.LogRecord{
		TimeUnixNano:   uint64(line.Time.UnixNano()),
		SeverityNumber: logpb.SeverityNumber_SEVERITY_NUMBER_INFO,
		Body:           logString("http request"),
		Attributes: []*commonpb.KeyValue{
			{Key: "method", Value: logString(line.Method)},
			{Key: "route", Value: logString(line.Route)},
			{Key: "status", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_IntValue{IntValue: int64(line.Status)}}},
			{Key: "duration_ms", Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_DoubleValue{DoubleValue: line.Duration}}},
			{Key: "outcome", Value: logString(line.Outcome)},
		},
	}
	if line.TraceID == "" && line.SpanID == "" {
		return record
	}
	traceID, traceErr := trace.TraceIDFromHex(line.TraceID)
	spanID, spanErr := trace.SpanIDFromHex(line.SpanID)
	if traceErr != nil || spanErr != nil {
		return nil
	}
	record.TraceId, record.SpanId, record.Flags = traceID[:], spanID[:], uint32(trace.FlagsSampled)
	return record
}

func TestOTLPStructuredLogs(t *testing.T) {
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal("could not load synthetic snapshot")
	}
	for _, tc := range []struct {
		name         string
		sampler      sdktrace.Sampler
		receiverCode int
	}{
		{"off", nil, 0},
		{"accepted_sampled", sdktrace.AlwaysSample(), http.StatusOK},
		{"rejected_sampled", sdktrace.AlwaysSample(), http.StatusBadRequest},
		{"accepted_unsampled", sdktrace.NeverSample(), http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var capture bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&capture, nil))
			logger.Info("Observatory API listening", "address", "synthetic-private-startup")
			var calls atomic.Int32
			opts := Options{History: func(context.Context, string) ([]history.Entry, error) {
				calls.Add(1)
				return nil, errors.New("synthetic-private-reader")
			}}
			var fixture signalFixture
			if tc.sampler != nil {
				fixture = newTestSignals(t, sdktrace.WithSampler(tc.sampler))
				opts.Signals = fixture.signals
			}
			handler := lifecycle(routes(s, opts), logger, 2*time.Second, &limiter{}, opts.Signals)
			r := httptest.NewRequestWithContext(t.Context(), http.MethodGet,
				"/api/v1/projects/zeta/history?value=synthetic-private-query", strings.NewReader("synthetic-private-body"))
			forgedTrace, forgedSpan := trace.TraceID{1}, trace.SpanID{1}
			r.Header.Set("Traceparent", "00-"+forgedTrace.String()+"-"+forgedSpan.String()+"-01")
			r.Header.Set("Authorization", "Bearer synthetic-private-auth")
			r.Header.Set("X-Request-ID", "synthetic-private-request-id")
			r.Header.Set("Baggage", "key=synthetic-private-baggage")
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			if calls.Load() != 1 || w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("expected one history read and an uncached fallback")
			}
			assertJSON(t, w.Body.Bytes(), `{"slug":"zeta","status":"unavailable","history":null}`)

			dec := json.NewDecoder(&capture)
			var startup, terminal historyLogLine
			if dec.Decode(&startup) != nil || dec.Decode(&terminal) != nil {
				t.Fatal("could not decode startup and terminal records")
			}
			assertEndOfLog(t, dec)
			if projectHistoryLog(startup) != nil {
				t.Fatal("startup log was eligible for export")
			}
			record := projectHistoryLog(terminal)
			if record == nil || terminal.RequestID == "" || terminal.RequestID != w.Header().Get("X-Request-ID") {
				t.Fatal("expected one terminal log with the local request ID")
			}
			if tc.receiverCode == 0 {
				if len(record.TraceId) != 0 || len(record.SpanId) != 0 || record.Flags != 0 {
					t.Fatal("disabled signals produced a correlation ID")
				}
				t.Log("HTTP 200 fallback | reads=1 | local terminal logs=1 | export off")
				return
			}

			batch := receiveHistoryLog(t, record, tc.receiverCode, terminal.RequestID, forgedTrace, forgedSpan)
			log := assertDecodedHistoryLog(t, batch, terminal)
			sampled := tc.name != "accepted_unsampled"
			if sampled {
				server, _ := fixture.assertHTTP(t, httpObservation{"GET " + historyRoute, "GET", historyRoute, "success", 200}, "reader_error")
				sc := server.SpanContext()
				traceID, spanID := sc.TraceID(), sc.SpanID()
				spans := fixture.recorder.Ended()
				if !bytes.Equal(log.TraceId, traceID[:]) || !bytes.Equal(log.SpanId, spanID[:]) ||
					log.Flags != uint32(trace.FlagsSampled) || len(spans) != 2 {
					t.Fatal("log did not correlate to the sampled server span")
				}
				child := spans[0]
				assertSignalSpan(t, child, "history.read", codes.Error, []attribute.KeyValue{
					attribute.String("portfolio.history.outcome", "reader_error"),
				})
				if child.Parent().SpanID() != spanID || child.SpanContext().TraceID() != traceID {
					t.Fatal("history read did not belong to the correlated server span")
				}
				public := fmt.Sprint(w.Header()) + w.Body.String()
				if strings.Contains(public, traceID.String()) || strings.Contains(public, spanID.String()) {
					t.Fatal("public response contained trace correlation")
				}
			} else if len(log.TraceId) != 0 || len(log.SpanId) != 0 || log.Flags != 0 || len(fixture.recorder.Ended()) != 0 {
				t.Fatal("unsampled traffic produced a correlation ID or exported span")
			}
			t.Logf("HTTP 200 fallback | reads=1 | decoded terminal logs=1 | correlated=%t | receiver HTTP %d", sampled, tc.receiverCode)
		})
	}
}

func receiveHistoryLog(t *testing.T, record *logpb.LogRecord, status int, requestID string, forgedTrace trace.TraceID, forgedSpan trace.SpanID) *collectorlogpb.ExportLogsServiceRequest {
	t.Helper()
	decoded := make(chan *collectorlogpb.ExportLogsServiceRequest, 1)
	receiver := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		batch := &collectorlogpb.ExportLogsServiceRequest{}
		if !decodeOTLP(t, w, r, "/v1/logs", batch) {
			return
		}
		wire, err := proto.Marshal(batch)
		if err != nil || bytes.Contains(wire, []byte(requestID)) || bytes.Contains(wire, []byte("zeta")) ||
			bytes.Contains(wire, []byte(forgedTrace.String())) || bytes.Contains(wire, []byte(forgedSpan.String())) {
			t.Error("receiver saw private data in log payload")
		}
		select {
		case decoded <- batch:
		default:
			t.Error("duplicate log export")
		}
		w.Header().Set("Content-Type", otlpContentType)
		w.WriteHeader(status)
	}))
	defer receiver.Close()
	client := localOTLPClient(t, receiver)
	batch := &collectorlogpb.ExportLogsServiceRequest{ResourceLogs: []*logpb.ResourceLogs{{
		Resource: &resourcepb.Resource{Attributes: []*commonpb.KeyValue{{Key: "service.name", Value: logString("portfolio-api")}}},
		ScopeLogs: []*logpb.ScopeLogs{{
			Scope:      &commonpb.InstrumentationScope{Name: "portfolio/api"},
			LogRecords: []*logpb.LogRecord{record},
		}},
	}}}
	body, err := proto.Marshal(batch)
	if err != nil {
		t.Fatal("could not encode log export")
	}
	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, receiver.URL+"/v1/logs", bytes.NewReader(body))
	if err != nil {
		t.Fatal("could not construct local log export")
	}
	r.Header.Set("Content-Type", otlpContentType)
	response, err := client.Do(r)
	if err != nil {
		t.Fatal("local log transport failed")
	}
	defer response.Body.Close()
	if response.StatusCode != status {
		t.Fatal("unexpected log receiver status")
	}
	select {
	case batch := <-decoded:
		return batch
	default:
		t.Fatal("receiver did not decode a log batch")
		return nil
	}
}

func assertDecodedHistoryLog(t *testing.T, batch *collectorlogpb.ExportLogsServiceRequest, line historyLogLine) *logpb.LogRecord {
	t.Helper()
	resources := batch.GetResourceLogs()
	if len(resources) != 1 || resources[0].GetSchemaUrl() != "" ||
		!otlpAttributesMatch(resources[0].GetResource().GetAttributes(), map[string]any{"service.name": "portfolio-api"}) {
		t.Fatal("unexpected log resource")
	}
	scopes := resources[0].GetScopeLogs()
	if len(scopes) != 1 || scopes[0].GetSchemaUrl() != "" ||
		!proto.Equal(scopes[0].GetScope(), &commonpb.InstrumentationScope{Name: "portfolio/api"}) {
		t.Fatal("unexpected log scope")
	}
	records := scopes[0].GetLogRecords()
	if len(records) != 1 {
		t.Fatal("expected one OTLP log record")
	}
	log := records[0]
	if log.GetTimeUnixNano() != uint64(line.Time.UnixNano()) || log.GetSeverityNumber() != logpb.SeverityNumber_SEVERITY_NUMBER_INFO ||
		log.GetBody().GetStringValue() != "http request" || log.GetObservedTimeUnixNano() != 0 ||
		log.GetSeverityText() != "" || log.GetEventName() != "" || log.GetDroppedAttributesCount() != 0 {
		t.Fatal("unexpected log metadata")
	}
	var fields []*commonpb.KeyValue
	durations := 0
	for _, field := range log.GetAttributes() {
		if field.GetKey() == "duration_ms" {
			value, ok := field.GetValue().GetValue().(*commonpb.AnyValue_DoubleValue)
			if !ok || value.DoubleValue <= 0 || value.DoubleValue != line.Duration {
				t.Fatal("unexpected log duration")
			}
			durations++
		} else {
			fields = append(fields, field)
		}
	}
	if durations != 1 || !otlpAttributesMatch(fields, map[string]any{
		"method": "GET", "route": historyRoute, "status": int64(200), "outcome": "success",
	}) {
		t.Fatal("unexpected log attributes")
	}
	return log
}
