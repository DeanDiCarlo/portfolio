# ADR 002: Instrument the history request, not the reader

**Proposed 2026-12-19 | Provider and synthetic preview scope accepted 2026-12-23**

Phase 4D targets Grafana Cloud Free with a $0 spending limit. Only controlled synthetic history requests in a protected Vercel preview are in scope. Keep production export, visitor telemetry and paid upgrades off. This records the provider decision. Hosted delivery remains unverified.

## Context

[ADR 001](001-production-hosting.md) keeps Go private and reading static. The dynamic history adapter can return the same safe response when Go reports no database and when the network fails. HTTP status alone cannot explain that difference. Sparse requests also make it easy for a function to stop with a batch still in memory.

The read-only project audit found Next.js 16.5.2 under Vercel Services, with `vercel traces config ls` reporting tracing disabled and no rules. [Vercel defaults](https://vercel.com/docs/tracing/configure-tracing) can enable 100% sampling and inject `@vercel/otel` without changing the lockfile on eligible builds. The audit did not establish injection or a Services exemption. Recheck before adding a Node SDK: [dependency declarations can change fetch instrumentation](https://vercel.com/docs/tracing/instrumentation). Verify one client span per actual attempt.

## Implementation plan

Start with explicit Go SDK instrumentation at the existing terminal request decision. Then connect the Next.js adapter through W3C Trace Context. Keep continuous Vercel tracing off. Use [local doubles first](../observability.md), then test direct OTLP over HTTPS with Grafana Cloud Free (Tempo, Mimir and Loki). Keep vendor credentials and queries outside application logic. Do not change routing or introduce a browser SDK.

Resolve toolchain compatibility separately. [OTel Go 1.46](https://github.com/open-telemetry/opentelemetry-go/releases/tag/v1.46.0) was the last release supporting this project's Go 1.25. The [1.48 SDK](https://proxy.golang.org/go.opentelemetry.io/otel/sdk/@v/v1.48.0.mod) requires Go 1.26 or newer. Prefer a maintained toolchain over starting on an older SDK. Verify CI, embedding and a protected [Go runtime](https://vercel.com/docs/functions/runtimes/go) build before changing production.

## Phase 4D sequence

1. Test disabled defaults, trace privacy and fallback locally. Keep exporters out of the default application path.
2. Verify runtime compatibility and preview isolation. Require both an isolated synthetic caller and a protected deployment. A preview environment flag alone cannot establish who sent a request.
3. Review the exact deployment revision and verify account limits, retention, access and credential scope before connecting the exporter. Stop if the run could incur charges.
4. Compare successful and failed synthetic history reads with the same HTTP status. Reconcile traces, sanitized logs and metric counts. Measure overhead and delivery loss against the [acceptance criteria](../observability.md#acceptance) before changing the Observatory score.

## Alternatives and consequences

- Native tracing helps diagnose routing but does not explain application fallback decisions. Hobby includes one million span units per team per month and three days of retention. Exhaustion pauses team tracing until manually resumed after reset. [Drains](https://vercel.com/docs/drains) require a paid plan.
- Broad automatic instrumentation costs less code but risks raw URLs, inherited public context and duplicate spans. Explicit boundaries require maintaining a small field contract.
- [Grafana recommends a Collector for production](https://grafana.com/docs/grafana-cloud/send-data/otlp/send-data-otlp/). Direct export avoids another host but leaves each runtime responsible for filtering and bounded delivery. A remote buffer cannot recover a batch that never left a suspended function.

## Revisit when

Reconsider a Collector for demonstrated aggregation, buffering after receipt, routing or filtering needs. Reopen hosting and delivery guarantees if isolated requests consistently disappear. Reassess the provider before accepting new processing terms, regions, retention or spend. OTLP keeps transport replaceable, not dashboards and queries.
