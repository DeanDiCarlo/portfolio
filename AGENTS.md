# Contributor instructions

This is the canonical startup and handoff guide for Codex and other coding agents. Read [README.md](README.md), [SYSTEM_DESIGN.md](SYSTEM_DESIGN.md), [INTERACTION_DESIGN.md](INTERACTION_DESIGN.md), and the [Phase 3 handoff](docs/phase-3.md), then run `git status --short`. Preserve existing and concurrent work. Work only on the approved scope; a roadmap item is not authorization to implement or publish it.

## Source map

- `app/`: App Router pages, shared shell, metadata, and global styles.
- `lib/projects.ts`: strict frontmatter validation, unique slugs, and ordering. `content/projects/`: trusted local MDX and the source of truth for project facts.
- `components/`: project summaries, stage badges, decision blocks, and the hero illustration.
- `public/`: resume PDF and project illustrations. The GitHub repository and the Vercel site are public. Treat every file added to the repository as public. See [production verification](docs/launch.md#production-verification).

## Content, design, and disclosure

- Verify stages, collaborators, public links, and claims against approved evidence. Distinguish the FinSight study from mock repo scoring; RedBrick staging and migration checks from client acceptance or cutover; and TEACh’s synthetic offline demo from real records, integrations, or compliance. Keep Schneider in discovery until evidence supports a new stage. Separate Halocline synthetic benchmarks from field validation; keep Muto discontinued and distinguish about 30 first-month signups at the founders' university from measured retention or scope completion. Use only resume-safe Future Secure AI material. Describe the proof of concept as helping shape a broader initiative, not as its sole foundation.
- Keep private links, client files, unpublished assets, interview-only material, identifiers, and credentials out of the public source, rendered pages, and history. Check the PDF itself for contact details, links, and disclosures before publication.
- Compile only trusted, reviewed local MDX. Never accept remote or user-submitted MDX to evaluate. Prefer evidence and limitations over claims. Use plain language, no em dashes, and no placeholder demos.
- Keep the warm editorial design: paper, ink, one orange accent, serif headings, monospaced labels, and technical diagrams that explain something. Preserve legible stage text, heading order, contrast, focus, responsive layout, and reduced-motion behavior.

## Future observability and consent

- Use synthetic fixtures and reviewed, sanitized demo projections only. Never use live visitor data or private telemetry in fixtures, screenshots, or tests. Keep Grafana and owner analytics private; never expose raw telemetry, consent records, or cross-user data.
- Do not provision providers, enable tracking, or send live events without explicit approval. Before enabling consented features, verify decline, withdrawal, deletion, restricted reads, and safe failure/fallback against the system design.

## Review, checks, and handoff

- Start a branch from current `main` for each change. Use Conventional Commits. With authorization, push the branch and open a PR against `main` using the [PR template](.github/pull_request_template.md). Review inline and reply with the fix and evidence before resolving a thread. Wait for green CI and explicit owner approval before merging; squash is recommended. Do not assume GitHub settings enforce this process.
- When you open a PR, end the user-facing handoff with a clickable link to the PR using its number and title.
- Docs only: check local links, formatting, and file scope; no build needed.
- Content, schema, or UI: run `npm run lint`, `npx tsc --noEmit`, and `npm run build`. Preview affected routes at desktop and mobile widths; check links, PDF delivery, keyboard focus, overflow, and accessibility as relevant. Route changes must preserve four full case-study routes at launch, no empty archive pages, and 404s for unknown slugs.
- Go changes: with Go 1.27.5 on `PATH`, run `go -C go test ./...`, `npm run observatory`, and `git diff --exit-code -- generated/observatory.json` from the repo root. Use local doubles and check consent, projection boundaries, or exporter failure behavior when those contracts change.
- Handoff: report concrete evidence and gaps; update the README checkpoint when delivery status changes and the system design when architecture or contracts change. Do not automatically create a public repository, push, deploy, or publish. Get explicit approval for the exact public set first.
