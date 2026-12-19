# Phase 3 handoff

**Phase 3 checkpoint:** All five steps are complete. Step 1 merged in PR #3 (`cf856ec`), Step 2 in PR #4 (`7a02e17`), Step 3 in PR #7 (`60b59e9`), and Step 4 in PR #8 (`9abdebf`). Step 5 merged in PR #9 (`c9de3aa`), after PR #10 (`bab05bb`) refined cancellation and logging. PR #11 (`f761879`) closed Phase 3 with reviewed estimates, and [post-merge CI passed](https://github.com/DeanDiCarlo/portfolio/actions/runs/50155574304). See the [optional Observatory preview](observatory.md#optional-import-history), [PostgreSQL walkthrough](postgres.md), [REST walkthrough](rest-api.md), and [OpenAPI contract](../api/openapi.yaml). The default site is snapshot-only; optional history is a loopback preview. Visual refinement and hosting evaluation followed Phase 3.

**Step 1 evidence:** Both Go packages passed tests and vet; snapshot regeneration produced no diff. **Step 2 evidence:** Go tests and vet passed, and snapshot regeneration produced no diff. The seven successful responses, both JSON 404s, and a JSON 405 matched OpenAPI on loopback. **Step 3 coverage:** Tests exercise request IDs and log redaction, cache eligibility and revalidation, recovery, deadlines, cancellation, rate limits, and shutdown.

**Step 4 evidence:** The isolated PostgreSQL 17 integration suite passed from a fresh volume, covering migration and role setup, identical reruns, distinct revisions, conflict rollback, ordering, isolation, and null versus zero. On the dev API, FinSight started with `available` and `[]`. Importing `60b59e9` inserted seven rows; reimporting skipped all seven. FinSight returned one entry with `completion: 100`. Stopping PostgreSQL yielded `unavailable` and `null` while readiness stayed `ready`; starting the database and rerunning the migration restored the same history without restarting the API. Go tests, vet, module verification, race tests, and snapshot byte comparison passed. A fresh isolated frontend install passed lint, typecheck, build, and the SVG check.

**Step 5 evidence:** Twelve Node tests, lint, typecheck, both production builds, and SVG checks passed. With the API offline, static Observatory HTML kept milestone evidence and showed zero history disclosures by default and seven when enabled. A build using port `6000` warned and kept the snapshot-only view. Snapshot bytes were unchanged.

- **Live loopback:** Chromium made no history request on page load. Opening FinSight while Go was offline made one `no-store` request and showed unavailable. Once Go was available, retry showed the existing `60b59e9` import, UTC time, and 100% completion without replacing the snapshot. Stopping and restoring PostgreSQL showed unavailable and then the same record on retry without restarting Go. An unknown slug returned `404` with `no-store`.
- **Browser and synthetic cases:** Chromium at 1440px and 390px showed no overflow or hydration errors. A disclosure opened before hydration loaded once after hydration. Intercepted responses covered empty history, malformed JSON, an invalid scope version, a valid older differing projection, timeout without `AbortSignal.any`, close/reopen with a late response, and six rows with keyboard focus after Show more. With JavaScript disabled, snapshot evidence, the engineering log, and case-study navigation remained usable. The log filter continued to work with JavaScript.

**Estimate closeout:** Reviewed estimates add only the weights of complete milestones. They do not measure project health or adoption. FinSight remains at v1; the other six entries move to v2. Halocline's remaining 35% and Muto's remaining 10% describe unfinished original scope, not active work or specific missing features. See the [Observatory scoring notes](observatory.md#scope-estimates).

**Release status:** See the [v1.2.0 changelog](../CHANGELOG.md#120) for the Phase 3 source changes and [GitHub releases](https://github.com/DeanDiCarlo/portfolio/releases) for publication status. At Phase 3 closeout the site had not been deployed. See [production verification](launch.md#production-verification) for the later deployment.

## Sources of truth and decision

- [Contributor instructions](../AGENTS.md) set review and authorization rules. [System design](../SYSTEM_DESIGN.md) sets scope; [OpenAPI](../api/openapi.yaml) defines the implemented read contract.
- Trusted [project MDX](../content/projects) and the [portfolio entry](../content/portfolio.json) supply approved metadata. The [tracked snapshot](../generated/observatory.json) is the public build and initial API input. The [shared Go domain](../go/internal/observatory/snapshot.go) owns scoring and activity ordering; the [CLI](../go/cmd/observatory/main.go) owns JSON input and output.
- **Decision:** Keep the UI static-first and the initial API read-only. Share the domain rather than recomputing scores in two places. Loading a known snapshot makes the first API testable without a database or network access. Add history, storage, and optional UI integration in separate PRs so contract changes, failure modes, and hosting decisions can be reviewed independently.

## Ordered PRs and gates

Start only one PR at a time from the latest merged `main`. Wait for green checks and explicit owner approval before merge, then branch for the next authorized step. Reply to inline review with the fix and evidence before resolving. Do not automatically push, tag, create a release, grant approval, deploy, or provision a provider.

1. **`refactor/observatory-core` (merged).** Shared types, validation, scoring, and ordering without changing CLI decoding, formatting, or generated bytes.
2. **`feat/go-rest-api` (merged).** Local `go/cmd/api` and reusable `net/http` handler that load the snapshot once. OpenAPI and `httptest` cover the seven GETs, JSON errors, unknown completion (`null`) versus `0`, and `not_monitored` project health versus API readiness. No writes.
3. **`feat/api-middleware` (merged).** Request IDs, sanitized structured `slog` with route templates, panic recovery, deadlines, rate limits, caching/ETags, and local graceful shutdown. No raw query strings or private data in request logs.
4. **`feat/postgres-persistence` (merged).** Local Compose PostgreSQL, bounded `pgx` pools, and versioned migrations. An offline import appends one record per project and source revision. Identical reruns are idempotent; conflicting records roll back the import. No HTTP writes.
5. **`feat/observatory-api-integration` (merged).** Keep the tracked snapshot as the initial view and load optional same-origin history only when opened. No network calls during the build. Keep the snapshot usable without JavaScript and distinguish unavailable history from an available but empty list.

From the repository root with Go 1.27.5 on `PATH`, run the shared Go checks:

```sh
go -C go test ./... && go -C go vet ./...
go -C go test -race ./internal/api ./cmd/api
sh scripts/postgres.sh test
npm run observatory && git diff --exit-code -- generated/observatory.json
git diff --check
```

**Hosting preflight (separate approval for deployment):** Compare supported runtimes, module placement, request and resource limits, cold starts, connection budgets, pooler and prepared-statement mode, quotas, and costs. Do not assume compatibility, any provider, or a free tier. Later platform phases, telemetry, Inspector, analytics, and Command/Ask are out of scope.
