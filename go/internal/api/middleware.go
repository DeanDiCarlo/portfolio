package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"go.opentelemetry.io/otel/trace"
)

type requestIDKey struct{}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

type response struct {
	header    http.Header
	status    int
	body      bytes.Buffer
	route     string
	recovered bool
}

func (p *response) Header() http.Header { return p.header }

func (p *response) WriteHeader(code int) {
	if p.status == 0 {
		p.status = code
	}
}

func (p *response) Write(b []byte) (int, error) {
	p.WriteHeader(http.StatusOK)
	return p.body.Write(b)
}

func failure(status int, code, message string) *response {
	p := &response{header: make(http.Header)}
	writeError(p, status, code, message)
	return p
}

func execute(next http.Handler, r *http.Request) (p *response) {
	p = &response{header: make(http.Header)}
	defer func() {
		if recover() != nil {
			p = failure(http.StatusInternalServerError, "internal_error", "Internal server error")
			p.recovered = true
		}
		p.route = r.Pattern
	}()
	next.ServeHTTP(p, r)
	p.WriteHeader(http.StatusOK)
	return p
}

func canonicalPath(r *http.Request) bool {
	escaped := r.URL.EscapedPath()
	return strings.HasPrefix(escaped, "/") && escaped == path.Clean(escaped)
}

func lifecycle(next *http.ServeMux, logger *slog.Logger, timeout time.Duration, limit *limiter, signals *Signals) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		var b [16]byte
		// Go 1.25 guarantees a full read or terminates the process; there is no recoverable error.
		rand.Read(b[:])
		id := hex.EncodeToString(b[:])
		ctx, cancel := context.WithTimeout(context.WithValue(r.Context(), requestIDKey{}, id), timeout)
		defer cancel()
		var span trace.Span
		if signals != nil {
			ctx, span = signals.tracer.Start(ctx, "HTTP", trace.WithNewRoot(), trace.WithSpanKind(trace.SpanKindServer), trace.WithTimestamp(start))
		}

		pathOK := canonicalPath(r)
		var p *response
		if ctx.Err() == nil {
			if !limit.allow(time.Now()) {
				p = failure(http.StatusTooManyRequests, "rate_limited", "Too many requests")
				p.header.Set("Retry-After", "1")
			} else if !pathOK {
				p = failure(http.StatusNotFound, routeNotFoundCode, routeNotFoundMessage)
			} else {
				done := make(chan *response, 1)
				req := r.Clone(ctx)
				go func() { done <- execute(next, req) }()
				select {
				case p = <-done:
				case <-ctx.Done():
				}
			}
		}

		ctxErr := ctx.Err()
		route := ""
		if p != nil {
			route = p.route
		}
		if route == "" && pathOK && (ctxErr != nil || (p != nil && p.status == http.StatusTooManyRequests)) {
			// The mux populates Pattern on the worker's clone, which may still be running.
			_, route = next.Handler(r)
		}
		if route == "" || route == "/" {
			route = "unmatched"
		}
		method := "OTHER"
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			method = r.Method
		}
		var status int
		var outcome string
		switch ctxErr {
		case context.Canceled:
			p = failure(http.StatusServiceUnavailable, "request_canceled", "Request canceled")
			status = finish(w, r, p, id)
			outcome = "canceled"
		case context.DeadlineExceeded:
			p = failure(http.StatusServiceUnavailable, "request_timeout", "Request timed out")
			status = finish(w, r, p, id)
			outcome = "timeout"
		case nil:
			status = finish(w, r, p, id)
			switch {
			case status == http.StatusTooManyRequests:
				outcome = "rate_limited"
			case status >= 500:
				outcome = "server_error"
			case status >= 400:
				outcome = "client_error"
			default:
				outcome = "success"
			}
		}
		end := time.Now()
		attrs := make([]slog.Attr, 0, 8)
		attrs = append(attrs,
			slog.String("request_id", id),
			slog.String("method", method),
			slog.String("route", route),
			slog.Int("status", status),
			slog.Float64("duration_ms", float64(end.Sub(start))/float64(time.Millisecond)),
			slog.String("outcome", outcome),
		)
		if signals != nil {
			// A no-op tracer can preserve an inherited sampled ID without recording a server span.
			if sc := span.SpanContext(); span.IsRecording() && sc.IsValid() && sc.IsSampled() {
				attrs = append(attrs, slog.String("trace_id", sc.TraceID().String()), slog.String("span_id", sc.SpanID().String()))
			}
			signals.finishHTTP(ctx, span, method, route, status, outcome, p.recovered, start, end)
		}
		logger.LogAttrs(ctx, slog.LevelInfo, "http request", attrs...)
	})
}

type limiter struct {
	mu          sync.Mutex
	initialized bool
	last        time.Time
	credit      time.Duration
}

func (l *limiter) allow(now time.Time) bool {
	const token, burst, rate = time.Second, 60 * time.Second, 30
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.initialized {
		l.initialized = true
		l.last, l.credit = now, burst
	} else if now.After(l.last) {
		l.credit = min(burst, l.credit+min(now.Sub(l.last), burst/rate)*rate)
		l.last = now
	}
	if l.credit < token {
		return false
	}
	l.credit -= token
	return true
}
