package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

type requestIDKey struct{}

func RequestID(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

type response struct {
	header http.Header
	status int
	body   bytes.Buffer
	route  string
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
		}
		p.route = r.Pattern
	}()
	next.ServeHTTP(p, r)
	p.WriteHeader(http.StatusOK)
	return p
}

func lifecycle(next http.Handler, logger *slog.Logger, timeout time.Duration, limit *limiter) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		var b [16]byte
		rand.Read(b[:])
		id := hex.EncodeToString(b[:])
		ctx, cancel := context.WithTimeout(context.WithValue(r.Context(), requestIDKey{}, id), timeout)
		defer cancel()

		var p *response
		if ctx.Err() == nil {
			if !limit.allow(time.Now()) {
				p = failure(http.StatusTooManyRequests, "rate_limited", "Too many requests")
				p.header.Set("Retry-After", "1")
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

		route := "unmatched"
		if p != nil && p.route != "" && p.route != "/" {
			route = p.route
		}
		method := "OTHER"
		if r.Method == http.MethodGet || r.Method == http.MethodHead {
			method = r.Method
		}
		var status int
		outcome := "canceled"
		switch ctx.Err() {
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
		logger.InfoContext(ctx, "http request", "request_id", id, "method", method, "route", route,
			"status", status, "duration_ms", float64(time.Since(start))/float64(time.Millisecond), "outcome", outcome)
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
