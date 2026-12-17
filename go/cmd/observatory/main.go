package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"
)

type Milestone struct {
	Name     string `json:"name"`
	Status   string `json:"status"`
	Evidence string `json:"evidence,omitempty"`
	Weight   *int   `json:"weight,omitempty"`
}

type Progress struct {
	Scope      string      `json:"scope"`
	Version    int         `json:"version"`
	Reviewed   bool        `json:"reviewed"`
	Milestones []Milestone `json:"milestones"`
	Reason     string      `json:"reason,omitempty"`
}

type Project struct {
	Slug          string    `json:"slug"`
	Title         string    `json:"title"`
	Stage         string    `json:"stage"`
	Progress      *Progress `json:"progress,omitempty"`
	Blocker       string    `json:"blocker,omitempty"`
	NextMilestone string    `json:"nextMilestone,omitempty"`
}

type Note struct {
	Date     string `json:"date"`
	Category string `json:"category"`
	Title    string `json:"title"`
	Detail   string `json:"detail"`
}

type Entry struct {
	Project
	Activity []Note `json:"activity"`
}

type ScoredProject struct {
	Project
	Completion *int `json:"completion"`
	Frozen     bool `json:"frozen"`
}

type Activity struct {
	Note
	Slug string `json:"slug"`
}

type Snapshot struct {
	Projects []ScoredProject `json:"projects"`
	Activity []Activity      `json:"activity"`
	AsOf     string          `json:"asOf"`
}

func completion(p *Progress) (*int, error) {
	if p == nil {
		return nil, nil
	}
	if p.Version < 1 || (p.Version > 1 && strings.TrimSpace(p.Reason) == "") {
		return nil, errors.New("invalid scope version or missing reason")
	}
	total, done := 0, 0
	for _, m := range p.Milestones {
		switch m.Status {
		case "complete":
			if strings.TrimSpace(m.Evidence) == "" {
				return nil, errors.New("missing evidence")
			}
		case "in-progress", "pending", "blocked":
		default:
			return nil, errors.New("unknown status")
		}
		if !p.Reviewed {
			if m.Weight != nil {
				return nil, errors.New("unreviewed scope cannot carry weights")
			}
			continue
		}
		if m.Weight == nil || *m.Weight <= 0 || *m.Weight > 100 {
			return nil, errors.New("invalid weight")
		}
		total += *m.Weight
		if m.Status == "complete" {
			done += *m.Weight
		}
	}
	if !p.Reviewed {
		return nil, nil
	}
	if total != 100 {
		return nil, errors.New("weights must total 100")
	}
	return &done, nil
}

func snapshot(entries []Entry) (Snapshot, error) {
	result := Snapshot{Projects: make([]ScoredProject, 0, len(entries)), Activity: []Activity{}}
	slugs := make(map[string]bool)
	for _, entry := range entries {
		if strings.TrimSpace(entry.Slug) == "" || strings.TrimSpace(entry.Title) == "" || strings.TrimSpace(entry.Stage) == "" {
			return Snapshot{}, errors.New("each project needs a slug, title and stage")
		}
		if slugs[entry.Slug] {
			return Snapshot{}, fmt.Errorf("duplicate slug %q", entry.Slug)
		}
		slugs[entry.Slug] = true
		score, err := completion(entry.Progress)
		if err != nil {
			return Snapshot{}, fmt.Errorf("%s: %w", entry.Slug, err)
		}
		result.Projects = append(result.Projects, ScoredProject{
			Project: entry.Project, Completion: score,
			Frozen: entry.Stage == "Archived" || entry.Stage == "Discontinued",
		})
		for _, note := range entry.Activity {
			date, err := time.Parse(time.DateOnly, note.Date)
			if err != nil || date.Year() < 1 || date.Format(time.DateOnly) != note.Date {
				return Snapshot{}, fmt.Errorf("%s: invalid activity date %q", entry.Slug, note.Date)
			}
			result.Activity = append(result.Activity, Activity{Note: note, Slug: entry.Slug})
		}
	}
	sort.SliceStable(result.Activity, func(i, j int) bool {
		return result.Activity[i].Date > result.Activity[j].Date
	})
	if len(result.Activity) > 0 {
		result.AsOf = result.Activity[0].Date
	}
	return result, nil
}

func run(input io.Reader, output io.Writer) error {
	var entries []Entry
	decoder := json.NewDecoder(input)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&entries); err != nil {
		return fmt.Errorf("read manifest: %w", err)
	}
	if entries == nil {
		return errors.New("manifest must be an array")
	}
	if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
		return errors.New("trailing data after manifest")
	}
	result, err := snapshot(entries)
	if err != nil {
		return err
	}
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	return encoder.Encode(result)
}

func main() {
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
