# Production readiness and launch checklist

**Not deployed.** [ADR 001](decisions/001-production-hosting.md) selects Vercel Services for local verification. Hobby is the first candidate for a separate hosting approval. Neither merging source nor passing a local build approves a provider, spend, a domain, a preview or a launch. Keep Portfolio at 48% until an approved public URL has been verified.

## Verify locally

Use Node 24 from the repository root. Use a clean environment with `SITE_ORIGIN`, `VERCEL_ENV`, `OBSERVATORY_API_PORT`, `OBSERVATORY_HISTORY_URL` and `OBSERVATORY_API_URL` unset. See [browser prerequisites](../README.md#production-checks) for Linux dependencies.

```sh
npm ci
npx playwright install chromium --only-shell
npm run lint
npx tsc --noEmit
node --test tests/*.test.mjs
SITE_ORIGIN=https://portfolio.example npm run build
SITE_ORIGIN=https://portfolio.example npm run test:browser
npm run build
python3 scripts/check-svg.py
npm run test:browser
git diff --check
```

The reserved example origin exercises [CI](../.github/workflows/ci.yml) metadata only. Browser tests navigate to loopback. Never deploy the fixture build. Rebuild when changing modes. Keep the same settings at build and start.

| Mode | Expected result |
| --- | --- |
| No origin, or a non-production `VERCEL_ENV` | No canonical or social URLs, no sitemap entries or sitemap announcement, `noindex, nofollow` headers. Crawling is allowed so robots can read those directives. |
| Approved production origin | A lowercase HTTPS origin without credentials, port, path, query or fragment. A trailing slash is optional. Invalid active values fail the build. Canonical and Open Graph URLs identify each page. Seven URLs appear in the sitemap. |
| All modes | The resume and API carry `X-Robots-Tag: noindex, nofollow`. Missing routes return 404, not a redirect. The history UI stays off with `OBSERVATORY_API_PORT` unset. |

Set `SITE_ORIGIN` in production only after approval. Do not derive it from a request, branch alias or generated deployment hostname. An unset `VERCEL_ENV` does not disable an explicit origin. Confirm preview isolation before any upload. Indexing directives are not authentication. Anyone with the PDF URL can read it.

The [headers](../next.config.ts) limit framing, base URLs, object embedding, form submission, referrer detail and unused device permissions. The PDF omits the object restriction for native viewers. This is not a script allowlist. Verify effective headers after any provider overrides. The [social card](../public/notebook.png) is a 1200 x 630 PNG using local fonts and the existing [Observatory illustration](../public/observatory-mark.svg). Check the image crop, per-page title and description, and [browser icon](../app/icon.svg) on the approved host.

## Verify local Vercel Services

Use Node 24 and Go 1.25 at the repository root. Leave both manual history variables and `SITE_ORIGIN` unset to keep history controls off and the site noindex. Do not set `OBSERVATORY_API_URL` yourself; Services supplies it. The beta Go build needs access to the repository root for the sibling `generated/` module.

```sh
VERCEL_TELEMETRY_DISABLED=1 NEXT_TELEMETRY_DISABLED=1 npx --yes vercel@latest dev --local --listen 127.0.0.1:3319
```

Stop if the CLI requires login or linking. On loopback, expect 200 for `/observatory` with no history controls, 200 with `status: "unavailable"` for `/api/observatory/finsight/history`, and 404 for `/api/v1/health`. Confirm the adapter call appears in the Go request log; the fallback alone does not prove the binding works. The 404 checks gateway routing only. Confirm the Go child listens on 127.0.0.1 at its assigned port using its startup log and the local socket table. Stop the local server when done. This does not verify hosted routing, authorize a deploy, or enable a hosted database.

## Local baseline

2026-12-19, snapshot-only production build, Chromium headless shell 160 on loopback, no throttling, device scale 1. Three fresh browser contexts per page and viewport, JavaScript on, no scrolling. Observe largest contentful paint (LCP) through one second after load and font readiness. Report the median LCP candidate in milliseconds and median encoded navigation body size in bytes. The latter excludes subresources. These are local comparisons, not field measurements, service targets or proof of hosting performance.

| Page | 390 x 844 LCP | 1440 x 900 LCP | HTML bytes |
| --- | ---: | ---: | ---: |
| Home | 108 | 132 | 155804 |
| About | 40 | 72 | 4774 |
| Observatory | 76 | 92 | 15223 |
| FinSight | 56 | 60 | 6386 |
| RedBrick | 48 | 68 | 6118 |
| TEACh | 48 | 60 | 6343 |
| Schneider Electric | 52 | 60 | 6239 |
| Missing page | 72 | 68 | 3005 |

The largest observed sum of layout shifts without recent input in that window was 0.029 (rounded). This is not a full-session CLS measurement. The 404 uses an external SVG because the framework includes recovery markup on normal pages. Home retains its inline wave. Repeat checks over a real network after approval.

## Owner gates before publication

- [ ] Confirm the exact source revision, public routes, contact choices and outbound links. Verify LinkedIn in a regular browser. Recheck the PDF itself, including visible contact details, embedded links, project claims and employer disclosures. Approve or replace it before any hosted preview.
- [ ] Confirm photo permissions and illustration provenance. Review the study versus mock scoring, staging versus client acceptance, synthetic demo versus real integrations, and proposed versus delivered capstone work. Keep archived claims within reviewed evidence.
- [ ] Follow the [provider checks](hosting.md#privacy-and-operations) before connecting Git. Confirm Hobby eligibility and quotas, opt out of model training before import, review logs and protect previews. Keep analytics and optional collection off. Verify that pushes cannot publish unapproved changes.
- [ ] Confirm domain control, canonical hostname, DNS backup, TLS, rollback owner and first-launch withdrawal plan. Approve the exact deployment separately. Follow the [launch and rollback procedure](hosting.md#launch-gates).
- [ ] On the approved URL, verify the seven pages, PDF, evidence links, 404s, image and metadata responses, disabled history and absence of unwanted requests or cookies. Test keyboard focus, screen-reader navigation, zoom, physical mobile devices and desktop browsers. Record the revision, date and results without visitor data. Stop and roll back on a failed gate.
