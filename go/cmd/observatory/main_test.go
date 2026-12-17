package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/DeanDiCarlo/portfolio/go/internal/observatory"
)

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
	var result observatory.Snapshot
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
