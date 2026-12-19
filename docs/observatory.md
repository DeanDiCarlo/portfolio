# Project Observatory: design and data

![An Art Deco observatory above layered Pacific swells, with a small orange star](../public/observatory-mark.svg)

This original vector combines a Griffith-inspired observatory with Pacific swells that nod to my connection to Huntington Beach. The symmetrical building suggests instruments, measurement, and careful observation; the water makes the reference personal. The paper, ink, and burnt orange match the portfolio. It illustrates the Observatory introduction, not global navigation.

As a former HB Oiler and Miami RedHawk, I could nod to both in a future education detail: HB Oiler burnt orange as the existing accent, or a restrained Miami RedHawk red in that detail, not competing page accents. Use no official marks.

Phase 2 added Portfolio as the seventh Observatory entry. It links to the [public GitHub repository](https://github.com/DeanDiCarlo/portfolio) and its [source releases](https://github.com/DeanDiCarlo/portfolio/releases), not a new case-study route or a featured home project. GitHub source publication and verified public deployment are separate milestones.

The Observatory was included in [v1.1.0](https://github.com/DeanDiCarlo/portfolio/releases/tag/v1.1.0) on 2026-12-17 UTC, before [production verification](launch.md#production-verification). The page reads a [tracked snapshot](../generated/observatory.json) generated from curated notes and scope evidence with `npm run observatory` (Go 1.25 on `PATH`). Static reading does not depend on Go or a database, and there is no live monitoring. See [system design](../SYSTEM_DESIGN.md) for rules and acceptance criteria. Archive site links are optional and stay in reviewed MDX, outside the snapshot.

No photos or third-party assets were used for this concept. For future photos, use my own images or get permission or a compatible license for public web use. Keep the source, creator, license or permission, and required credit with each asset before publication.

## Reading the Observatory

The count ribbon summarizes the project index. The index groups open scopes, completed scopes, and frozen work while keeping the authored order within each group. Expand a row to see its scope version, supporting evidence, next milestone, and any blocker. The weighted strip uses the same weights as the milestone list; it is omitted if the scope is unscored. You can leave multiple rows open, and links in the engineering log jump back to the relevant project row.

The engineering log contains curated notes, not live activity. It groups notes by UTC month and keeps their snapshot order. Project and category filters work together with JavaScript enabled. Without JavaScript, all notes are shown and the inactive filters are hidden. The project disclosures and the methodology questions still work.

## Scope estimates

Only FinSight was scored in the v1.1.0 release. The Phase 3 closeout keeps its v1 estimate at 100% and moves the other six entries to v2. Each reviewed scope uses integer milestone weights totaling 100; only completed milestones with public evidence add to the estimate. RedBrick is at 90% with staging evidence, TEACh at 55% with a synthetic offline MVP, and Schneider Electric at 15% with a capstone proposal in discovery. None of these estimates implies acceptance, production deployment, uptime, or adoption.

Halocline is frozen at 65% based on its documented explorer and synthetic benchmarking, not field validation. Muto is frozen at 90% based on built functionality, not user claims. Their remaining 35% and 10% represent unfinished original scope, not current plans or a list of missing features. The visual refinement milestone adds 8 percentage points to the Phase 3 estimate of 40%. Portfolio is at 48% of the full engineering platform, which includes public deployment, observability, monitoring, inspection, and privacy controls beyond the local foundations. The hosting milestone remains in progress until the [remaining acceptance checks](launch.md#remaining-acceptance) pass.

## Optional import history

All five [Phase 3 steps](phase-3.md) are merged. PR #8 (`9abdebf`) added the [local PostgreSQL history](postgres.md) backend. After PR #10 (`bab05bb`) refined cancellation and logging, PR #9 (`c9de3aa`) completed the Observatory integration; [main CI passed](https://github.com/DeanDiCarlo/portfolio/actions/runs/50125035868). History is off by default, makes no network request at build or page load, and never replaces the snapshot. The optional preview uses loopback, and with no JavaScript the default snapshot remains readable.

For a local preview, run these commands with Go 1.25 on `PATH`:

```sh
sh scripts/postgres.sh up
sh scripts/postgres.sh import
sh scripts/postgres.sh api -addr 127.0.0.1:8081
```

In another terminal, enable the controls for Next dev:

```sh
OBSERVATORY_API_PORT=8081 npm run dev
```

Set `OBSERVATORY_API_PORT` to the same port at both build and start for a production preview:

```sh
OBSERVATORY_API_PORT=8081 npm run build
OBSERVATORY_API_PORT=8081 npm start -- -H 127.0.0.1 -p 3002
```

Use a decimal port that Node Fetch allows, such as `8081`. If the configured port is invalid or blocked by Fetch, the build warns and the Observatory shows the snapshot without import history controls.

Expand an Observatory project row, then open **Import history** to load its recent imports over the same origin, without external services. Opening only the project row does not request history. An empty list means the database had no imports for that project; an unavailable result means it could not be read or validated. Each row shows its UTC import time, not commit time or the date of a curated note, plus the short source revision. The latest import may differ from the snapshot above, and equal values do not prove both came from the same commit. Older valid imports remain visible, and scope version describes project scope, not the API version.
