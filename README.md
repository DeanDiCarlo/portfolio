# Dean DiCarlo | Engineering notebook

A portfolio for hiring teams evaluating AI engineering and deployment work. The case studies show what I built, how I checked it, what the evidence supports, and what is still unfinished.

| Project | Stage | Presentation |
| --- | --- | --- |
| FinSight | Completed Study | Point-in-time SEC filing research and a negative finding |
| RedBrick | In Staging | Leasing site replacement, WordPress continuity, and migration checks |
| TEACh | Local MVP | Offline student-support demo with synthetic records and citations |
| Schneider Electric | Discovery | Capstone proposal and open evaluation questions |
| Halocline | Archived | Short summary of a coastal saltwater intrusion explorer |
| Muto | Discontinued | Short summary of built course-to-lab functionality |

Future Secure AI belongs in Experience, not in the case-study index. See [system design and roadmap](SYSTEM_DESIGN.md) and [contributor instructions](AGENTS.md).

## Local setup

Use Node.js 24 and npm.

```sh
npm ci
npm run dev
```

For content or runtime changes, run `npm run lint`, `npx tsc --noEmit`, and `npm run build`. After a successful build, `npm start -- -H 127.0.0.1 -p 3000` serves the production preview at `http://127.0.0.1:3000`.

The site reads the tracked [Observatory snapshot](generated/observatory.json); `npm run dev` and `npm run build` do not need Go. To update Observatory data, put Go 1.25 on `PATH`, run `go -C go test ./...` and `npm run observatory`, and include the regenerated snapshot with its source changes. CI regenerates it and rejects stale bytes.

## Authoring

Add one trusted local MDX file per project. Follow the [loader schema](lib/projects.ts). Use a unique lowercase slug with hyphens where needed, a positive integer `order`, and a nonempty stack. Non-archive entries need dates, role, collaborators, and a body. Bodyless `Archived` and `Discontinued` entries appear in the archive without case-study routes.

Example `content/projects/finsight.mdx` (an authoring sample, not a full write-up):

```mdx
---
slug: finsight
title: FinSight
stage: Completed Study
order: 1
summary: The LLM reading added no measurable lift over filing word statistics.
stack: [Python, SEC filings]
dates: December 2026
role: Researcher and co-author
collaborators: Nicholas Stanis
diagram: The filing availability cutoff precedes retrieval and ranking.
links:
  - label: Study report
    url: https://github.com/DeanDiCarlo/backdating-prediction-ai-project/blob/a5c8e0b/docs/report/final-report.tex
---

## Decisions

<Decision number="01" title="Set a point-in-time cutoff">

Use only filings available by the decision date.

</Decision>
```

`Decision` is available in MDX without an import. `links` is optional and accepts reviewed HTTPS URLs, including archive sites approved for public traffic. Omit `diagram` if there is no illustration; otherwise, put a reviewed SVG at `public/projects/<slug>.svg` and use `diagram` as its case-study caption. Explain the figure’s essential information in text.

Observatory fields live in the six MDX frontmatters and in [the portfolio entry](content/portfolio.json). Mark `progress.reviewed` only after scope and weights are accepted. Unreviewed scopes omit all weights. Each complete milestone needs public evidence. Increment the scope version when the scope or weights change, give a `reason`, and retain the old snapshot in Git. Quote activity dates as `YYYY-MM-DD` in YAML and state why each note matters.

## Review workflow

Branch from current `main` for each change and use Conventional Commits, such as `docs: clarify the portfolio roadmap`. With authorization, push the branch and open a pull request against `main` using the [PR template](.github/pull_request_template.md). Review inline. Reply to each finding with the fix and verification evidence before resolving the thread.

Wait for green CI and explicit owner approval before merging. Squash merge is recommended. This is the project’s review process, not a claim that GitHub settings enforce it.

### SVG check

Run `npm run build && python3 scripts/check-svg.py` from the repository root, or just the Python check if the production build is current. Next.js already renders the wave as inline SVG in the static home page during the build. After the build, CI checks that wave in place and validates the authored SVGs under `app/` and `public/` without modifying either. This is a structural check, not a visual comparison.

## Releases

Use SemVer and record changes in the [changelog](CHANGELOG.md). Create annotated `vMAJOR.MINOR.PATCH` tags and GitHub releases only from reviewed, merged `main` after owner approval. A repository release is distinct from a project’s Observatory scope version and does not prove that a site deployment was verified.

## Checkpoint

**Published source:** The [public GitHub repository](https://github.com/DeanDiCarlo/portfolio) contains Home, About, four static case studies with diagrams, two home-only archive summaries, and the general resume PDF. The default site uses ordinary navigation and does not call a backend. It has not been publicly deployed.

**Latest source release ([v1.1.0](https://github.com/DeanDiCarlo/portfolio/releases/tag/v1.1.0), 2026-12-17 UTC):** Phase 2 added the static `/observatory`, seven scope entries, and a filterable engineering log. At that release, only FinSight had a reviewed score. The [unreleased closeout](CHANGELOG.md#unreleased) targets `v1.2.0` with estimates for all seven entries, including frozen estimates for archived and discontinued work. Command, Ask, and model-assisted discovery remain deferred in the [interaction design](INTERACTION_DESIGN.md).

**Phase 3:** All five steps are merged: shared Go logic, the local read API, middleware, optional [PostgreSQL history](docs/postgres.md), and [Observatory history fallback](docs/observatory.md#optional-import-history). PR #9 (`c9de3aa`) closed the sequence after PR #10 (`bab05bb`) refined cancellation and logging. [Main CI passed](https://github.com/DeanDiCarlo/portfolio/actions/runs/50125035868). The default stays snapshot-only; the optional preview reads history over loopback. See the [REST walkthrough](docs/rest-api.md), [Phase 3 handoff](docs/phase-3.md), and [system roadmap](SYSTEM_DESIGN.md). There is no public API deployment or live monitoring. Next: visual refinement and hosting evaluation. Public deployment and a new source release require separate approval.
