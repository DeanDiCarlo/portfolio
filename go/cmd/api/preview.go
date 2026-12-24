package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/DeanDiCarlo/portfolio/go/internal/api"
	"github.com/DeanDiCarlo/portfolio/go/internal/history"
	"github.com/DeanDiCarlo/portfolio/go/internal/observatory"
	"github.com/DeanDiCarlo/portfolio/go/internal/telemetry"
	"go.opentelemetry.io/otel/metric/noop"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const previewLifecycleTimeout = 2 * time.Second

type previewOptions struct {
	trace         telemetry.PreviewTraceConfig
	upstreamToken string
	// The preview reader is supplied independently from ordinary history.
	history api.HistoryReader
	// The local factory must honor cancellation. Ownership of a returned
	// exporter transfers to the caller even if initialization fails.
	newExporter func(context.Context) (sdktrace.SpanExporter, error)
}

func loadPreviewOptions(lookup func(string) string) previewOptions {
	if lookup("VERCEL_ENV") != "preview" ||
		lookup("VERCEL_GIT_COMMIT_REF") != "feat/protected-trace-preview" ||
		lookup("PORTFOLIO_PREVIEW_TRACES") != "enabled" {
		return previewOptions{}
	}

	upstreamToken := lookup("PORTFOLIO_SYNTHETIC_UPSTREAM_TOKEN")
	if !api.SyntheticHistoryEnabled("preview", upstreamToken) {
		slog.Warn("invalid synthetic preview trace configuration")
		return previewOptions{}
	}

	transport, err := telemetry.ParsePreviewTraceTransportConfig(lookup)
	if err != nil || !transport.Enabled() {
		slog.Warn("invalid synthetic preview trace configuration")
		return previewOptions{}
	}

	return previewOptions{
		trace:         telemetry.PreviewTraceConfig{Environment: "preview", SyntheticOnly: true},
		upstreamToken: upstreamToken,
		history: func(context.Context, string) ([]history.Entry, error) {
			return nil, nil
		},
		newExporter: telemetry.PreviewTraceExporterFactory(transport),
	}
}

func serveAPI(ctx context.Context, server *http.Server, ln net.Listener, grace time.Duration, snapshot observatory.Snapshot, opts api.Options, preview previewOptions) error {
	handler, shutdown := buildHandler(ctx, snapshot, opts, preview)
	server.Handler = handler
	defer func() {
		if err := shutdown(); err != nil {
			slog.Warn("synthetic preview trace shutdown failed")
		}
	}()
	return serve(ctx, server, ln, grace)
}

func buildHandler(ctx context.Context, snapshot observatory.Snapshot, opts api.Options, preview previewOptions) (http.Handler, func() error) {
	opts.Signals = nil
	fallback := func() (http.Handler, func() error) {
		ordinary := api.NewHandlerWithOptions(snapshot, opts)
		return api.WithSyntheticHistory(ordinary, nil, "", ""), func() error { return nil }
	}
	if !preview.trace.SyntheticOnly || !api.SyntheticHistoryEnabled(preview.trace.Environment, preview.upstreamToken) || preview.newExporter == nil {
		return fallback()
	}

	startup, cancel := context.WithTimeout(ctx, previewLifecycleTimeout)
	defer cancel()
	exporter, err := preview.newExporter(startup)
	if err != nil || startup.Err() != nil {
		if exporter != nil {
			discardExporter(exporter)
		}
		slog.Warn("synthetic preview trace initialization failed")
		return fallback()
	}

	tracer, shutdown, err := telemetry.NewPreviewTracer(preview.trace, exporter)
	if err != nil {
		if exporter != nil {
			discardExporter(exporter)
		}
		slog.Warn("synthetic preview trace initialization failed")
		return fallback()
	}

	signals, err := api.NewSignals(tracer, noop.NewMeterProvider().Meter("portfolio/api"))
	if err != nil {
		_ = shutdown()
		slog.Warn("synthetic preview trace initialization failed")
		return fallback()
	}
	synthetic := api.Options{History: preview.history, Signals: signals.WithTrustedHistoryParent()}
	return api.NewSyntheticHistoryHandler(snapshot, opts, synthetic, preview.trace.Environment, preview.upstreamToken), shutdown
}

func discardExporter(exporter sdktrace.SpanExporter) {
	ctx, cancel := context.WithTimeout(context.Background(), previewLifecycleTimeout)
	defer cancel()
	_ = exporter.Shutdown(ctx)
}
