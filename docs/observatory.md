# Project Observatory: design and data

![An Art Deco observatory above layered Pacific swells, with a small orange star](../public/observatory-mark.svg)

This original vector combines a Griffith-inspired observatory with Pacific swells that nod to my connection to Huntington Beach. The symmetrical building suggests instruments, measurement, and careful observation; the water makes the reference personal. The paper, ink, and burnt orange match the portfolio. It illustrates the Observatory introduction, not global navigation.

As a former HB Oiler and Miami RedHawk, I could nod to both in a future education detail: HB Oiler burnt orange as the existing accent, or a restrained Miami RedHawk red in that detail, not competing page accents. Use no official marks.

Phase 2 adds Portfolio as the seventh Observatory entry. It links to the [public GitHub repository](https://github.com/DeanDiCarlo/portfolio), not a new case-study route or a featured home project. GitHub source publication and verified public deployment are separate milestones. Only FinSight has a reviewed score; archive scopes are frozen and unscored.

The feature was included in the [v1.1.0 source release](https://github.com/DeanDiCarlo/portfolio/releases/tag/v1.1.0) on 2026-12-17 UTC; the site has not been deployed. The page reads a [tracked snapshot](../generated/observatory.json) generated from curated notes and scope evidence with `npm run observatory` (Go 1.25 on `PATH`). By default there is no runtime service dependency, and there is no live monitoring. See [system design](../SYSTEM_DESIGN.md) for rules and acceptance criteria. Archive site links are optional and stay in reviewed MDX, outside the snapshot.

No photos or third-party assets were used for this concept. For future photos, use my own images or get permission or a compatible license for public web use. Keep the source, creator, license or permission, and required credit with each asset before publication.

## Optional import history

PR #8 (`9abdebf`) merged the [local PostgreSQL history](postgres.md) backend. The Observatory integration is verified locally and pending review. It is off by default, makes no network request at build or page load, and never replaces the snapshot. With no JavaScript the snapshot remains readable.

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

Open **Import history** on an Observatory project row. It loads the project's recent imports over the same origin, without external services. An empty list means the database had no imports for that project; an unavailable result means it could not be read or validated. Each row shows its UTC import time, not commit time, plus the short source revision. The latest import may differ from the snapshot above, and equal values do not prove both came from the same commit. Older valid imports remain visible, and scope version describes project scope, not the API version.
