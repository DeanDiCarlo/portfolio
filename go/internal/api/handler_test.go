package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestReadRoutes(t *testing.T) {
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(s)
	const projectError = `{"error":{"code":"project_not_found","message":"Project not found"}}`
	const routeError = `{"error":{"code":"route_not_found","message":"Route not found"}}`
	const methodError = `{"error":{"code":"method_not_allowed","message":"Method not allowed"}}`
	for _, tc := range []struct {
		method, path string
		status       int
		json         string
	}{
		{"GET", "/api/v1/health", 200, `{"status":"ready"}`},
		{"GET", "/api/v1/projects", 200, `{"asOf":"2026-12-17","projects":[
			{"slug":"zeta","title":"Zeta","stage":"Discovery","completion":0,"frozen":false,"scopeVersion":2},
			{"slug":"alpha","title":"Alpha","stage":"Archived","completion":null,"frozen":true,"scopeVersion":null}]}`},
		{"GET", "/api/v1/projects/zeta?slug=alpha", 200, `{"slug":"zeta","title":"Zeta","stage":"Discovery","progress":` + testProgress + `,
			"blocker":"Review pending","nextMilestone":"Review evidence","completion":0,"frozen":false}`},
		{"GET", "/api/v1/projects/alpha", 200, `{"slug":"alpha","title":"Alpha","stage":"Archived","completion":null,"frozen":true}`},
		{"GET", "/api/v1/projects/zeta/progress", 200, `{"slug":"zeta","progress":` + testProgress + `,
			"blocker":"Review pending","nextMilestone":"Review evidence","completion":0,"frozen":false}`},
		{"GET", "/api/v1/projects/alpha/progress", 200, `{"slug":"alpha","progress":null,"completion":null,"frozen":true}`},
		{"GET", "/api/v1/projects/alpha/health", 200, `{"slug":"alpha","status":"not_monitored"}`},
		{"GET", "/api/v1/projects/zeta/history", 200, `{"slug":"zeta","status":"unavailable","history":null}`},
		{"GET", "/api/v1/activity", 200, `{"asOf":"2026-12-17","activity":` + testActivity + `}`},
		{"GET", "/api/v1/projects/missing", 404, projectError},
		{"GET", "/api/v1/projects/missing/progress", 404, projectError},
		{"GET", "/api/v1/projects/missing/health", 404, projectError},
		{"GET", "/api/v1/projects/missing/history", 404, projectError},
		{"GET", "/api/v1/projects/zeta/nope", 404, routeError},
		{"GET", "/api/v1/projects/../health", 404, routeError},
		{"GET", "/api/v1/projects/zeta/progress/", 404, routeError},
		{"POST", "/not-api", 404, routeError},
		{"POST", "/api/v1/projects", 405, methodError},
		{"OPTIONS", "/api/v1/projects/missing/progress", 405, methodError},
		{"DELETE", "/api/v1/health", 405, methodError},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Code != tc.status || rec.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("status=%d content-type=%q body=%q", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
			}
			if tc.status == 405 && rec.Header().Get("Allow") != "GET, HEAD" {
				t.Errorf("Allow = %q", rec.Header().Get("Allow"))
			}
			assertJSON(t, rec.Body.Bytes(), tc.json)
		})
	}
}

func TestHEAD(t *testing.T) {
	s, err := LoadSnapshot(strings.NewReader(testSnapshot))
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(NewHandler(s))
	defer server.Close()
	client := server.Client()
	readBody := func(t *testing.T, res *http.Response) []byte {
		t.Helper()
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return body
	}
	for _, path := range []string{"/api/v1/health", "/api/v1/projects/zeta/progress", "/api/v1/projects/missing"} {
		t.Run(path, func(t *testing.T) {
			get, err := client.Get(server.URL + path)
			if err != nil {
				t.Fatal(err)
			}
			body := readBody(t, get)
			if len(body) == 0 || get.ContentLength != int64(len(body)) || get.Header.Get("Content-Type") != "application/json" {
				t.Fatalf("GET content-length=%d content-type=%q body=%q", get.ContentLength, get.Header.Get("Content-Type"), body)
			}
			head, err := client.Head(server.URL + path)
			if err != nil {
				t.Fatal(err)
			}
			body = readBody(t, head)
			if head.ContentLength != get.ContentLength || head.StatusCode != get.StatusCode ||
				head.Header.Get("Content-Type") != "application/json" || len(body) != 0 {
				t.Fatalf("HEAD status=%d (GET %d) content-length=%d (GET %d) content-type=%q body=%q",
					head.StatusCode, get.StatusCode, head.ContentLength, get.ContentLength, head.Header.Get("Content-Type"), body)
			}
		})
	}
}

func TestEmptyActivity(t *testing.T) {
	s, err := LoadSnapshot(strings.NewReader(`{"projects":[{"slug":"alpha","title":"Alpha","stage":"Archived",
		"completion":null,"frozen":true}],"activity":[],"asOf":""}`))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	NewHandler(s).ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/activity", nil))
	if rec.Code != 200 {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	assertJSON(t, rec.Body.Bytes(), `{"asOf":"","activity":[]}`)
}

func assertJSON(t *testing.T, got []byte, want string) {
	t.Helper()
	var actual, expected any
	if err := json.Unmarshal(got, &actual); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Errorf("response JSON:\n%s\nwant:\n%s", got, want)
	}
}
