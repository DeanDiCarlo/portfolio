package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DeanDiCarlo/portfolio/go/internal/history"
)

func TestHistoryResponses(t *testing.T) {
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	const unavailable = `{"slug":"zeta","status":"unavailable","history":null}`
	const empty = `{"slug":"zeta","status":"available","history":[]}`
	const internalError = `{"error":{"code":"internal_error","message":"Internal server error"}}`
	start := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	revision := strings.Repeat("a", 40)
	version, zero := 2, 0
	for _, tc := range []struct {
		name, expected, outcome string
		opts                    Options
	}{
		{"disabled", unavailable, "not_configured", Options{}},
		{"invalid configuration", unavailable, "configuration_invalid", Options{HistoryConfigInvalid: true}},
		{"empty", empty, "available", Options{History: func(context.Context, string) ([]history.Entry, error) {
			return []history.Entry{}, nil
		}}},
		{"nil records", empty, "available", Options{History: func(context.Context, string) ([]history.Entry, error) {
			return nil, nil
		}}},
		{"populated", `{"slug":"zeta","status":"available","history":[
			{"sourceRevision":"` + revision + `","importedAt":"2026-12-17T00:00:00Z","stage":"Discovery","scopeVersion":2,"completion":0,"frozen":false},
			{"sourceRevision":"` + strings.Repeat("b", 40) + `","importedAt":"2026-12-16T23:00:00Z","stage":"Discovery","scopeVersion":null,"completion":null,"frozen":false}]}`,
			"available", Options{History: func(context.Context, string) ([]history.Entry, error) {
				return []history.Entry{
					{SourceRevision: revision, ImportedAt: start, Stage: "Discovery", ScopeVersion: &version, Completion: &zero},
					{SourceRevision: strings.Repeat("b", 40), ImportedAt: start.Add(-time.Hour), Stage: "Discovery"},
				}, nil
			}}},
		{"database error", unavailable, "reader_error", Options{History: func(context.Context, string) ([]history.Entry, error) {
			return nil, errors.New("synthetic private database error")
		}}},
		{"late result", unavailable, "timeout", Options{History: func(ctx context.Context, _ string) ([]history.Entry, error) {
			<-ctx.Done()
			return nil, nil
		}}},
		{"canceled read", unavailable, "canceled", Options{History: func(context.Context, string) ([]history.Entry, error) {
			return nil, context.Canceled
		}}},
		{"reader panic", internalError, "panic", Options{History: func(context.Context, string) ([]history.Entry, error) {
			panic("synthetic private panic")
		}}},
	} {
		for _, enabled := range []bool{false, true} {
			t.Run(tc.name+"/signals="+strconv.FormatBool(enabled), func(t *testing.T) {
				opts := tc.opts
				var f signalFixture
				if enabled {
					f = newTestSignals(t)
					opts.Signals = f.signals
				}
				status, outcome := 200, "success"
				if tc.outcome == "panic" {
					status, outcome = 500, "panic"
				}
				w := request(NewHandlerWithOptions(s, opts), http.MethodGet, "/api/v1/projects/zeta/history", "*")
				if w.Code != status || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("ETag") != "" {
					t.Fatalf("status=%d headers=%v", w.Code, w.Header())
				}
				assertJSON(t, w.Body.Bytes(), tc.expected)
				if enabled {
					f.assertHistory(t, httpObservation{"GET " + historyRoute, "GET", historyRoute, outcome, status}, tc.outcome, opts.History != nil)
				}
			})
		}
	}
}

func TestHistoryLookupGatesAndContext(t *testing.T) {
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	type lookup struct {
		slug, id  string
		remaining time.Duration
		deadline  time.Time
	}
	calls := make(chan lookup, 4)
	h := NewHandlerWithOptions(s, Options{History: func(ctx context.Context, slug string) ([]history.Entry, error) {
		deadline, _ := ctx.Deadline()
		calls <- lookup{slug, RequestID(ctx), time.Until(deadline), deadline}
		return nil, nil
	}})
	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/api/v1/projects/missing/history", 404},
		{"POST", "/api/v1/projects/zeta/history", 405},
		{"GET", "/api/v1/projects/zeta/health", 200},
	} {
		w := request(h, tc.method, tc.path)
		if w.Code != tc.status {
			t.Fatalf("%s %s: status=%d", tc.method, tc.path, w.Code)
		}
	}
	select {
	case call := <-calls:
		t.Fatalf("unexpected history lookup: %+v", call)
	default:
	}

	const path = "/api/v1/projects/zeta/history?slug=alpha"
	w := request(h, http.MethodGet, path)
	call := waitFor(t, calls)
	if w.Code != 200 || call.slug != "zeta" || call.id == "" || call.id != w.Header().Get("X-Request-ID") ||
		call.remaining <= 0 || call.remaining > 750*time.Millisecond {
		t.Fatalf("status=%d headers=%v lookup=%+v", w.Code, w.Header(), call)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
	defer cancel()
	deadline, _ := ctx.Deadline()
	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
	if call := waitFor(t, calls); w.Code != 200 || !call.deadline.Equal(deadline) {
		t.Fatalf("an earlier parent deadline must be preserved: status=%d lookup=%+v", w.Code, call)
	}
}
