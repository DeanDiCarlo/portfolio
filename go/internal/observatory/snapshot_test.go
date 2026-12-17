package observatory

import (
	"slices"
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

func TestBuild(t *testing.T) {
	older := Note{Date: "2026-12-01", Title: "Older note"}
	first := Note{Date: "2026-12-17", Title: "First tied note"}
	middle := Note{Date: "2026-12-10", Title: "Middle note"}
	second := Note{Date: "2026-12-17", Title: "Second tied note"}
	entries := []Entry{
		{Project: Project{Slug: "one", Title: "One", Stage: "Discovery"}, Activity: []Note{older, first}},
		{Project: Project{Slug: "two", Title: "Two", Stage: "In Staging"}, Activity: []Note{middle, second}},
	}

	result, err := Build(entries)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Projects) != 2 || result.Projects[0].Slug != "one" || result.Projects[1].Slug != "two" {
		t.Fatalf("projects out of order: %+v", result.Projects)
	}
	for _, project := range result.Projects {
		if project.Completion != nil {
			t.Errorf("%s: completion = %v, want nil", project.Slug, project.Completion)
		}
	}
	want := []Activity{
		{Note: first, Slug: "one"},
		{Note: second, Slug: "two"},
		{Note: middle, Slug: "two"},
		{Note: older, Slug: "one"},
	}
	if !slices.Equal(result.Activity, want) || result.AsOf != first.Date {
		t.Errorf("activity = %+v, asOf = %q; want %+v and %s", result.Activity, result.AsOf, want, first.Date)
	}
	if !slices.Equal(entries[0].Activity, []Note{older, first}) ||
		!slices.Equal(entries[1].Activity, []Note{middle, second}) {
		t.Errorf("Build mutated input notes: %+v", entries)
	}

	if _, err := Build([]Entry{entries[0], entries[0]}); err == nil || err.Error() != `duplicate slug "one"` {
		t.Errorf("duplicate slug error = %v", err)
	}
}
