# Hosting assessment and launch checks

**Research date: 2026-12-19.** The [portfolio](https://deandicarlo.vercel.app) runs on Vercel Hobby with only Next.js on Node.js 24 publicly routed and Go 1.25 private. See [ADR 001](decisions/001-production-hosting.md) and [production verification](launch.md#production-verification). The comparisons below use published terms and repository behavior, not measurements from provider accounts. No paid services or upgrades are approved.

## What needs to run

| Boundary | Evidence in this repository | Hosting implication |
| --- | --- | --- |
| Build | [Package scripts](../package.json), [CI](../.github/workflows/ci.yml), [loader](../lib/projects.ts) | Use the repository root, Node 24, `npm ci` and `npm run build`. Include trusted local MDX, local assets and the tracked [snapshot](../generated/observatory.json). CI uses Go 1.25 to check regeneration. The site build does not run Go or need database access. |
| Reading | [Project routes](../app/projects/%5Bslug%5D/page.tsx), [About](../app/about/page.tsx), [Next config](../next.config.ts) | Serve Home, About, Observatory and four pre-rendered studies. Preserve the PDF, SVGs and `next/image`. A [static export](https://nextjs.org/docs/app/guides/static-exports) would require a different image strategy and removal or relocation of the dynamic handler. |
| History | [Observatory](../app/observatory/page.tsx), [route](../app/api/observatory/%5Bslug%5D/history/route.ts), [validation](../lib/project-history.ts) | Leave `OBSERVATORY_API_PORT` and `OBSERVATORY_HISTORY_URL` unset. The static UI omits controls. A direct adapter call can use the service-provided `OBSERVATORY_API_URL` at runtime and consume compute. It returns `no-store`, 200 with unavailable history for a known slug without a database, and 404 for an unknown slug. |

```text
Reviewed revision -> Next build -> articles, assets and snapshot -> reader
Direct same-origin history request -> Next adapter -> private Go API -> unavailable without a database
```

## Runtime choices

Prices are USD per month before tax. Check the linked terms again before approval. Included usage is not a guarantee of capacity or availability.

| Candidate | Published constraints | Fit |
| --- | --- | --- |
| Vercel Next.js | Select [Node 24.x](https://vercel.com/docs/functions/runtimes/node-js/node-js-versions) explicitly. [Hobby](https://vercel.com/docs/plans/hobby) includes 100 GB fast transfer, 10 GB origin transfer, 1M CDN requests, 1M invocations, 4 CPU-hours, 360 GB-hours memory and 5,000 image transformations. [Fluid functions](https://vercel.com/docs/functions/limitations) on Hobby have 2 GB RAM and a 300 s maximum. | Selected for the initial deployment. Pre-rendered pages avoid waiting on a Go cold start. Functions and uncached images can still add latency. A Hobby limit can pause service. [Pro](https://vercel.com/docs/plans/pro-plan) starts at $20 with one deploying seat and $20 usage credit, then metered charges. |
| Render Node or Go | [Web service](https://render.com/docs/deploy-nextjs-app), not a static site. [Paid compute](https://render.com/pricing) starts at $7 for 512 MB and 0.5 CPU per service. [Free](https://render.com/docs/free) has 750 workspace hours, sleeps after 15 idle minutes and can take about a minute to resume. | Paid Node fallback via `npm start` or a later dedicated Go process. Validate memory under image processing before relying on the smallest tier. Free wake time exceeds the history deadline and is unsuitable for the launch path. |
| Railway Go service | [Pricing](https://docs.railway.com/pricing): Hobby $5 minimum credited toward usage, $10/GB-month RAM, $20/vCPU-month CPU, $0.05/GB egress. | Alternative always-on process. Resource consumption determines the bill. Avoid sleeping instances for interactive reads. |
| Vercel Go | The [beta Go runtime](https://vercel.com/docs/functions/runtimes/go) uses a module at the service root and a listener using `PORT`. | The service root is `go/`; the build needs repository-root access to resolve the sibling `generated/` module. Verify build access and private binding behavior on the approved host. |

### Cost examples, not traffic forecasts

- **Reading only:** $0 on eligible Hobby within quotas, $20 base on paid Pro, or $7 base for one small Render Node instance if sufficient. This assumes no hosted database. Include any Go usage when checking plan quotas.
- **Later split:** Pro plus a $7 Render Go instance and $6 Render Postgres compute starts at $33 before storage and overages. [Render pricing](https://render.com/pricing) lists $0.30/GB for database storage and 5 GB included bandwidth on the Hobby workspace, then $0.15/GB.
- **Metered alternative:** A hypothetical Railway Go service averaging 0.25 GB RAM and 0.05 vCPU with 2 GB egress costs `max(5, 2.50 + 1.00 + 0.10) = $5` without a volume. This excludes the frontend and database.

Domain registration, optional add-ons, backups and future telemetry are outside these examples. Before any purchase, confirm workspace eligibility, region, quotas and a monthly ceiling with the owner. Check pause behavior and spend controls. An alert alone is not a hard cap.

## Private Go and optional history

### Go and same-origin reads

The [API process](../go/cmd/api/main.go) listens on loopback by default, using the runtime's `PORT` or 8080. It validates the embedded [snapshot](../generated/observatory.json) at startup. Rebuild Go and Next.js after regenerating it. For Services, keep the project at the repository root and make `generated/` accessible outside `go/` during the Go build. The API readiness route checks the process, not database health. A process-local rate limit is not a fleet-wide limit.

Only Next.js receives public routes. The adapter at `/api/observatory/{slug}/history` uses the server-only `OBSERVATORY_API_URL` binding; do not set it manually. Loopback port configuration is for the standalone local workflow only. Do not accept a destination from the browser. The adapter rejects redirects, validates known slugs and response shape, and keeps the response uncached. Do not expose database credentials, enable broad CORS or forward visitor cookies. Use the [unlinked loopback check](launch.md#verify-local-vercel-services) when changing the service boundary.

Keep the [current budgets](../go/internal/api/handler.go): 750 ms for the history read inside the 2 s Go handler and 2.5 s for the adapter fetch. They are nested, not additive. Test cold and warm paths in the intended regions. Unavailable, late or malformed history must not replace the snapshot. Verify successful empty history separately. See the [local fallback checks](phase-3.md).

### PostgreSQL

| Option | Constraints and trade-off |
| --- | --- |
| [Render Postgres](https://render.com/pricing) | $6 compute tier: 256 MB RAM and 100 connections. Consider alongside Render Go for regional proximity. Confirm backup retention and recovery before storing history. |
| [Neon](https://neon.com/docs/introduction/plans) | Free includes 100 CU-hours, 1 GB storage and 5 GB public transfer per project, with suspension after five idle minutes. At 0.25 CU, 400 active hours use the compute allowance. Resume time can consume the read budget. |
| [Supabase](https://supabase.com/pricing) | Free includes 500 MB database space and 5 GB egress, with pausing after a week of inactivity and no automatic backups. Pro starts at $25. [Connection modes](https://supabase.com/docs/guides/database/connecting-to-postgres) differ: verify IPv6 for direct connections or use a compatible session pooler. Transaction mode does not support prepared statements. |

The [pgx pool](../go/internal/history/history.go) opens lazily with zero minimum, four maximum and a one-second connection timeout. The shorter read deadline still applies. Two replicas rolling over to two replacements can use `4 x 4 = 16` reader connections. Add separate allowances for imports, migrations, administration and provider reserves. Check the actual server limit, not just pooler client capacity. Test driver statement caching before changing pooling modes.

Require verified TLS, separate reader and importer roles, versioned migrations, idempotent imports from reviewed revisions and a tested restore procedure. Do not reuse [local credentials or role setup](postgres.md) in production. Keep `OBSERVATORY_HISTORY_URL` out of Next.js.

## Privacy and operations

- **Before import:** Confirm the [Hobby terms](https://vercel.com/legal/terms) permit the intended personal or non-commercial use. Vercel documents [model training defaults](https://vercel.com/changelog/updates-to-terms-of-service-march-2026) of opt-in on Hobby and trial Pro, opt-out on paid Pro. Verify Team Data Preferences are opted out before sharing code, then confirm project settings. Stop if the owner cannot accept the terms.
- **Logs are not analytics:** [Vercel limits](https://vercel.com/docs/limits) list indefinite build logs per deployment and runtime retention of one hour on Hobby and one day on Pro. [Runtime logs](https://vercel.com/docs/logs/runtime) can match IP and user agent. [Render](https://render.com/docs/logging) lists seven days on Hobby and HTTP request logs on Pro and above. These windows do not prove deletion of all provider data. Review fields, access, residency, retention and disclosures before traffic. Keep build output free of secrets.
- **No optional tracking:** Leave [Web Analytics](https://vercel.com/docs/analytics/quickstart), Speed Insights, drains and visitor scripts off. Check [Observability Plus defaults](https://vercel.com/docs/observability/observability-plus) on Pro. Inspect actual network requests and cookies before approval. Do not put raw logs in public evidence.
- **Future telemetry:** A long-running Go process can use [OTLP over HTTPS](https://opentelemetry.io/docs/languages/go/exporters/) if egress is permitted. Verify regional endpoints, bounded queues, shutdown flush and non-blocking exporter failure with local doubles first. Short-lived functions can end before a batch flushes. No exporter, collector, dashboard or live event is authorized here.

## Launch gates

Use these gates for each release. Record the revision, date, approved URL, expected and actual results, and rollback owner. Keep operational identifiers and logs private. See [production verification](launch.md#production-verification) for initial deployment results.

1. **Before connecting Git:** Approve the provider, plan, budget, data settings and exact public files, including a fresh PDF and rights review. [Git integration](https://vercel.com/docs/git) can publish on push. Require manual promotion of a reviewed green revision. Protect previews, isolate environment settings and check anonymous access. [Standard Protection](https://vercel.com/docs/deployment-protection) excludes production domains. Do not assume a generated URL is private.
2. **Before each promotion:** Use the [repeatable promotion checklist](launch.md#repeatable-promotion). Verify the CLI dry-run file set before an approved upload. Check that the staged revision and runtime match the release and that anonymous access is denied. Keep automatic promotion off.
3. **Before DNS:** Confirm domain control and choose the canonical hostname. Save previous DNS values and TTLs privately. Preserve mail and verification records. Use the provider's [recommended apex A and subdomain CNAME](https://vercel.com/docs/domains/set-up-custom-domain), not copied IPs. Check CAA, propagation and [certificate issuance and renewal](https://vercel.com/docs/domains/working-with-ssl). Verify both hostnames and a single canonical HTTPS destination preserving paths and queries.
4. **At the approved URL:** Verify 200s for `/`, `/about`, `/observatory`, `/projects/{finsight,redbrick,teach,schneider-electric}` and `/dean-dicarlo-general.pdf` with PDF content type. Expect 404s for Halocline, Muto, Portfolio, unknown detail slugs and `/api/v1/health` on the public host. Check images, evidence fragments, keyboard use, narrow layouts and JavaScript-off reading. Confirm no history calls on load, a safe `unavailable` response on direct adapter calls, and an internal Go request in restricted logs. Confirm static reading does not depend on Go and there is no unintended tracking.
5. **On failure:** Stop promotion for exposed private content, unexpected collection, broken TLS or failed route checks. Restrict access if necessary. [Instant Rollback](https://vercel.com/docs/instant-rollback) on Hobby targets only the previous production deployment and restores old build settings, not external state. For a first launch with no previous deployment, withdraw public access and restore prior DNS if changed. Allow for cached DNS. Recheck all domains, generated URLs, settings and smoke tests before resuming.

[Portfolio](../content/portfolio.json) stays at 48% until the [remaining acceptance checks](launch.md#remaining-acceptance) pass. The initial public URL verification does not complete the hosting milestone by itself.
