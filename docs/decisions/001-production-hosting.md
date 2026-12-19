# ADR 001: Host the notebook before the optional services

**Proposed | 2026-12-19 | Owner: Dean DiCarlo**

## Context

A reader following a link to a study needs the article, its evidence and the reviewed snapshot. They do not need an import history database. The [hosting assessment](../hosting.md) compares the runtime, cost and privacy implications of keeping that distinction in production.

## Proposed decision

Launch the existing Next.js app on a managed Next.js host, with Vercel as the first candidate. Use Hobby only if the owner confirms eligibility, verifies data-sharing settings before import and accepts the quotas. Otherwise compare paid Pro with a paid Render Node service before authorizing any spend. Do not create an account, link Git, publish a preview or change DNS on the strength of this record.

Keep import history off at build and runtime. Ship the reviewed snapshot with each revision. Keep Go and PostgreSQL local until a separately approved use case justifies operating them. If history becomes public, retain the browser's same-origin route and evaluate an authenticated connection from Next.js to a separately deployed Go service. Do not put database access in the frontend.

## Alternatives

| Option | Benefit | Why not first |
| --- | --- | --- |
| Pure static files | Portable, no request compute | Requires changing the dynamic route and default image handling. |
| Deploy Next.js, Go and Postgres together now | Demonstrates the complete history path | Adds service identity, data operations and failure modes for a feature readers do not need. |
| Self-managed host for Node and Go | Control over process placement, networking and telemetry | Patching, TLS, backups and recovery become the owner's responsibility. One host also concentrates failures. |

## Consequences

The site still depends on the hosting platform, DNS and asset delivery. A dynamic endpoint still exists even with history disabled. The snapshot changes only on a new build. A future split deployment needs a reviewed adapter change, revision coordination and separate operational budgets. Keeping the standard Node build provides an exit path if managed hosting terms change.

## Revisit when

Reopen this decision if the plan terms, data practices or spend are unacceptable, if a preview cannot preserve required routes, or before enabling a remote API, persistent history or telemetry. Record the accepted provider, plan, budget, approval date and validation evidence in a follow-up. Acceptance of this design alone does not verify a deployment or earn milestone credit.
