package telemetry

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
)

const previewOTLPEndpoint = "https://otlp-gateway-prod-us-west-0.grafana.net/otlp"

// PreviewTraceTransportConfig holds validated settings for preview trace transport.
// Its zero value disables transport.
type PreviewTraceTransportConfig struct {
	authorization func() string
}

// ParsePreviewTraceTransportConfig reads an explicit allowlist through lookup.
// It returns a disabled config when lookup is nil or either opt-in gate is closed.
func ParsePreviewTraceTransportConfig(lookup func(string) string) (PreviewTraceTransportConfig, error) {
	if lookup == nil || lookup("VERCEL_ENV") != "preview" || lookup("PORTFOLIO_PREVIEW_TRACES") != "enabled" {
		return PreviewTraceTransportConfig{}, nil
	}
	if lookup("PORTFOLIO_OTLP_ENDPOINT") != previewOTLPEndpoint {
		return PreviewTraceTransportConfig{}, errors.New("invalid PORTFOLIO_OTLP_ENDPOINT")
	}

	instanceID := lookup("PORTFOLIO_OTLP_INSTANCE_ID")
	if len(instanceID) == 0 || len(instanceID) > 20 || instanceID[0] == '0' {
		return PreviewTraceTransportConfig{}, errors.New("invalid PORTFOLIO_OTLP_INSTANCE_ID")
	}
	for i := 0; i < len(instanceID); i++ {
		if instanceID[i] < '0' || instanceID[i] > '9' {
			return PreviewTraceTransportConfig{}, errors.New("invalid PORTFOLIO_OTLP_INSTANCE_ID")
		}
	}

	token := lookup("PORTFOLIO_OTLP_TOKEN")
	if len(token) == 0 || len(token) > 4096 {
		return PreviewTraceTransportConfig{}, errors.New("invalid PORTFOLIO_OTLP_TOKEN")
	}
	for i := 0; i < len(token); i++ {
		if token[i] < '!' || token[i] > '~' {
			return PreviewTraceTransportConfig{}, errors.New("invalid PORTFOLIO_OTLP_TOKEN")
		}
	}

	// Keep credentials in the closure so structural formatting cannot print them.
	return PreviewTraceTransportConfig{authorization: func() string {
		return "Basic " + base64.StdEncoding.EncodeToString([]byte(instanceID+":"+token))
	}}, nil
}

func (config PreviewTraceTransportConfig) Enabled() bool {
	return config.authorization != nil
}

// TraceURL returns the trace ingestion URL, or an empty string when disabled.
func (config PreviewTraceTransportConfig) TraceURL() string {
	if !config.Enabled() {
		return ""
	}
	return previewOTLPEndpoint + "/v1/traces"
}

// Authorization returns the sensitive Basic authorization header value on demand,
// or an empty string when disabled.
func (config PreviewTraceTransportConfig) Authorization() string {
	if !config.Enabled() {
		return ""
	}
	return config.authorization()
}

// Format prints only whether transport is enabled, regardless of the format verb.
func (config PreviewTraceTransportConfig) Format(state fmt.State, _ rune) {
	if config.Enabled() {
		io.WriteString(state, "PreviewTraceTransportConfig(enabled)")
		return
	}
	io.WriteString(state, "PreviewTraceTransportConfig(disabled)")
}
