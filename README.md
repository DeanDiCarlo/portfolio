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

`Decision` is available in MDX without an import. `links` is optional and accepts HTTPS URLs. Omit `diagram` if there is no illustration; otherwise, put a reviewed SVG at `public/projects/<slug>.svg` and use `diagram` as its case-study caption. Explain the figure’s essential information in text.

## Review workflow

Branch from current `main` for each change and use Conventional Commits, such as `docs: clarify the portfolio roadmap`. With authorization, push the branch and open a pull request against `main` using the [PR template](.github/pull_request_template.md). Review inline. Reply to each finding with the fix and verification evidence before resolving the thread.

Wait for green CI and explicit owner approval before merging. Squash merge is recommended. This is the project’s review process, not a claim that GitHub settings enforce it.

## Checkpoint

**Published source:** The [public GitHub repository](https://github.com/DeanDiCarlo/portfolio) contains Home, About, four static case studies with diagrams, two home-only archive summaries, and the general resume PDF. The site uses ordinary navigation and does not call a backend. It is not deployed to Vercel.

**Next:** Review the preview and public file set, including the PDF’s contact details and project claims, and get explicit approval before deployment. See the [system design and roadmap](SYSTEM_DESIGN.md) and the proposed [Observatory design](docs/observatory.md). Command, Ask, and any model-assisted discovery are deferred stretch goals in the [interaction design](INTERACTION_DESIGN.md).
