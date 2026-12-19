# ADR 001: Route the notebook through Next.js and keep Go private

**Chosen for local verification; hosted approval pending | 2026-12-19 | Owner: Dean DiCarlo**

## Context

A reader following a link to a study needs the article, its evidence and the reviewed snapshot. They do not need an import history database. The [hosting assessment](../hosting.md) compares the runtime, cost and privacy implications of keeping that distinction in production.

## Decision

Configure [Vercel Services](../../vercel.json) with Next.js at the repository root and a private Go service rooted at `go/`. Only Next.js receives public routes. Its dynamic history adapter can call the private Go API through `OBSERVATORY_API_URL` at request time. Static reading uses the tracked snapshot without an API call. No hosted database or history controls at launch.

Use Go 1.25 and the beta Go runtime. The build must have access to the repository root: Go embeds the same tracked snapshot via a sibling local module in `generated/`. Rebuild both services to pick up a new snapshot. Validate local routing with `vercel dev --local` only. Hobby remains a candidate only if the owner confirms eligibility, verifies data sharing before import and accepts the quotas. Do not link an account or Git, publish a preview or change DNS on the strength of this record.

## Alternatives

| Option | Benefit | Why not first |
| --- | --- | --- |
| Pure static files | Portable, no request compute | Requires changing the dynamic route and default image handling. |
| Next.js without private Go | Simplest hosting boundary | Does not exercise the private service binding; remains a fallback if beta Go is unsuitable. |
| Deploy Next.js, Go and Postgres together now | Demonstrates the complete history path | Adds service identity, data operations and failure modes for a feature readers do not need. |
| Self-managed host for Node and Go | Control over process placement, networking and telemetry | Patching, TLS, backups and recovery become the owner's responsibility. One host also concentrates failures. |

## Consequences

The site would still depend on the hosting platform, DNS and asset delivery. A direct history adapter call can incur compute even though history is unavailable without a database. No Go URL is publicly routed. Verify that private routing, file inclusion and the port contract work on the approved host before promotion. Keeping the standard Node build provides an exit path if managed hosting terms change.

## Revisit when

Reopen this decision if the plan terms, data practices or spend are unacceptable, if a preview cannot preserve required routes and private service boundaries, or before enabling public Go routes, persistent history or telemetry. Record the accepted provider, plan, budget, approval date and validation evidence in a follow-up. Acceptance of this design alone does not verify a deployment or earn milestone credit.
