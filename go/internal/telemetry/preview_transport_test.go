package telemetry

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

func syntheticTransportEnv() map[string]string {
	return map[string]string{
		"VERCEL_ENV":                 "preview",
		"PORTFOLIO_PREVIEW_TRACES":   "enabled",
		"PORTFOLIO_OTLP_ENDPOINT":    "https://otlp-gateway-prod-us-west-0.grafana.net/otlp",
		"PORTFOLIO_OTLP_INSTANCE_ID": "12345678901234567890",
		"PORTFOLIO_OTLP_TOKEN":       "synthetic-token:!~",
	}
}

func TestParsePreviewTraceTransportConfigDisabled(t *testing.T) {
	for _, tc := range []struct{ environment, optIn string }{
		{"", "enabled"}, {"production", "enabled"}, {"Preview", "enabled"},
		{"preview ", "enabled"}, {"preview", ""}, {"preview", "Enabled"},
		{"preview", "enabled "}, {"preview", "true"},
	} {
		config, err := ParsePreviewTraceTransportConfig(func(key string) string {
			switch key {
			case "VERCEL_ENV":
				return tc.environment
			case "PORTFOLIO_PREVIEW_TRACES":
				return tc.optIn
			default:
				t.Fatalf("disabled transport read %s", key)
				return ""
			}
		})
		if err != nil || config.Enabled() || config.TraceURL() != "" || config.Authorization() != "" {
			t.Errorf("transport should be disabled for %q and %q", tc.environment, tc.optIn)
		}
	}
	config, err := ParsePreviewTraceTransportConfig(nil)
	if err != nil || config.Enabled() {
		t.Fatal("nil lookup should disable transport")
	}
}

func TestParsePreviewTraceTransportConfigRejectsMalformedValues(t *testing.T) {
	for _, tc := range []struct {
		key    string
		values []string
	}{
		{"PORTFOLIO_OTLP_ENDPOINT", []string{
			"", " " + previewOTLPEndpoint, previewOTLPEndpoint + "/", previewOTLPEndpoint + "/v1/traces",
			previewOTLPEndpoint + "?synthetic", previewOTLPEndpoint + "#synthetic",
			strings.Replace(previewOTLPEndpoint, "https:", "http:", 1),
			strings.Replace(previewOTLPEndpoint, ".net/", ".net:443/", 1),
			strings.Replace(previewOTLPEndpoint, "https://", "https://synthetic@", 1),
			strings.Replace(previewOTLPEndpoint, "us-west-0", "us-east-0", 1),
		}},
		{"PORTFOLIO_OTLP_INSTANCE_ID", []string{"", "0", "01", "+1", "1 ", "1a", "١", strings.Repeat("1", 21)}},
		{"PORTFOLIO_OTLP_TOKEN", []string{"", "synthetic space", "synthetic\t", "synthetic\n", "synthetic\x00", "synthetic\x7f", "syntheticé", strings.Repeat("!", 4097)}},
	} {
		for i, value := range tc.values {
			t.Run(fmt.Sprintf("%s/%d", tc.key, i), func(t *testing.T) {
				env := syntheticTransportEnv()
				env[tc.key] = value
				config, err := ParsePreviewTraceTransportConfig(func(key string) string { return env[key] })
				if err == nil || err.Error() != "invalid "+tc.key {
					t.Fatal("expected fixed validation error")
				}
				if config.Enabled() || config.TraceURL() != "" || config.Authorization() != "" {
					t.Fatal("malformed transport config must be disabled")
				}
			})
		}
	}
}

func TestParsePreviewTraceTransportConfigEnabled(t *testing.T) {
	for _, credentials := range []struct{ instanceID, token string }{
		{"1", "!"},
		{"12345678901234567890", "synthetic-token:!~"},
		{"99999999999999999999", strings.Repeat("~", 4096)},
	} {
		env := syntheticTransportEnv()
		env["PORTFOLIO_OTLP_INSTANCE_ID"] = credentials.instanceID
		env["PORTFOLIO_OTLP_TOKEN"] = credentials.token
		config, err := ParsePreviewTraceTransportConfig(func(key string) string {
			value, ok := env[key]
			if !ok {
				t.Fatalf("unexpected lookup for %s", key)
			}
			return value
		})
		if err != nil || !config.Enabled() {
			t.Fatal("expected valid, enabled transport")
		}
		if config.TraceURL() != "https://otlp-gateway-prod-us-west-0.grafana.net/otlp/v1/traces" {
			t.Fatal("unexpected trace ingestion URL")
		}
		wantAuthorization := "Basic " + base64.StdEncoding.EncodeToString([]byte(credentials.instanceID+":"+credentials.token))
		if config.Authorization() != wantAuthorization {
			t.Fatal("unexpected authorization value")
		}
		for _, format := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x"} {
			for _, value := range []any{config, &config} {
				if fmt.Sprintf(format, value) != "PreviewTraceTransportConfig(enabled)" {
					t.Errorf("format %s must expose only enabled state", format)
				}
			}
		}
	}
}
