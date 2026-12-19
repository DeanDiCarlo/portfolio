# Local PostgreSQL history

Use Go 1.27.5, Docker with the Compose plugin, Git, and OpenSSL. Run commands from the repository root:

```sh
sh scripts/postgres.sh up
sh scripts/postgres.sh import
sh scripts/postgres.sh api -addr 127.0.0.1:8081
```

In a second terminal, read the imported history:

```sh
curl -i http://127.0.0.1:8081/api/v1/projects/finsight/history
```

The `portfolio-history` Compose project binds PostgreSQL 17 to loopback port 5433. The script generates independent local admin, reader, and writer passwords in the ignored `.env.postgres` with owner-only permissions. Keep that file with its named volume; reruns do not rotate existing database passwords. Do not commit, display, or copy those credentials into command logs. `sh scripts/postgres.sh stop` stops PostgreSQL without removing the volume.

## Import and read behavior

- `up` applies the rerunnable [versioned SQL](../db/migrations/001_project_history.sql) in file order and then the separate [local role grants](../db/local-roles.sql). There is no migration framework and the API does not run migrations.
- `import` reads `generated/observatory.json` from the exact commit at `HEAD`, not from a working-tree file, and validates it on stdin. The writer can select and insert, but cannot update or delete existing history. A transaction inserts one narrow row per project and source revision. Identical reruns skip existing rows; a different value for an existing key rolls back the whole import. Multiple revisions can share one scope version.
- `api` uses a separate read-only role. The optional `pgx` pool does not connect eagerly, holds at most four connections, and is closed at shutdown. Only history reads use it, with at most 750 ms per read. The API orders up to 50 rows newest import first, breaking ties by descending source revision. Import time records when PostgreSQL received the batch, not when Git created the commit. Unconfigured or failed history returns `unavailable` with `null`; a successful read with no rows returns `available` with `[]`.

Normal `go -C go test ./...` and static builds do not need PostgreSQL. Run `sh scripts/postgres.sh test` for the opt-in integration suite. It uses the distinct `portfolio-history-test` Compose project, port 5434, `.env.postgres-test`, and a separate volume. Test imports use synthetic slugs unique per run. The script stops the test database on exit and preserves the volume.

This setup is local only. It does not verify hosting, Supabase, monitoring, or any frontend integration. The portfolio continues to read its tracked static snapshot.
