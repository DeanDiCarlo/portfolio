package history

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DeanDiCarlo/portfolio/go/internal/observatory"
)

func TestOpen(t *testing.T) {
	if pool, err := Open(t.Context(), " "); err == nil || pool != nil {
		t.Fatal("blank history configuration was accepted")
	}
	if pool, err := Open(t.Context(), "postgres://["); err == nil || pool != nil {
		t.Fatal("malformed history configuration was accepted")
	}
	pool, err := Open(t.Context(), "postgres://observatory_reader@127.0.0.1:1/observatory?sslmode=disable")
	if err != nil {
		t.Fatal("valid configuration must not require a live database")
	}
	defer pool.Close()
	c := pool.Config()
	if c.MaxConns != 4 || c.MinConns != 0 || c.MinIdleConns != 0 || c.MaxConnIdleTime != 5*time.Minute ||
		c.MaxConnLifetime != 30*time.Minute || c.ConnConfig.ConnectTimeout != time.Second {
		t.Fatal("unexpected history pool limits")
	}
}

func TestImportRejectsInvalidRevisionBeforeDB(t *testing.T) {
	for _, revision := range []string{"", strings.Repeat("a", 39), strings.Repeat("a", 41), strings.Repeat("A", 40), strings.Repeat("z", 40)} {
		if n, err := Import(t.Context(), nil, revision, observatory.Snapshot{}); err == nil || n != 0 {
			t.Fatalf("invalid revision %q: inserted=%d err=%v", revision, n, err)
		}
	}
}

func TestPostgresHistory(t *testing.T) {
	readerURL, readerSet := os.LookupEnv("OBSERVATORY_TEST_READER_URL")
	writerURL, writerSet := os.LookupEnv("OBSERVATORY_TEST_WRITER_URL")
	if !readerSet && !writerSet {
		t.Skip("requires the isolated local PostgreSQL test database")
	}
	if readerURL == "" || writerURL == "" {
		t.Fatal("both PostgreSQL test URLs are required")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	openPool := func(url string) *pgxpool.Pool {
		t.Helper()
		pool, err := Open(ctx, url)
		if err != nil {
			t.Fatal("could not configure the PostgreSQL test pool")
		}
		t.Cleanup(pool.Close)
		return pool
	}
	reader, writer := openPool(readerURL), openPool(writerURL)
	checkPrivileges := func(pool *pgxpool.Pool, wantInsert bool) {
		t.Helper()
		var canRead, canInsert, canUpdate, canDelete bool
		err := pool.QueryRow(ctx, `
			SELECT has_table_privilege(current_user, 'observatory.project_history', 'SELECT'),
			       has_table_privilege(current_user, 'observatory.project_history', 'INSERT'),
			       has_table_privilege(current_user, 'observatory.project_history', 'UPDATE'),
			       has_table_privilege(current_user, 'observatory.project_history', 'DELETE')`).
			Scan(&canRead, &canInsert, &canUpdate, &canDelete)
		if err != nil {
			t.Fatal("could not read PostgreSQL test role privileges")
		}
		if !canRead || canInsert != wantInsert || canUpdate || canDelete {
			t.Fatalf("unexpected role privileges: read=%t insert=%t update=%t delete=%t", canRead, canInsert, canUpdate, canDelete)
		}
	}
	checkPrivileges(reader, false)
	checkPrivileges(writer, true)

	var nonce [8]byte
	rand.Read(nonce[:])
	prefix := "test-history-" + hex.EncodeToString(nonce[:])
	known, unknown, newSlug := prefix+"-known", prefix+"-unknown", prefix+"-new"
	first, second := strings.Repeat("f", 40), strings.Repeat("1", 40)
	zero := 0
	project := observatory.ScoredProject{
		Project:    observatory.Project{Slug: known, Stage: "Discovery", Progress: &observatory.Progress{Version: 2}},
		Completion: &zero,
	}
	archived := observatory.ScoredProject{Project: observatory.Project{Slug: unknown, Stage: "Archived"}, Frozen: true}
	initial := observatory.Snapshot{Projects: []observatory.ScoredProject{project, archived}}
	list := func(slug string) []Entry {
		t.Helper()
		entries, err := List(ctx, reader, slug)
		if err != nil {
			t.Fatal("could not list test history")
		}
		return entries
	}
	importSnapshot := func(revision string, s observatory.Snapshot, want int) {
		t.Helper()
		if n, err := Import(ctx, writer, revision, s); err != nil || n != want {
			t.Fatalf("expected %d inserted; got %d (database error: %t)", want, n, err != nil)
		}
	}

	importSnapshot(first, initial, 2)
	before := list(known)
	importSnapshot(first, initial, 0)
	if same := list(known); len(before) != 1 || !reflect.DeepEqual(same, before) {
		t.Fatal("reimport changed a history entry")
	}
	importSnapshot(second, observatory.Snapshot{Projects: []observatory.ScoredProject{project}}, 1)
	entries := list(known)
	if len(entries) != 2 || entries[0].SourceRevision != second || entries[1].SourceRevision != first ||
		entries[0].ImportedAt.Before(entries[1].ImportedAt) {
		t.Fatalf("expected the two revisions in import order: %+v", entries)
	}
	for _, entry := range entries {
		if entry.Stage != project.Stage || entry.ScopeVersion == nil || *entry.ScopeVersion != 2 ||
			entry.Completion == nil || *entry.Completion != 0 || entry.Frozen ||
			entry.ImportedAt.IsZero() || entry.ImportedAt.Location() != time.UTC {
			t.Fatalf("unexpected scored history entry: %+v", entry)
		}
	}
	other := list(unknown)
	if len(other) != 1 || other[0].SourceRevision != first || other[0].Stage != archived.Stage ||
		other[0].ScopeVersion != nil || other[0].Completion != nil || !other[0].Frozen {
		t.Fatalf("project isolation or unknown progress lost: %+v", other)
	}

	changed := project
	changed.Stage = "In development"
	newProject := observatory.ScoredProject{Project: observatory.Project{Slug: newSlug, Stage: "Discovery"}}
	conflict := observatory.Snapshot{Projects: []observatory.ScoredProject{newProject, changed}}
	if n, err := Import(ctx, writer, first, conflict); n != 0 || err == nil || !strings.HasPrefix(err.Error(), "history conflict") {
		t.Fatalf("expected a consistency conflict and zero inserts; got %d (error: %t)", n, err != nil)
	}
	if missing := list(newSlug); missing == nil || len(missing) != 0 || !reflect.DeepEqual(list(known), entries) {
		t.Fatal("conflicting import did not roll back without changing existing rows")
	}
}
