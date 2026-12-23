package api

import (
	"context"
	"crypto/subtle"
	"net/http"
	"regexp"
	"strings"

	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

const (
	syntheticHistoryPath    = "/api/v1/projects/portfolio/history"
	syntheticRequestHeader  = "X-Portfolio-Synthetic"
	syntheticUpstreamHeader = "X-Portfolio-Synthetic-Upstream"
	traceparentHeader       = "Traceparent"
)

var (
	syntheticTokenPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
	// Node's W3C propagator emits version 00 with lowercase hex and no suffix.
	nodeTraceparentPattern = regexp.MustCompile(`^00-[0-9a-f]{32}-[0-9a-f]{16}-[0-9a-f]{2}$`)
)

// SyntheticHistoryEnabled checks the configuration before allocating preview resources.
func SyntheticHistoryEnabled(environment, upstreamToken string) bool {
	return environment == "preview" && syntheticTokenPattern.MatchString(upstreamToken)
}

// WithSyntheticHistory routes authenticated preview traffic to synthetic. The
// ordinary handler must be uninstrumented. A missing synthetic handler or
// invalid configuration leaves only ordinary handling available.
func WithSyntheticHistory(ordinary, synthetic http.Handler, environment, upstreamToken string) http.Handler {
	enabled := synthetic != nil && SyntheticHistoryEnabled(environment, upstreamToken)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clean := r.Clone(trace.ContextWithSpanContext(r.Context(), trace.SpanContext{}))
		var credentials, parents []string
		for name, values := range clean.Header {
			switch {
			case strings.EqualFold(name, syntheticUpstreamHeader):
				credentials = append(credentials, values...)
			case strings.EqualFold(name, traceparentHeader):
				parents = append(parents, values...)
			case strings.EqualFold(name, syntheticRequestHeader),
				strings.EqualFold(name, "Tracestate"), strings.EqualFold(name, "Baggage"):
			default:
				continue
			}
			delete(clean.Header, name)
		}

		if enabled && canonicalSyntheticHistory(r) &&
			len(credentials) == 1 && subtle.ConstantTimeCompare([]byte(credentials[0]), []byte(upstreamToken)) == 1 &&
			len(parents) == 1 && validNodeTraceparent(parents[0]) {
			clean.Header.Set(traceparentHeader, parents[0])
			synthetic.ServeHTTP(w, clean)
			return
		}
		ordinary.ServeHTTP(w, clean)
	})
}

func canonicalSyntheticHistory(r *http.Request) bool {
	return r.Method == http.MethodGet && r.RequestURI == syntheticHistoryPath &&
		r.URL.Path == syntheticHistoryPath && r.URL.RawPath == "" && r.URL.Opaque == "" &&
		r.URL.RawQuery == "" && !r.URL.ForceQuery && r.URL.Fragment == ""
}

func validNodeTraceparent(value string) bool {
	if !nodeTraceparentPattern.MatchString(value) {
		return false
	}
	ctx := propagation.TraceContext{}.Extract(context.Background(), propagation.MapCarrier{"traceparent": value})
	return trace.SpanContextFromContext(ctx).IsValid()
}
