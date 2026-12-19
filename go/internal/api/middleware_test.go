package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func snapshotHandler(t *testing.T, fixture string) http.Handler {
	t.Helper()
	s, err := LoadSnapshot(strings.NewReader(fixture))
	if err != nil {
		t.Fatal(err)
	}
	return NewHandler(s)
}

func request(h http.Handler, method, path string, tags ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, nil)
	for _, tag := range tags {
		r.Header.Add("If-None-Match", tag)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestCacheEligibility(t *testing.T) {
	h := snapshotHandler(t, testSnapshot)
	for _, tc := range []struct {
		path      string
		cacheable bool
	}{
		{"/health", false},
		{"/projects", true},
		{"/projects/zeta", true},
		{"/projects/zeta/progress", true},
		{"/projects/zeta/health", false},
		{"/projects/zeta/history", false},
		{"/activity", true},
	} {
		t.Run(tc.path, func(t *testing.T) {
			path := "/api/v1" + tc.path
			get := request(h, http.MethodGet, path)
			head := request(h, http.MethodHead, path)
			control, tag := "no-store", ""
			if tc.cacheable {
				control = "public, max-age=60"
				tag = fmt.Sprintf(`"v1-%x"`, sha256.Sum256(get.Body.Bytes()))
			}
			for _, got := range []*httptest.ResponseRecorder{get, head} {
				if got.Code != 200 || got.Header().Get("Cache-Control") != control || got.Header().Get("ETag") != tag {
					t.Fatalf("status=%d headers=%v", got.Code, got.Header())
				}
			}
			if get.Body.Len() == 0 || head.Body.Len() != 0 {
				t.Fatalf("GET bytes=%d HEAD bytes=%d", get.Body.Len(), head.Body.Len())
			}
			if !tc.cacheable && request(h, http.MethodGet, path, "*").Code != 200 {
				t.Fatal("uncacheable route honored the wildcard")
			}
		})
	}

	for _, tc := range []struct {
		method, path string
		status       int
	}{
		{"GET", "/api/v1/projects/missing", 404},
		{"HEAD", "/api/v1/projects/missing", 404},
		{"GET", "/not-api", 404},
		{"POST", "/api/v1/projects", 405},
	} {
		got := request(h, tc.method, tc.path, "*")
		if got.Code != tc.status || got.Header().Get("Cache-Control") != "no-store" || got.Header().Get("ETag") != "" {
			t.Errorf("%s %s: status=%d headers=%v", tc.method, tc.path, got.Code, got.Header())
		}
		if tc.status == 405 && got.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("Allow=%q", got.Header().Get("Allow"))
		}
		if tc.method == http.MethodHead && got.Body.Len() != 0 {
			t.Errorf("HEAD error wrote %q", got.Body)
		}
	}
}

func TestConditionalRequests(t *testing.T) {
	const path = "/api/v1/projects"
	h := snapshotHandler(t, testSnapshot)
	original := request(h, http.MethodGet, path)
	tag := original.Header().Get("ETag")
	for _, tc := range []struct {
		name, method string
		tags         []string
		status       int
	}{
		{"exact", "GET", []string{tag}, 304},
		{"weak list", "GET", []string{`"other,tag", "different"`, "\t W/" + tag + " "}, 304},
		{"wildcard", "GET", []string{" \t* "}, 304},
		{"quoted wildcard is not a list item", "GET", []string{`"other, *,other"`}, 200},
		{"miss", "GET", []string{`"v1-other"`}, 200},
		{"head", "HEAD", []string{"W/" + tag}, 304},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := request(h, tc.method, path, tc.tags...)
			headers := got.Header()
			if got.Code != tc.status || headers.Get("ETag") != tag || headers.Get("Cache-Control") != "public, max-age=60" ||
				headers.Get("X-Request-ID") == "" {
				t.Fatalf("status=%d headers=%v", got.Code, headers)
			}
			if tc.status == 304 {
				if got.Body.Len() != 0 || headers.Get("Content-Type") != "" || headers.Get("Content-Length") != "" {
					t.Fatalf("304 headers=%v body=%q", headers, got.Body)
				}
			} else if !bytes.Equal(got.Body.Bytes(), original.Body.Bytes()) {
				t.Fatalf("nonmatch changed body: %q", got.Body)
			}
		})
	}
	updated := snapshotHandler(t, strings.Replace(testSnapshot, `"Zeta"`, `"Changed"`, 1))
	got := request(updated, http.MethodGet, path, tag)
	if got.Code != 200 || got.Header().Get("ETag") == tag || !strings.Contains(got.Body.String(), `"Changed"`) {
		t.Fatalf("changed snapshot: status=%d headers=%v body=%q", got.Code, got.Header(), got.Body)
	}
}

type requestLog struct {
	RequestID string  `json:"request_id"`
	TraceID   string  `json:"trace_id"`
	SpanID    string  `json:"span_id"`
	Method    string  `json:"method"`
	Route     string  `json:"route"`
	Status    int     `json:"status"`
	Duration  float64 `json:"duration_ms"`
	Outcome   string  `json:"outcome"`
}

func readLog(t *testing.T, dec *json.Decoder) (entry requestLog) {
	t.Helper()
	if err := dec.Decode(&entry); err != nil {
		t.Fatal(err)
	}
	return entry
}

func assertEndOfLog(t *testing.T, dec *json.Decoder) {
	t.Helper()
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		t.Fatalf("expected end of log, got %v (%v)", extra, err)
	}
}

func TestRequestIDAndSafeLogs(t *testing.T) {
	var logs bytes.Buffer
	ids := regexp.MustCompile(`^[0-9a-f]{32}$`)
	contextIDs := make(chan string, 2)
	mux := http.NewServeMux()
	mux.HandleFunc("/api/v1/projects/{slug}", func(w http.ResponseWriter, r *http.Request) {
		contextIDs <- RequestID(r.Context())
		writeJSON(w, http.StatusOK, "ok")
	})
	h := lifecycle(mux, slog.New(slog.NewJSONHandler(&logs, nil)), time.Second, &limiter{}, nil)
	seen := make(map[string]bool)
	dec := json.NewDecoder(&logs)
	for _, tc := range []struct {
		method, path, wantMethod, route, outcome string
		status                                   int
	}{
		{"GET", "/api/v1/projects/synthetic-slug?search=synthetic-query", "GET", "/api/v1/projects/{slug}", "success", 200},
		{"HEAD", "/api/v1/projects/synthetic-slug?search=synthetic-query", "HEAD", "/api/v1/projects/{slug}", "success", 304},
		{"SYNTHETICMETHOD", "/synthetic-path?search=synthetic-query", "OTHER", "unmatched", "client_error", 404},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.RemoteAddr = "192.0.2.1:41000"
		r.Header.Set("X-Request-ID", "synthetic-injected")
		r.Header.Set("User-Agent", "synthetic-agent")
		if tc.status == 304 {
			r.Header.Set("If-None-Match", "*")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		id := w.Header().Get("X-Request-ID")
		if !ids.MatchString(id) || seen[id] {
			t.Fatalf("expected a fresh generated request ID, got %q", id)
		}
		seen[id] = true
		if tc.route != "unmatched" && waitFor(t, contextIDs) != id {
			t.Fatal("header and context IDs differ")
		}
		if raw := logs.String(); strings.Contains(raw, "synthetic-") || strings.Contains(raw, "SYNTHETICMETHOD") || strings.Contains(raw, "192.0.2.1") {
			t.Fatalf("log leaked request data: %s", raw)
		}
		entry := readLog(t, dec)
		if entry.RequestID != id || entry.Method != tc.wantMethod || entry.Route != tc.route || entry.Status != tc.status ||
			entry.Status != w.Code || entry.Duration <= 0 || entry.Outcome != tc.outcome {
			t.Fatalf("log=%+v response=%d id=%s", entry, w.Code, id)
		}
	}
	assertEndOfLog(t, dec)
}

func TestPanicDiscardsPartialResponse(t *testing.T) {
	var logs bytes.Buffer
	mux := http.NewServeMux()
	mux.HandleFunc("/panic", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Partial", "discard")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, "partial body")
		panic("synthetic panic")
	})
	h := lifecycle(mux, slog.New(slog.NewJSONHandler(&logs, nil)), time.Second, &limiter{}, nil)
	w := request(h, http.MethodGet, "/panic")
	if w.Code != 500 || w.Header().Get("Content-Type") != "application/json" ||
		w.Header().Get("X-Partial") != "" || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Request-ID") == "" {
		t.Fatalf("status=%d headers=%v", w.Code, w.Header())
	}
	assertJSON(t, w.Body.Bytes(), `{"error":{"code":"internal_error","message":"Internal server error"}}`)
	if strings.Contains(logs.String(), "synthetic panic") {
		t.Fatalf("panic leaked to log: %s", &logs)
	}
	dec := json.NewDecoder(&logs)
	if entry := readLog(t, dec); entry.Status != 500 || entry.Route != "/panic" || entry.Outcome != "server_error" {
		t.Fatalf("log=%+v", entry)
	}
	assertEndOfLog(t, dec)
}

const canceledResponse = `{"error":{"code":"request_canceled","message":"Request canceled"}}`

func TestInterruptedRequestsDiscardLateWrites(t *testing.T) {
	for _, parentCancels := range []bool{false, true} {
		name := "deadline"
		if parentCancels {
			name = "parent cancel"
		}
		t.Run(name, func(t *testing.T) {
			f := newTestSignals(t)
			var logs bytes.Buffer
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			r := httptest.NewRequest(http.MethodGet, "/blocked/synthetic-slug?test=synthetic-query", nil).WithContext(ctx)
			started, release, late := make(chan struct{}), make(chan struct{}), make(chan struct{})
			defer func() {
				select {
				case <-release:
				default:
					close(release)
				}
			}()
			observed := make(chan error, 1)
			timeout := 250 * time.Millisecond
			if parentCancels {
				timeout = 3 * time.Second
			}
			mux := http.NewServeMux()
			mux.HandleFunc("/blocked/{slug}", func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("X-Partial", "discard")
				w.WriteHeader(http.StatusCreated)
				_, _ = io.WriteString(w, "partial body")
				close(started)
				<-r.Context().Done()
				observed <- r.Context().Err()
				<-release
				w.Header().Set("X-Late", "discard")
				_, _ = io.WriteString(w, "late body")
				close(late)
			})
			h := lifecycle(mux, slog.New(slog.NewJSONHandler(&logs, nil)), timeout, &limiter{}, f.signals)
			w := httptest.NewRecorder()
			w.Code = 0
			done := make(chan struct{})
			go func() {
				h.ServeHTTP(w, r)
				close(done)
			}()
			waitFor(t, started)
			wantErr, outcome := context.DeadlineExceeded, "timeout"
			body := `{"error":{"code":"request_timeout","message":"Request timed out"}}`
			if parentCancels {
				cancel()
				wantErr, outcome, body = context.Canceled, "canceled", canceledResponse
			}
			if err := waitFor(t, observed); err != wantErr {
				t.Fatalf("handler context err=%v, want %v", err, wantErr)
			}
			waitFor(t, done)
			close(release)
			waitFor(t, late)
			headers := w.Header()
			id := headers.Get("X-Request-ID")
			if w.Code != 503 || headers.Get("X-Late") != "" || headers.Get("X-Partial") != "" ||
				headers.Get("Cache-Control") != "no-store" || headers.Get("Content-Type") != "application/json" || id == "" {
				t.Fatalf("status=%d headers=%v", w.Code, headers)
			}
			assertJSON(t, w.Body.Bytes(), body)
			if strings.Contains(logs.String(), "synthetic-") {
				t.Fatalf("log leaked request data: %s", &logs)
			}
			dec := json.NewDecoder(&logs)
			entry := readLog(t, dec)
			if entry.Status != w.Code || entry.Outcome != outcome ||
				entry.RequestID != id || entry.Route != "/blocked/{slug}" || entry.Method != "GET" {
				t.Fatalf("log=%+v", entry)
			}
			assertEndOfLog(t, dec)
			server, _ := f.assertHTTP(t, httpObservation{"GET /blocked/{slug}", "GET", "/blocked/{slug}", outcome, 503}, "")
			sc := server.SpanContext()
			if entry.TraceID != sc.TraceID().String() || entry.SpanID != sc.SpanID().String() {
				t.Fatal("terminal log did not correlate with the server span")
			}
		})
	}
}

func TestPreCanceledHEAD(t *testing.T) {
	var logs bytes.Buffer
	called := make(chan struct{}, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/blocked/{slug}", func(http.ResponseWriter, *http.Request) {
		called <- struct{}{}
	})
	h := lifecycle(mux, slog.New(slog.NewJSONHandler(&logs, nil)), time.Second, &limiter{}, nil)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	r := httptest.NewRequest(http.MethodHead, "/blocked/synthetic-slug?test=synthetic-query", nil).WithContext(ctx)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	headers := w.Header()
	id := headers.Get("X-Request-ID")
	if w.Code != 503 || w.Body.Len() != 0 || headers.Get("Content-Type") != "application/json" ||
		headers.Get("Cache-Control") != "no-store" || id == "" {
		t.Fatalf("status=%d headers=%v body=%q", w.Code, headers, w.Body)
	}
	select {
	case <-called:
		t.Fatal("pre-canceled request reached handler")
	default:
	}
	if strings.Contains(logs.String(), "synthetic-") {
		t.Fatalf("log leaked request data: %s", &logs)
	}
	dec := json.NewDecoder(&logs)
	if entry := readLog(t, dec); entry.Status != w.Code || entry.Outcome != "canceled" ||
		entry.RequestID != id || entry.Route != "/blocked/{slug}" || entry.Method != "HEAD" {
		t.Fatalf("log=%+v", entry)
	}
	assertEndOfLog(t, dec)
}

func TestCanceledParentOnWritableConnection(t *testing.T) {
	h := snapshotHandler(t, testSnapshot)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithCancel(r.Context())
		cancel()
		h.ServeHTTP(w, r.WithContext(ctx))
	}))
	defer server.Close()
	client := server.Client()
	client.Timeout = 3 * time.Second
	res, err := client.Get(server.URL + "/api/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 503 || res.Header.Get("Content-Type") != "application/json" ||
		res.Header.Get("Cache-Control") != "no-store" || res.Header.Get("X-Request-ID") == "" {
		t.Fatalf("status=%d headers=%v body=%q", res.StatusCode, res.Header, body)
	}
	assertJSON(t, body, canceledResponse)
}

func TestRateLimitedRouteTemplates(t *testing.T) {
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, route string }{
		{"/api/v1/projects/synthetic-slug/progress", "/api/v1/projects/{slug}/progress"},
		{"/api/v1/synthetic-path", "unmatched"},
		{"/api/v1//projects/synthetic-slug/progress", "unmatched"},
		{"/api/v1/projects/synthetic-slug/progress/", "unmatched"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			var logs bytes.Buffer
			l := &limiter{initialized: true, last: time.Now().Add(time.Hour)}
			h := lifecycle(routes(s, Options{}), slog.New(slog.NewJSONHandler(&logs, nil)), time.Second, l, nil)
			w := request(h, http.MethodGet, tc.path+"?test=synthetic-query")
			headers := w.Header()
			id := headers.Get("X-Request-ID")
			if w.Code != 429 || headers.Get("Retry-After") != "1" || headers.Get("Cache-Control") != "no-store" || id == "" {
				t.Fatalf("status=%d headers=%v", w.Code, headers)
			}
			if strings.Contains(logs.String(), "synthetic-") {
				t.Fatalf("log leaked request data: %s", &logs)
			}
			dec := json.NewDecoder(&logs)
			if entry := readLog(t, dec); entry.Status != w.Code || entry.Outcome != "rate_limited" ||
				entry.Route != tc.route || entry.RequestID != id {
				t.Fatalf("log=%+v", entry)
			}
			assertEndOfLog(t, dec)
		})
	}
}

func TestLimiterRefill(t *testing.T) {
	now := time.Time{}
	l := &limiter{}
	expect := func(at time.Time, n int) {
		t.Helper()
		for i := range n {
			if !l.allow(at) {
				t.Fatalf("denied request %d of %d at %v", i+1, n, at)
			}
		}
		if l.allow(at) {
			t.Fatalf("unexpected token after %d at %v", n, at)
		}
	}
	expect(now, 60)
	expect(now.Add(10*time.Millisecond), 0)
	expect(now.Add(-time.Second), 0)
	expect(now.Add(100*time.Millisecond), 3)
	expect(now.Add(time.Second), 27)
	expect(now.Add(time.Hour), 60)
}

func TestConcurrentRateLimit(t *testing.T) {
	l := &limiter{initialized: true, last: time.Now().Add(time.Hour), credit: 60 * time.Second}
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, "ok")
	})
	h := lifecycle(mux, slog.New(slog.NewJSONHandler(io.Discard, nil)), 3*time.Second, l, nil)
	const total = 90
	results := make(chan *httptest.ResponseRecorder, total)
	for range total {
		go func() { results <- request(h, http.MethodGet, "/") }()
	}
	allowed := 0
	for range total {
		w := waitFor(t, results)
		switch w.Code {
		case 200:
			allowed++
		case 429:
			if w.Header().Get("Retry-After") != "1" || w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Request-ID") == "" {
				t.Fatalf("429 headers=%v", w.Header())
			}
			assertJSON(t, w.Body.Bytes(), `{"error":{"code":"rate_limited","message":"Too many requests"}}`)
		default:
			t.Fatalf("status=%d", w.Code)
		}
	}
	if allowed != 60 {
		t.Fatalf("allowed %d of %d, want 60", allowed, total)
	}
}

func waitFor[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for test signal")
		var zero T
		return zero
	}
}
