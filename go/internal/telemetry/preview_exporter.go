package telemetry

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptrace"
	"time"

	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	collector "go.opentelemetry.io/proto/otlp/collector/trace/v1"
	"google.golang.org/protobuf/proto"
)

const (
	previewExportTimeout = time.Second
	maxPreviewBatch      = 64
	maxPreviewResponse   = 64 << 10
)

var errPreviewExport = errors.New("preview trace export failed")

// PreviewTraceExporterFactory binds validated transport settings to the preview
// handler's startup callback. Creating the exporter does not contact the receiver.
func PreviewTraceExporterFactory(config PreviewTraceTransportConfig) func(context.Context) (sdktrace.SpanExporter, error) {
	return func(ctx context.Context) (sdktrace.SpanExporter, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if !config.Enabled() {
			return nil, errors.New("preview trace transport is disabled")
		}

		protocols := new(http.Protocols)
		protocols.SetHTTP1(true)
		// A fresh direct connection for each batch avoids transport replays
		// on stale pooled connections. HTTP/2 stream retries are disabled too.
		transport := &http.Transport{
			Protocols:              protocols,
			DisableKeepAlives:      true,
			DisableCompression:     true,
			MaxResponseHeaderBytes: maxPreviewResponse,
		}
		lifetime, stop := context.WithCancel(context.Background())
		return &previewTraceExporter{
			config: config,
			client: &http.Client{
				Transport: transport,
				Timeout:   previewExportTimeout,
				CheckRedirect: func(*http.Request, []*http.Request) error {
					return http.ErrUseLastResponse
				},
			},
			logger:   slog.Default(),
			lifetime: lifetime,
			stop:     stop,
		}, nil
	}
}

type previewTraceExporter struct {
	config   PreviewTraceTransportConfig
	client   *http.Client
	logger   *slog.Logger
	lifetime context.Context
	stop     context.CancelFunc
}

func (e *previewTraceExporter) ExportSpans(ctx context.Context, spans []sdktrace.ReadOnlySpan) error {
	ctx, cancel := context.WithTimeout(ctx, previewExportTimeout)
	defer cancel()
	if e.lifetime.Err() != nil {
		return context.Canceled
	}
	stop := context.AfterFunc(e.lifetime, cancel)
	defer stop()
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(spans) > maxPreviewBatch {
		return errPreviewExport
	}

	payload, dropped := projectPreviewBatch(spans)
	if payload == nil {
		if dropped {
			return errPreviewExport
		}
		return nil
	}
	body, err := proto.Marshal(payload)
	if err != nil {
		return errPreviewExport
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.config.TraceURL(), bytes.NewReader(body))
	if err != nil {
		return errPreviewExport
	}
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/x-protobuf")
	req.Header.Set("Authorization", e.config.Authorization())
	// Only fixed diagnostics on the exporter worker. Never include request or receiver data.
	e.logger.Info("preview trace export", "stage", "attempt")
	// Neither callback proves remote receipt. WroteRequest may precede a
	// buffered network flush. Keep callback data out of diagnostics.
	events := &httptrace.ClientTrace{
		GotConn: func(httptrace.GotConnInfo) {
			e.logger.Info("preview trace export", "stage", "connected")
		},
		WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				e.logger.Info("preview trace export", "stage", "request_written")
			}
		},
	}
	resp, err := e.client.Do(req.WithContext(httptrace.WithClientTrace(ctx, events)))
	if err != nil {
		e.logger.Warn("preview trace export", "stage", "transport_failure")
		return previewRequestError(ctx)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		e.logger.Warn("preview trace export", "stage", "http_failure")
		return errPreviewExport
	}
	reply, err := io.ReadAll(io.LimitReader(resp.Body, maxPreviewResponse+1))
	if err != nil {
		e.logger.Warn("preview trace export", "stage", "read_failure")
		return previewRequestError(ctx)
	}
	var result collector.ExportTraceServiceResponse
	if len(reply) > maxPreviewResponse || proto.Unmarshal(reply, &result) != nil ||
		result.GetPartialSuccess().GetRejectedSpans() != 0 ||
		result.GetPartialSuccess().GetErrorMessage() != "" || dropped {
		e.logger.Warn("preview trace export", "stage", "incomplete")
		return errPreviewExport
	}
	e.logger.Info("preview trace export", "stage", "acknowledged")
	return nil
}

func previewRequestError(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return errPreviewExport
}

func (e *previewTraceExporter) Shutdown(ctx context.Context) error {
	e.stop()
	e.client.CloseIdleConnections()
	return ctx.Err()
}
