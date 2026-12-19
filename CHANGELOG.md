# Changelog

## Unreleased

- Close Phase 4B after verifying the public hostname, discovery metadata and private Go binding. Portfolio advances from 48% to 55% without changing scope or weights.
- Use deandicarlo.vercel.app for the public portfolio and keep only GitHub, LinkedIn and email in the homepage contact row.
- Deploy the portfolio on Vercel with a private Go service, verify the Node.js 24 promotion and exclude local environment files from CLI uploads.
- Allow the approved production hostname for canonical links, social cards and the seven-page sitemap. Keep previews, the resume and API responses noindex.
- Clarify the Future Secure AI proof of concept and Schneider Electric proposal. Document Muto's first-month signups, the decision to move on and Halocline's second-place pitch.
- Add opt-in canonical URLs, a sitemap and social previews, browser policy headers, an illustrated 404 page and production browser checks. This does not deploy the site.
- Connect illustrated Home entries to case-study evidence, add article indexes and decision notes, and move project scope after the narrative.
- Group Observatory records by scope state, show weighted milestone evidence, and organize the engineering log by month. The visual refinement milestone moves Portfolio from 40% to 48%.

## 1.2.0

[Compare changes](https://github.com/DeanDiCarlo/portfolio/compare/v1.1.0...f761879). This is a source milestone, not a deployment.

- Add a Home portrait and an About timeline and photo journal. Move the original wireframe wave to the end of Home.
- Extract the shared Go Observatory snapshot logic without changing the CLI or generated data.
- Add a local, read-only Observatory REST API and its OpenAPI contract. It serves the tracked snapshot without a database or changes to the static site.
- Add API request IDs, sanitized logs, deadlines, panic recovery, a local rate limit, conditional caching for public reads, and graceful shutdown.
- Add optional local PostgreSQL project history with an offline, idempotent importer and a read-only API fallback.
- Return a distinct `503 request_canceled` when possible and keep safe route templates in interrupted and rate-limited request logs.
- Add opt-in, same-origin import history to the Observatory while keeping the tracked snapshot authoritative.
- Check authored SVGs and the built inline home wave in CI.
- Add reviewed milestone estimates for all seven Observatory entries, with frozen unfinished scope for Halocline and Muto. Validate milestone weights with Zod and document the Phase 3 closeout.

## 1.1.0 - 2026-12-17

[GitHub source release](https://github.com/DeanDiCarlo/portfolio/releases/tag/v1.1.0).

- Add a static Project Observatory with milestone evidence, a filterable engineering log, and scope summaries on case studies. The portfolio tracks its own release milestones there without adding a case-study route.
- Generate and verify a reproducible public snapshot with an offline Go CLI. Only the reviewed FinSight study has a completion score.
- Link to the archived Halocline site from Home and the Observatory.

## 1.0.0 - 2026-12-17

- Published the [static portfolio source baseline](https://github.com/DeanDiCarlo/portfolio/releases/tag/v1.0.0): Home, About, four case studies with original diagrams, two archive summaries, and the general resume PDF.
- Established the editorial layout and review workflow. Source publication did not deploy the site.
