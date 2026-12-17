package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"strings"

	"github.com/DeanDiCarlo/portfolio/go/internal/observatory"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// LoadSnapshot validates the public snapshot before the API starts serving it.
func LoadSnapshot(r io.Reader) (observatory.Snapshot, error) {
	var raw json.RawMessage
	decoder := json.NewDecoder(r)
	if err := decoder.Decode(&raw); err != nil {
		return observatory.Snapshot{}, fmt.Errorf("read snapshot: %w", err)
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return observatory.Snapshot{}, errors.New("trailing data after snapshot")
	}

	var snapshot observatory.Snapshot
	strict := json.NewDecoder(bytes.NewReader(raw))
	strict.DisallowUnknownFields()
	if err := strict.Decode(&snapshot); err != nil {
		return observatory.Snapshot{}, fmt.Errorf("decode snapshot: %w", err)
	}
	if len(snapshot.Projects) == 0 || snapshot.Activity == nil {
		return observatory.Snapshot{}, errors.New("snapshot needs a nonempty projects array and an activity array")
	}

	canonical, err := rebuild(snapshot)
	if err != nil {
		return observatory.Snapshot{}, err
	}
	expected, err := json.Marshal(canonical)
	if err != nil {
		return observatory.Snapshot{}, err
	}
	// Compare JSON values so formatting can vary but missing fields and array ordering cannot.
	var inputValue, expectedValue any
	if err := json.Unmarshal(raw, &inputValue); err != nil {
		return observatory.Snapshot{}, err
	}
	if err := json.Unmarshal(expected, &expectedValue); err != nil {
		return observatory.Snapshot{}, err
	}
	if !reflect.DeepEqual(inputValue, expectedValue) {
		return observatory.Snapshot{}, errors.New("snapshot fields, derived values, or ordering do not match the generated form")
	}
	return snapshot, nil
}

func rebuild(snapshot observatory.Snapshot) (observatory.Snapshot, error) {
	entries := make([]observatory.Entry, len(snapshot.Projects))
	indices := make(map[string]int, len(entries))
	for i, p := range snapshot.Projects {
		if !slugPattern.MatchString(p.Slug) {
			return observatory.Snapshot{}, fmt.Errorf("invalid project slug %q", p.Slug)
		}
		if _, found := indices[p.Slug]; found {
			return observatory.Snapshot{}, fmt.Errorf("duplicate slug %q", p.Slug)
		}
		if err := validateProject(p.Project); err != nil {
			return observatory.Snapshot{}, fmt.Errorf("%s: %w", p.Slug, err)
		}
		indices[p.Slug] = i
		entries[i].Project = p.Project
	}
	for _, activity := range snapshot.Activity {
		i, found := indices[activity.Slug]
		if !found {
			return observatory.Snapshot{}, fmt.Errorf("unknown activity project %q", activity.Slug)
		}
		switch activity.Category {
		case "Research", "Architecture", "Deployment", "Verification", "Implementation", "Roadblock":
		default:
			return observatory.Snapshot{}, fmt.Errorf("invalid activity category %q", activity.Category)
		}
		if blank(activity.Title) || blank(activity.Detail) {
			return observatory.Snapshot{}, errors.New("activity needs a title and detail")
		}
		entries[i].Activity = append(entries[i].Activity, activity.Note)
	}
	return observatory.Build(entries)
}

func validateProject(p observatory.Project) error {
	switch p.Stage {
	case "Completed Study", "In Staging", "Local MVP", "Discovery", "Archived", "Discontinued", "In development":
	default:
		return fmt.Errorf("invalid stage %q", p.Stage)
	}
	if whitespaceOnly(p.Blocker) || whitespaceOnly(p.NextMilestone) {
		return errors.New("blocker and next milestone cannot be blank")
	}
	if p.Progress == nil {
		return nil
	}
	if blank(p.Progress.Scope) || p.Progress.Milestones == nil || whitespaceOnly(p.Progress.Reason) {
		return errors.New("progress needs a scope, milestones array, and nonblank reason if present")
	}
	for _, m := range p.Progress.Milestones {
		if blank(m.Name) || whitespaceOnly(m.Evidence) {
			return errors.New("milestones need a name and nonblank evidence if present")
		}
	}
	return nil
}

func blank(text string) bool { return strings.TrimSpace(text) == "" }

func whitespaceOnly(text string) bool { return text != "" && blank(text) }
