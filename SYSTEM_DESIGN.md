# Portfolio system design

## Static launch

The engineering notebook gives a recruiter a quick read on what exists and an engineer a closer look at decisions, evidence, and limitations. `/` features FinSight, RedBrick, and TEACh in that order, separates Schneider Electric as work in progress, then shows experience and the archive. `/about` covers education, credentials, and verification practice. `/dean-dicarlo-general.pdf` serves the general resume. `/projects/[slug]` generates only for entries with bodies: four case studies, no Halocline or Muto page, and 404s for unknown slugs.

One loader reads trusted local MDX with gray-matter, validates strict Zod frontmatter, rejects duplicate slugs, and sorts the index and routes. The server evaluates project bodies with `@mdx-js/mdx` and `Decision` at build time. The design uses Next.js App Router, TypeScript, Tailwind, local fonts, and authored technical diagrams. The default static site has no runtime GitHub access, external content source, CMS, database, auth, or live AI sandbox. The portfolio and Observatory source is published on [GitHub](https://github.com/DeanDiCarlo/portfolio), and the site is [public](https://deandicarlo.vercel.app). See the [Phase 3 handoff](docs/phase-3.md) for the ordered PRs and review gates; this roadmap does not authorize provisioning.

The [interaction design](INTERACTION_DESIGN.md) records the later demo-to-Inspector flow and deferred stretch goals for Command, Ask, and model-assisted discovery. Phase 1 uses ordinary links, including stable case-study evidence anchors. There is no discovery dialog or placeholder demo, and no dependency on a Go API, telemetry service, or model provider.

The [metadata policy](lib/site.ts) reads `SITE_ORIGIN` at build time, not from a request. Without a configured origin, or with a non-production `VERCEL_ENV`, the site omits canonical and social URLs, sends noindex directives and lists no sitemap entries. An approved origin enables seven page URLs, not the PDF, API or archive-only projects. The only permitted origin under vercel.app is https://deandicarlo.vercel.app. The previous public address redirects there at the domain level. The [launch checklist](docs/launch.md) distinguishes indexing from access control.

## Project Observatory

`/observatory` shows a project index with expandable milestone evidence and a filterable, dated engineering log. Home links to it, and case studies show their scope summary. Stage, scope completion, future operational health, and engineering activity are independent. The log is written and reviewed in source; never auto-publish commits or pull from private repositories. The static Observatory [source was released](https://github.com/DeanDiCarlo/portfolio/releases/tag/v1.1.0) on 2026-12-17 UTC, before the initial deployment.

The [Observatory design](docs/observatory.md) records the visual concept and the portfolio’s self-entry.

The scope for each completion model needs a concrete definition of done:

| Project | Definition of done for the documented scope |
| --- | --- |
| FinSight | Research evaluation, comparisons, findings, and limitations documented. A negative result can complete the study. |
| RedBrick | Build and verify the staged site, obtain client sign-off, then verify production cutover and complete handoff. |
| TEACh | Validate staff workflows, verify authorized integration and access controls, and complete authorized deployment and staff handoff. The offline MVP is synthetic. |
| Schneider Electric | Capstone deliverables completed and accepted by stakeholders. |
| Halocline | Original explorer scope at archival. The documented explorer and synthetic benchmarks carry 65%; the remaining original scope carries 35%. This does not imply field validation. |
| Muto | Original product scope at discontinuation. Built course-to-lab functionality carries 90%; the remaining original scope carries 10%. This does not imply adoption. |
| Portfolio | A reviewed engineering platform verified at its public URL, including observability, approved project monitoring, recorded and isolated live inspection, privacy controls, and a platform case study. |

### Scope, evidence, and snapshot

Strict Zod validates optional `progress`, `blocker`, `nextMilestone`, and `activity` in project frontmatter; the Observatory self-entry lives separately in [`content/portfolio.json`](content/portfolio.json). Each activity date is a quoted ISO date in YAML. Use only the approved categories and include why the note matters.

Only reviewed scopes have weights: positive integers totaling 100 per version. Estimated completion is the sum of `complete` weights; in-progress, pending, and blocked milestones contribute zero. These estimates describe progress toward an authored goal, not uptime, adoption, or delivery acceptance. Complete milestones require a public evidence summary, even when unscored. Missing or unreviewed scope is **unknown**, not 0%. All seven entries have reviewed estimates in the Phase 3 closeout; FinSight remains at v1, with the other six at v2. Freeze archived and discontinued work at its last documented scope. Remaining historical weight is unfinished, not an active roadmap or a list of missing features. When scope or weights change, increment the scope version, include the reason, and preserve earlier snapshots in Git. Scope versions are separate from SemVer repository releases and deployment verification.

`npm run observatory` passes an allowlisted JSON manifest (no MDX bodies or archive links) to the offline Go 1.27.5 CLI. The CLI preserves project order and sorts notes newest first, with ties in manifest order. Track [`generated/observatory.json`](generated/observatory.json) with its source changes; CI tests the CLI and verifies byte-for-byte regeneration. The site imports the snapshot in dev and production; no Go runtime or external service is required. `asOf` means the latest note date, not an uptime or deployment signal.

## Proposed platform architecture

```text
Trusted local MDX -> Next/Zod validates -> public JSON manifest
  -> offline Go CLI -> versioned snapshot -> static portfolio + Project Observatory
                                          -> embedded in the read-only Go API
Opt-in local history -> same-origin Next adapter -> loopback Go API -> local PostgreSQL
Vercel Services -> Next adapter -> private Go API (request-time binding, no hosted history)
```

Static reading uses the tracked snapshot without an API call. The optional local history UI leaves that snapshot in place when the API is unreachable. There is no hosted database, project monitoring, application telemetry export, or visitor analytics.

Future components, subject to separate approval:

```text
GitHub Actions schedule -> concurrent Go worker
Go API + worker -> pgx -> Supabase Postgres (project health)
Next.js history adapter + private Go API -> OTLP -> private Grafana Cloud (candidate)
Opt-in demo -> Go public projection -> Platform Inspector
Consented events / voluntary introductions -> private Supabase schema + outbox
                                             -> authorized dashboard / notifications
```

Do not fabricate live data. A proposed GitHub Actions schedule would run the Go worker; keep monitoring out of request handlers. Hosting evaluation should compare same-origin routing, Go support, cold starts, execution limits, connection budgets, and quotas before choosing a host or database. Static delivery plus serverless avoids operating a persistent service, but accepts cold starts and scheduler jitter. Services in the proposal are candidates, not requirements; no provider or spend is approved.

[ADR 001](docs/decisions/001-production-hosting.md) records the initial Vercel Hobby deployment. Next.js on Node.js 24 is the only publicly routed service. Its dynamic history adapter can call the private Go 1.25 API through `OBSERVATORY_API_URL` at request time. The Go build embeds the same tracked snapshot through a local module in `generated/`. Production has no history controls. See [production verification](docs/launch.md#phase-4b-closeout) for the promotion, discovery checks and remaining screen-reader coverage.

The [local history Compose setup](docs/postgres.md) runs only PostgreSQL. Start telemetry tests with in-memory exporters and local doubles, not another service.

### Implemented local API

All paths below are under `/api/v1`. The [five Phase 3 steps](docs/phase-3.md) are merged through PR #9 (`c9de3aa`), after PR #10 (`bab05bb`) refined cancellation and logging. [Main CI passed](https://github.com/DeanDiCarlo/portfolio/actions/runs/50125035868). The [OpenAPI contract](api/openapi.yaml) specifies the seven read responses; see the [REST walkthrough](docs/rest-api.md) for startup and examples. The API loads the tracked snapshot once. The default static site does not depend on it.

| Method | Path | Response or purpose |
| --- | --- | --- |
| GET | `/projects` | Public project summaries, stages, and snapshot versions |
| GET | `/projects/{slug}` | Public project detail |
| GET | `/projects/{slug}/progress` | Versioned scope and milestone evidence |
| GET | `/projects/{slug}/health` | Explicitly `not_monitored` |
| GET | `/projects/{slug}/history` | Up to 50 imported public scope and stage records; no monitoring history |
| GET | `/activity` | Curated, dated public engineering notes |
| GET | `/health` | API readiness, without internals or project uptime claims |

Step 3 generates request IDs, logs only a bounded method and route template with status, duration, and outcome, and buffers the public snapshot response so panic recovery, a two-second deadline, and cancellation can discard incomplete output. A deadline yields `503 request_timeout`; cancellation attempts `503 request_canceled`, which a disconnected client might not receive. A single in-process token bucket starts with a burst of 60 and refills at 30 requests per second. It keeps no per-client state and is not a production traffic-control design. The local server drains active requests for up to five seconds on shutdown.

Only successful project list, detail, progress, and activity reads are publicly cacheable, for up to 60 seconds with a versioned content ETag. Readiness, project health, history, and errors are `no-store`. Future body-bearing endpoints need explicit body size limits. Inspection, event, introduction, and private dashboard responses must remain `no-store`. Never log raw payloads, identifying request data, or sensitive URLs.

### Local history

An offline importer validates the committed public snapshot and appends one narrow history row per project and source revision in a single transaction. Identical reimports leave existing rows unchanged; a different projection for an existing key rolls back the entire import. Scope versions do not identify imports. The local writer can select and insert; the API reader can only select. Versioned SQL and role grants are applied outside either program.

The API's optional bounded `pgx` pool is lazy and only the history route uses it. A known slug gets `available` with a list (possibly empty) on success, or `unavailable` with `null` if the reader is unconfigured, fails, or exceeds the 750 ms read budget. Snapshot-backed routes and readiness do not depend on PostgreSQL.

Step 5 adds [opt-in import history](docs/observatory.md#optional-import-history) to the Observatory only. `OBSERVATORY_API_PORT` enables the local control; a standalone production preview needs the same setting at build and startup. An opened panel requests a same-origin Next route that validates the project slug and parsed history before returning it. The adapter uses the configured service binding, or the fixed loopback endpoint if there is no binding, with no redirects, client credentials, or shared caching. Builds and initial page loads make no history requests. The UI labels rows with import time and source revision and notes when the latest projection differs from the snapshot. A match does not prove source sync, and scope version is not API version. No hosted database, live monitoring, telemetry, or private data is in scope.

### Proposed API and telemetry

Future `/api/v1` capabilities include approved target observations, opt-in inspection (`POST /inspections` and caller-bound `GET /inspections/{handle}`), consent-gated `POST /events`, and a separate voluntary `POST /introductions`. These are not part of the implemented contract.

#### Private observability
The [preview trace configuration contract](docs/phase-4d-verification.md#preview-trace-configuration) applies to both Node and Go. Both parsers require explicit preview opt-in before credential lookup and pin the trace gateway. Neither parser activates export.

The Go preview exporter rebuilds OTLP protobuf batches from allowlisted history spans and attributes. The preview processor dispatches asynchronously at two spans or after 200 ms. Concurrent requests may share a batch. Each batch gets one direct HTTPS attempt with a one-second timeout, no redirects and no proxy. A rejected span or partial response marks the batch as failed without retrying accepted spans. Local TLS tests exercise the factory. Both services require the exact preview branch and switch described in the [hosted trace runbook](docs/phase-4d-verification.md#first-hosted-trace).

The Node history route schedules eligible exports through Next.js `after()`. Local tests inject a request-scoped tracer factory and a post-response scheduler. Each route instance permits four concurrent sessions with two spans each. Cleanup waits up to 250 ms after the response. Unsettled exports or shutdowns retain their slots, so sustained stalls can disable tracing while ordinary history reads continue. Failed scheduling drops the spans. Hosted callback execution and delivery remain unverified.

The Node factory accepts only an enabled, validated parser result and emits one OTLP/HTTP protobuf batch per export attempt, using a dedicated HTTPS agent and a 225 ms deadline. The factory remains injectable for the synthetic history runtime. See the [local Node transport verification](docs/observability.md#node-preview-trace-transport).

Phase 4D isolates one synthetic request in a protected preview. The opt-in Node adapter accepts only a query-free `GET /api/observatory/portfolio/history` with a valid `x-portfolio-synthetic` credential. It starts a fresh trace and sends a separate `x-portfolio-synthetic-upstream` credential with the new trace context only to the pinned origin at `/api/v1/projects/portfolio/history`. Both credentials must be distinct server-side values encoded as 64 lowercase hexadecimal characters. The caller credential never crosses the service boundary. Go authenticates the handoff before selecting a separate synthetic reader and tracer. Both handlers share a rate limit. The executable supplies empty preview options by default. Ineligible requests retain ordinary history behavior. Hosted activation and delivery remain unverified.

[ADR 002](docs/decisions/002-observability-architecture.md) proposes tracing across the Next.js history adapter and private Go API. A [synthetic loopback test](docs/observability.md#local-trace-evidence) verifies parentage between the Node adapter and Go API. A [local OTLP experiment](docs/observability.md#local-otlp-evidence) checks the encoded trace and distinguishes receiver rejection from application failure. A [local metric comparison](docs/observability.md#local-metric-evidence) checks cumulative and delta exports, provider resets and overlapping writers. Neither deployed service enables application tracing or export. The [telemetry policy and verification plan](docs/observability.md) defines which fields may leave the process and how to verify delivery without depending on it. Keep backend access private. API activity cannot establish website uptime, portfolio progress or visitor behavior.

A [local structured-log experiment](docs/observability.md#local-structured-log-evidence) projects a Go history request's terminal log into one OTLP record and checks its link to the sampled HTTP server span. The fixture exports after the response. A running log bridge and hosted log delivery remain separate decisions.

The [local dashboard preview](docs/private-dashboards.md) queries synthetic Prometheus data from a loopback-only, authenticated Grafana instance. It shows HTTP request rate and latency alongside history outcomes and sample age. Prometheus evaluates one history-reader warning rule. Protected-preview ingestion and private dashboard acceptance still depend on hosted verification.

For future scheduled work, propagate cancellation across goroutines, bound each run and distinguish missed runs from stale data. Do not instrument workers that do not exist.

#### Public project health

Monitor only explicitly approved public URLs from configuration, never visitor inputs. Deduplicate by target and scheduled UTC slot. Distinguish success, target-attributable failure, monitor error, and missed slot; the last two are not eligible samples or incidents.

Observed availability is successful samples divided by eligible samples (successes plus target failures). Show eligible samples versus scheduled slots as coverage for UTC 24h, 7d, and 30d windows. Report last success, median and p95 latency for successful samples, and observed incidents with gaps made explicit. With no eligible data or no eligible observation in more than two intervals, show **unknown**; keep last success and timestamped history separate from current status. Unmonitored is not healthy or unhealthy.

## Proposed: Platform Inspector

The public Inspector has **Traces**, **Logs**, **Metrics**, and **Architecture** tabs. Ship reviewed recordings first and label **recorded**, **simulated**, and **live** distinctly. Example scenarios: serve a project snapshot, fall back when its optional health lookup fails, and simulate a missed monitor slot. Never create synthetic telemetry and label it live.

Live runs require explicit opt-in. A rate-limited `POST /api/v1/inspections` accepts only an allowlisted scenario key, launches an isolated demo run, and issues a short-lived opaque handle bound to the caller. `GET /api/v1/inspections/{handle}` returns pending, ready, or expired, with no caching; other callers cannot resolve the handle. Set deadlines on execution and retrieval. On timeout or unavailable telemetry, label the reason and offer the recorded fallback explicitly.

The Go server reads only that run’s bounded Tempo/Loki data and emits a fixed public projection: allowlisted operation names and safe events, relative timing, and local span/parent IDs. Never expose raw telemetry fields, query or search controls, secrets, internal URLs, or other users’ data. The Metrics tab uses separately queried aggregate Mimir series from approved demo metrics only when volume is sufficient; otherwise it says unavailable. No public Grafana or telemetry search.

## Proposed: private Career Intelligence Dashboard

This is independent of public Observatory and Inspector functionality and is **off by default**. Before opt-in, store only the essential consent choice; no optional cookies or analytics collection. Offer **Accept**, **Decline**, and **Preferences**, and a footer control to withdraw later. Withdrawal stops collection and processing for that consent, clears optional cookies, and supports a deletion workflow for eligible stored records and pending notifications. Complete retention, legal, and provider-log reviews before enabling any collection.

- **Analytics:** Session analytics after opt-in is distinct from a separately optional pseudonymous returning-browser cookie. Collect only disclosed, allowlisted page/project activity, time, and click categories (resume, repo, demo); a click is not a download. If approved, coarse region/device and campaign/referrer categories may be collected, not individual referring links. Anonymous aggregate reports are distinct from pseudonymous records; do not infer a person or count unique people from a browser token. No raw IP collection or storage in the analytics application, fingerprinting, re-identification, or joins to logs or traces.
- **Introductions:** Accept self-reported contact details, role, and message through `POST /api/v1/introductions`, separately from consent-gated `POST /api/v1/events`. Never identify someone via cookies. A distinct opt-in may attach only the current consented visit to an introduction, never previous visits.
- **Access and delivery:** Put consented events, introductions, and a transactional outbox in a separate private Supabase schema. Use owner-only Supabase Auth and RLS, including private Realtime subscriptions; recent activity is not proof anyone is online. An outbox worker uses idempotent retries and deduplication, checks withdrawal/deletion before sending, and delivers daily digests and introduction alerts with minimal data to authorized recipients or scope-limited agents only. Confirm Dots/Career Agent webhook versus polling or MCP; Resend is optional and unapproved. No automatic outreach.

### Activity feed and notification contract

The private feed shows recent consented activity with UTC timestamps and an explicit last-update time. Use campaign categories such as `linkedin`, `github`, `resume`, or `career-fair`, never contact-specific tracking links. Keep this feed separate from the public engineering log.

| Event | Meaning and delivery |
| --- | --- |
| `visitor.session_started` | First consented activity in a session. Optional arrival alert to the owner, off by default. |
| `visitor.returned` | Recognized browser with separate return permission, not a verified person. |
| `project.viewed`, `resume.clicked`, `inspector.opened` | Consented engagement for the private feed and daily totals. Opening the Inspector never implies analytics consent. |
| `visitor.introduced` | Voluntary submission. Notify the owner without copying contact details into the notification. |
| `daily.summary_ready` | Aggregate digest for the owner or an explicitly authorized integration. |

Persist the event and any notification intent in one transaction. Use a stable delivery ID per destination for retry deduplication. Start with the private dashboard; the integration contract must define authorized fields, revocation, and delivery retries before connecting an agent. Keep portfolio use fully available after declining analytics.

## Phases and acceptance

1. **Static site.** Source and site are public. Preserve six validated entries, four case-study routes, and 404s for archive/unknown slugs. Verify navigation without JavaScript, evidence links, desktop/mobile layouts, keyboard use, diagrams, resume, and public links. Review the exact file set and get approval before each deployment; verify the resulting public URL separately.
2. **Milestones and feed (released source).** The offline CLI adds Portfolio as the seventh Observatory entry, linking to the [repository](https://github.com/DeanDiCarlo/portfolio) with no featured row, archive row, or case-study route. GitHub source publication and verified deployment are separate milestones. Check scoring rules, deterministic snapshots, frozen/unknown state, keyboard evidence, and filtering without live services.
3. **Read API, persistence, and static-first integration (merged).** The [five ordered steps](docs/phase-3.md) delivered a byte-preserving core refactor, local read API and OpenAPI contract, middleware, local PostgreSQL history, and optional history UI. The initial deployment keeps Go private and database-free. Further production changes and provider use require separate approval.
4. **Private observability.** Verify sanitized cross-service delivery and failure isolation first. Then verify private dashboards and alerts against known synthetic operations. Gather baselines before setting SLOs.
5. **Public monitoring.** Approve targets and schedule the worker. Test deduplication, target versus monitor failure, missed slots, freshness, coverage, latency, and incidents.
6. **Recorded Inspector.** Link a case-study demo to its recorded request. Verify the service map, waterfall spans, safe logs, and return to reading position. Test tab accessibility and provenance labels, and review fixtures for safe fields. No live execution required.
7. **Live Inspector.** Link the opted-in demo request to the same inspection and return flow. Test caller isolation, allowlisting, rate limits, handle expiration, telemetry projection, and the explicitly labeled recorded fallback on timeout or failure. Navigation and reading remain usable if the live path fails.
8. **Private consent analytics and notifications.** Complete review before enabling. Test no tracking before opt-in, withdrawal and deletion, introductions without analytics and separate visit-attachment consent, Auth/RLS and private Realtime, and outbox retry, deduplication, and suppression after withdrawal.
9. **Platform case study.** Publish only reviewed evidence for the verified API, fallback, monitoring, Inspector, and privacy controls. Explain costs and tradeoffs without inventing measurements or adoption.
