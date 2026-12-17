package history

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeanDiCarlo/portfolio/go/internal/observatory"
)

type Entry struct {
	SourceRevision string    `json:"sourceRevision"`
	ImportedAt     time.Time `json:"importedAt"`
	Stage          string    `json:"stage"`
	ScopeVersion   *int      `json:"scopeVersion"`
	Completion     *int      `json:"completion"`
	Frozen         bool      `json:"frozen"`
}

func Open(ctx context.Context, url string) (*pgxpool.Pool, error) {
	if strings.TrimSpace(url) == "" {
		return nil, errors.New("missing PostgreSQL history configuration")
	}
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	config.MaxConns = 4
	config.MinConns = 0
	config.MinIdleConns = 0
	config.MaxConnIdleTime = 5 * time.Minute
	config.MaxConnLifetime = 30 * time.Minute
	config.ConnConfig.ConnectTimeout = time.Second
	return pgxpool.NewWithConfig(ctx, config)
}

var sourceRevision = regexp.MustCompile(`^[0-9a-f]{40}$`)

func Import(ctx context.Context, pool *pgxpool.Pool, revision string, s observatory.Snapshot) (int, error) {
	if !sourceRevision.MatchString(revision) {
		return 0, errors.New("source revision must be 40 lowercase hexadecimal characters")
	}
	inserted := 0
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		for _, p := range s.Projects {
			var version *int
			if p.Progress != nil {
				version = &p.Progress.Version
			}
			args := []any{p.Slug, revision, p.Stage, version, p.Completion, p.Frozen}
			tag, err := tx.Exec(ctx, `
				INSERT INTO observatory.project_history (slug, source_revision, stage, scope_version, completion, frozen)
				VALUES ($1, $2, $3, $4, $5, $6)
				ON CONFLICT (slug, source_revision) DO NOTHING`, args...)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 0 {
				inserted++
				continue
			}
			var same bool
			err = tx.QueryRow(ctx, `
				SELECT stage = $3 AND scope_version IS NOT DISTINCT FROM $4
				    AND completion IS NOT DISTINCT FROM $5 AND frozen = $6
				FROM observatory.project_history WHERE slug = $1 AND source_revision = $2`, args...).Scan(&same)
			if err != nil {
				return err
			}
			if !same {
				return fmt.Errorf("history conflict for %s", p.Slug)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return inserted, nil
}

func List(ctx context.Context, pool *pgxpool.Pool, slug string) ([]Entry, error) {
	rows, err := pool.Query(ctx, `
		SELECT source_revision, imported_at, stage, scope_version, completion, frozen
		FROM observatory.project_history WHERE slug = $1
		ORDER BY imported_at DESC, source_revision DESC LIMIT 50`, slug)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	entries := []Entry{}
	for rows.Next() {
		var entry Entry
		if err := rows.Scan(&entry.SourceRevision, &entry.ImportedAt, &entry.Stage,
			&entry.ScopeVersion, &entry.Completion, &entry.Frozen); err != nil {
			return nil, err
		}
		entry.ImportedAt = entry.ImportedAt.UTC()
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return entries, nil
}
