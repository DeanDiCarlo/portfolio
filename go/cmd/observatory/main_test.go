package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func intp(n int) *int { return &n }

func TestCompletion(t *testing.T) {
	complete := Milestone{Name: "Study", Status: "complete", Evidence: "Public report", Weight: intp(40)}
	working := Milestone{Name: "Review", Status: "in-progress", Weight: intp(60)}
	scored := func(milestones ...Milestone) *Progress {
		return &Progress{Scope: "Release", Version: 1, Reviewed: true, Milestones: milestones}
	}
	for _, tc := range []struct {
		name string
		p    *Progress
		want *int
		err  string
	}{
		{name: "partial", p: scored(complete, working), want: intp(40)},
		{name: "reviewed zero", p: scored(Milestone{Status: "blocked", Weight: intp(100)}), want: intp(0)},
		{name: "absent"},
		{name: "unreviewed", p: &Progress{Version: 1, Milestones: []Milestone{{Status: "complete", Evidence: "Report"}}}},
		{name: "unreviewed weighted", p: &Progress{Version: 1, Milestones: []Milestone{complete}}, err: "unreviewed"},
		{name: "missing weight", p: scored(Milestone{Status: "pending"}), err: "invalid weight"},
		{name: "zero weight", p: scored(Milestone{Status: "pending", Weight: intp(0)}), err: "invalid weight"},
		{name: "negative weight", p: scored(Milestone{Status: "pending", Weight: intp(-1)}), err: "invalid weight"},
		{name: "large weight", p: scored(Milestone{Status: "pending", Weight: intp(101)}), err: "invalid weight"},
		{name: "bad total", p: scored(complete), err: "weights must total"},
		{name: "invalid status", p: scored(Milestone{Status: "paused", Weight: intp(100)}), err: "unknown status"},
		{name: "no evidence", p: scored(Milestone{Status: "complete", Evidence: " ", Weight: intp(100)}), err: "missing evidence"},
		{name: "invalid version", p: &Progress{}, err: "scope version"},
		{name: "missing reason", p: &Progress{Version: 2, Reason: " "}, err: "missing reason"},
		{name: "version with reason", p: &Progress{Version: 2, Reason: "New scope"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := completion(tc.p)
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("got error %v, want %q", err, tc.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSnapshot(t *testing.T) {
	const manifest = `[
		{"slug":"old","title":"Old","stage":"Archived","activity":[{"date":"2026-11-09","title":"Old note"}]},
		{"slug":"closed","title":"Closed","stage":"Discontinued","progress":{"scope":"Original","version":1,"reviewed":true,"milestones":[{"name":"One","status":"complete","evidence":"Report","weight":100}]},"activity":[{"date":"2026-12-16","title":"First tied note"}]},
		{"slug":"active","title":"Active","stage":"In Staging","activity":[{"date":"2026-12-16","title":"Second tied note"},{"date":"2026-12-03","title":"Middle note"}]}
	]`
	var first, second bytes.Buffer
	for _, output := range []*bytes.Buffer{&first, &second} {
		if err := run(strings.NewReader(manifest), output); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(first.Bytes(), second.Bytes()) {
		t.Fatal("snapshot bytes changed between runs")
	}
	if !strings.Contains(first.String(), "\n  \"projects\"") || strings.Contains(first.String(), "\"activity\": []") {
		t.Fatal("expected indented snapshot with notes")
	}
	var result Snapshot
	if err := json.Unmarshal(first.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	old, closed, active := result.Projects[0], result.Projects[1], result.Projects[2]
	if old.Slug != "old" || !old.Frozen || old.Completion != nil ||
		closed.Slug != "closed" || !closed.Frozen || closed.Completion == nil || *closed.Completion != 100 ||
		active.Slug != "active" || active.Frozen || active.Completion != nil {
		t.Fatalf("wrong project order, completion, or frozen state: %+v", result.Projects)
	}
	if result.AsOf != "2026-12-16" {
		t.Fatalf("asOf = %q", result.AsOf)
	}
	for i, note := range []string{"First tied note", "Second tied note", "Middle note", "Old note"} {
		if result.Activity[i].Title != note {
			t.Fatalf("note %d: got %q, want %q", i, result.Activity[i].Title, note)
		}
	}
}

func TestRejectInvalidManifest(t *testing.T) {
	for _, input := range []string{
		`[`, `null`, `[] []`, `[] x`, `[{"body":"private"}]`,
		`[{"slug":"a","title":"A","stage":"Discovery","activity":[{"date":"2026-02-29"}]}]`,
		`[{"slug":"a","title":"A","stage":"Discovery"},{"slug":"a","title":"A","stage":"Discovery"}]`,
	} {
		var out bytes.Buffer
		if err := run(strings.NewReader(input), &out); err == nil || out.Len() > 0 {
			t.Errorf("invalid input %s returned %v and %q", input, err, &out)
		}
	}
}
