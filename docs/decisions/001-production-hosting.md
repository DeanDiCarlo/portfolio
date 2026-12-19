# ADR 001: Route the notebook through Next.js and keep Go private

**Accepted for the initial deployment | 2026-12-19 | Owner: Dean DiCarlo**

## Context

A reader following a link to a study needs the article, its evidence and the reviewed snapshot. They do not need an import history database. The [hosting assessment](../hosting.md) compares the runtime, cost and privacy implications of keeping that distinction in production.

## Decision

Use [Vercel Services](../../vercel.json) on Hobby, with Next.js on Node.js 24 at the repository root and a private Go 1.25 service rooted at `go/`. Only Next.js receives public routes. Its dynamic history adapter can call the private Go API through `OBSERVATORY_API_URL` at request time. Static reading uses the tracked snapshot without an API call. Production has no database or history controls.

The beta Go runtime build needs access to the repository root: Go embeds the same tracked snapshot via a sibling local module in `generated/`. Rebuild both services to pick up a new snapshot. Validate local routing with `vercel dev --local`. $0 base hosting within Hobby quotas. No paid services or upgrades are approved. Reassess eligibility before commercial use.

## Alternatives

| Option | Benefit | Why not first |
| --- | --- | --- |
| Pure static files | Portable, no request compute | Requires changing the dynamic route and default image handling. |
| Next.js without private Go | Simplest hosting boundary | Does not exercise the private service binding; remains a fallback if beta Go is unsuitable. |
| Deploy Next.js, Go and Postgres together now | Demonstrates the complete history path | Adds service identity, data operations and failure modes for a feature readers do not need. |
| Self-managed host for Node and Go | Control over process placement, networking and telemetry | Patching, TLS, backups and recovery become the owner's responsibility. One host also concentrates failures. |

## Consequences

The site depends on the hosting platform, DNS and asset delivery. A direct history adapter call can incur compute even though history is unavailable without a database. No Go URL is publicly routed. Keeping the standard Node build provides an exit path if managed hosting terms change.

The Node.js 24 build was staged behind sign-in and manually promoted. The previous build was available as a rollback candidate, but no rollback was executed. Keep automatic promotion off and follow the [launch and rollback gates](../hosting.md#launch-gates) for future changes. [Production verification](../launch.md#production-verification) records the evidence and remaining acceptance checks.

## Revisit when

Reopen this decision if the plan terms, data practices or spend are unacceptable, if a preview cannot preserve required routes and private service boundaries, or before enabling public Go routes, persistent history or telemetry. Record any new provider, plan, budget and approval with validation evidence. The hosting milestone stays in progress until the remaining acceptance checks pass.
