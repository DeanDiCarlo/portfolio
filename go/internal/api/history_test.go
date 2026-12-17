package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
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
	start := time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)
	revision := strings.Repeat("a", 40)
	version, zero := 2, 0
	for _, tc := range []struct {
		name     string
		list     HistoryReader
		expected string
	}{
		{"disabled", nil, unavailable},
		{"empty", func(context.Context, string) ([]history.Entry, error) { return []history.Entry{}, nil }, empty},
		{"nil records", func(context.Context, string) ([]history.Entry, error) { return nil, nil }, empty},
		{"populated", func(context.Context, string) ([]history.Entry, error) {
			return []history.Entry{
				{SourceRevision: revision, ImportedAt: start, Stage: "Discovery", ScopeVersion: &version, Completion: &zero},
				{SourceRevision: strings.Repeat("b", 40), ImportedAt: start.Add(-time.Hour), Stage: "Discovery"},
			}, nil
		}, `{"slug":"zeta","status":"available","history":[
			{"sourceRevision":"` + revision + `","importedAt":"2026-12-17T00:00:00Z","stage":"Discovery","scopeVersion":2,"completion":0,"frozen":false},
			{"sourceRevision":"` + strings.Repeat("b", 40) + `","importedAt":"2026-12-16T23:00:00Z","stage":"Discovery","scopeVersion":null,"completion":null,"frozen":false}]}`},
		{"database error", func(context.Context, string) ([]history.Entry, error) {
			return nil, errors.New("synthetic private database error")
		}, unavailable},
		{"late result", func(ctx context.Context, _ string) ([]history.Entry, error) {
			<-ctx.Done()
			return nil, nil
		}, unavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := request(NewHandlerWithHistory(s, tc.list), http.MethodGet, "/api/v1/projects/zeta/history", "*")
			if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("ETag") != "" {
				t.Fatalf("status=%d headers=%v", w.Code, w.Header())
			}
			assertJSON(t, w.Body.Bytes(), tc.expected)
		})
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
	h := NewHandlerWithHistory(s, func(ctx context.Context, slug string) ([]history.Entry, error) {
		deadline, _ := ctx.Deadline()
		calls <- lookup{slug, RequestID(ctx), time.Until(deadline), deadline}
		return nil, nil
	})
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
