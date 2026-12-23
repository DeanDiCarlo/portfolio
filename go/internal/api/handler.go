package api

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/DeanDiCarlo/portfolio/go/internal/history"
	"github.com/DeanDiCarlo/portfolio/go/internal/observatory"
)

type projectSummary struct {
	Slug         string `json:"slug"`
	Title        string `json:"title"`
	Stage        string `json:"stage"`
	Completion   *int   `json:"completion"`
	Frozen       bool   `json:"frozen"`
	ScopeVersion *int   `json:"scopeVersion"`
}

type projectProgress struct {
	Slug          string                `json:"slug"`
	Progress      *observatory.Progress `json:"progress"`
	Completion    *int                  `json:"completion"`
	Frozen        bool                  `json:"frozen"`
	Blocker       string                `json:"blocker,omitempty"`
	NextMilestone string                `json:"nextMilestone,omitempty"`
}

type statusResponse struct {
	Status string `json:"status"`
}

type projectStatus struct {
	Slug   string `json:"slug"`
	Status string `json:"status"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

const (
	routeNotFoundCode    = "route_not_found"
	routeNotFoundMessage = "Route not found"
)

type HistoryReader func(context.Context, string) ([]history.Entry, error)

type Options struct {
	History              HistoryReader
	HistoryConfigInvalid bool
	Signals              *Signals
}

// NewHandler exposes a validated snapshot as read-only resources.
func NewHandler(s observatory.Snapshot) http.Handler {
	return NewHandlerWithOptions(s, Options{})
}

func NewHandlerWithOptions(s observatory.Snapshot, opts Options) http.Handler {
	return newHandler(s, opts, &limiter{})
}

// NewSyntheticHistoryHandler gives both paths the same request budget.
// Only authenticated synthetic requests can reach the instrumented handler.
func NewSyntheticHistoryHandler(s observatory.Snapshot, ordinary Options, synthetic Options, environment, token string) http.Handler {
	limit := &limiter{}
	ordinary.Signals = nil
	return WithSyntheticHistory(newHandler(s, ordinary, limit), newHandler(s, synthetic, limit), environment, token)
}

func newHandler(s observatory.Snapshot, opts Options, limit *limiter) http.Handler {
	return lifecycle(routes(s, opts), slog.Default(), 2*time.Second, limit, opts.Signals)
}

func routes(s observatory.Snapshot, opts Options) *http.ServeMux {
	projects := make(map[string]observatory.ScoredProject, len(s.Projects))
	summaries := make([]projectSummary, 0, len(s.Projects))
	for _, p := range s.Projects {
		projects[p.Slug] = p
		summary := projectSummary{
			Slug: p.Slug, Title: p.Title, Stage: p.Stage,
			Completion: p.Completion, Frozen: p.Frozen,
		}
		if p.Progress != nil {
			summary.ScopeVersion = &p.Progress.Version
		}
		summaries = append(summaries, summary)
	}

	mux := http.NewServeMux()
	read := func(path string, reply http.HandlerFunc) {
		mux.HandleFunc("/api/v1"+path, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet && r.Method != http.MethodHead {
				w.Header().Set("Allow", "GET, HEAD")
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "Method not allowed")
				return
			}
			reply(w, r)
		})
	}
	withProject := func(reply func(http.ResponseWriter, *http.Request, observatory.ScoredProject)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			p, found := projects[r.PathValue("slug")]
			if !found {
				writeError(w, http.StatusNotFound, "project_not_found", "Project not found")
				return
			}
			reply(w, r, p)
		}
	}

	read("/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, statusResponse{Status: "ready"})
	})
	read("/projects", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, struct {
			AsOf     string           `json:"asOf"`
			Projects []projectSummary `json:"projects"`
		}{s.AsOf, summaries})
	})
	read("/projects/{slug}", withProject(func(w http.ResponseWriter, _ *http.Request, p observatory.ScoredProject) {
		writeJSON(w, http.StatusOK, p)
	}))
	read("/projects/{slug}/progress", withProject(func(w http.ResponseWriter, _ *http.Request, p observatory.ScoredProject) {
		writeJSON(w, http.StatusOK, projectProgress{
			Slug: p.Slug, Progress: p.Progress, Completion: p.Completion, Frozen: p.Frozen,
			Blocker: p.Blocker, NextMilestone: p.NextMilestone,
		})
	}))
	read("/projects/{slug}/health", withProject(func(w http.ResponseWriter, _ *http.Request, p observatory.ScoredProject) {
		writeJSON(w, http.StatusOK, projectStatus{Slug: p.Slug, Status: "not_monitored"})
	}))
	read("/projects/{slug}/history", withProject(func(w http.ResponseWriter, r *http.Request, p observatory.ScoredProject) {
		status := "unavailable"
		var entries []history.Entry
		if opts.History != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 750*time.Millisecond)
			defer cancel()
			if records, ok := opts.readHistory(ctx, p.Slug); ok {
				status, entries = "available", records
				if entries == nil {
					entries = []history.Entry{}
				}
			}
		} else if opts.Signals != nil {
			outcome := "not_configured"
			if opts.HistoryConfigInvalid {
				outcome = "configuration_invalid"
			}
			opts.Signals.historyResult(r.Context(), outcome)
		}
		writeJSON(w, http.StatusOK, struct {
			projectStatus
			History []history.Entry `json:"history"`
		}{projectStatus{Slug: p.Slug, Status: status}, entries})
	}))
	read("/activity", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, struct {
			AsOf     string                 `json:"asOf"`
			Activity []observatory.Activity `json:"activity"`
		}{s.AsOf, s.Activity})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, routeNotFoundCode, routeNotFoundMessage)
	})
	return mux
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, struct {
		Error errorDetail `json:"error"`
	}{errorDetail{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
