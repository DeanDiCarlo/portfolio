# Phase 3 handoff

**Current checkpoint:** Step 1 is implemented on `refactor/observatory-core`, based on merged `main` at `3ba5391`, pending review. No API, database, or integration is implemented. Next: review Step 1 and wait for it to merge before branching for Step 2. Update this checkpoint at every handoff with the branch, completed checks and evidence, blockers, and the next approved step.

**Step 1 evidence:** Both Go packages passed tests and vet. Regeneration produced no diff in `generated/observatory.json`. After merge, confirm the refactor is in `main` before starting Step 2, even if this checkpoint still says pending.

**Release status:** [v1.1.0](https://github.com/DeanDiCarlo/portfolio/releases/tag/v1.1.0) is a source release dated 2026-12-17 UTC. `v1.2.0` is a Phase 3 target, not a release or deployment claim. The site is not deployed to Vercel.

## Sources of truth and decision

- [Contributor instructions](../AGENTS.md) set review and authorization rules. [System design](../SYSTEM_DESIGN.md) sets scope and the proposed routes. Keep the public API contract in a checked-in OpenAPI document starting with Step 2.
- Trusted [project MDX](../content/projects) and the [portfolio entry](../content/portfolio.json) supply approved metadata. The [tracked snapshot](../generated/observatory.json) is the public build and initial API input. The [shared Go domain](../go/internal/observatory/snapshot.go) owns scoring and activity ordering; the [CLI](../go/cmd/observatory/main.go) owns JSON input and output.
- **Decision:** Keep the UI static-first and the initial API read-only. Share the domain rather than recomputing scores in two places. Loading a known snapshot makes the first API testable without a database or network access. Add history, storage, and optional UI integration in separate PRs so contract changes, failure modes, and hosting decisions can be reviewed independently.

## Ordered PRs and gates

Start only one PR at a time from the latest merged `main`. Wait for green checks and explicit owner approval before merge, then branch for the next authorized step. Reply to inline review with the fix and evidence before resolving. Do not automatically push, tag, create a release, grant approval, deploy, or provision a provider.

1. **`refactor/observatory-core` (implemented on branch; pending review).** Move types, validation, scoring, and ordering into the shared Go domain. Keep CLI decoding and formatting unchanged. Gate: package tests and vet pass, and regeneration leaves the tracked snapshot byte-for-byte unchanged.
2. **`feat/go-rest-api`.** Add a local `go/cmd/api` using standard `net/http` and a reusable handler. Read the tracked snapshot once at startup. Add OpenAPI and `httptest` coverage for seven GETs under `/api/v1`: `/projects`, `/projects/{slug}`, `/projects/{slug}/progress`, `/projects/{slug}/health`, `/projects/{slug}/history`, `/activity`, and `/health`. Test JSON errors and 404s for unknown slugs; preserve unknown completion (`null`) versus a real `0`. Project health is `not_monitored`, not the API readiness returned by `/health`. Until history exists, report it as unavailable, not empty. No writes. Gate: Go checks and tests matching the contract with fixed snapshots.
3. **`feat/api-middleware`.** Add request IDs, sanitized structured `slog` with route templates, panic recovery, deadlines, rate limits, caching/ETags, and local graceful shutdown. Gate: Go checks and focused tests for headers, conditional reads, timeouts, recovery, rate limits, and shutdown. Do not log raw query strings or private data.
4. **`feat/postgres-persistence`.** Use local Compose Postgres, `pgx` with bounded pooling, and versioned migrations. Import only trusted public data offline. Append one history record per project per source revision, not per scope version; multiple revisions can share a scope version. Reimports of the same project/revision are idempotent. No writes from requests. Gate: Go checks, local migrations on a fresh database, and tests for reruns and multiple revisions with the same scope version. Supabase is a possible hosting target only after approval.
5. **`feat/observatory-api-integration`.** Keep the tracked snapshot as the initial view and hydrate optional same-origin history only; no network calls during the build. Keep the static view usable without JavaScript. Gate: `npm run lint`, `npx tsc --noEmit`, `npm run build`, and browser checks for DB failure, wrong versions, stale data, timeouts, and navigation without JavaScript. Explicitly distinguish unavailable history from an available but empty list.

From the repository root with Go 1.25 on `PATH`, run the shared Go checks:

```sh
go -C go test ./... && go -C go vet ./...
npm run observatory && git diff --exit-code -- generated/observatory.json
git diff --check
```

**Hosting preflight (separate approval):** Confirm Vercel Go module placement and supported runtime, request and resource limits, cold starts, connection budgets, pooler and prepared-statement mode, quotas, and costs. Do not assume the free tier or compatibility. Later platform phases, telemetry, Inspector, analytics, and Command/Ask are out of scope.
