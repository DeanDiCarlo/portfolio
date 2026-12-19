# Production readiness and launch checklist

## Production verification

On 2026-12-19, the [initial production address](https://portfolio-pink-seven-28.vercel.app) served [revision e65b870](https://github.com/DeanDiCarlo/portfolio/commit/e65b870721cab2f94a671bfa04ba8aa19278e675) after [main CI](https://github.com/DeanDiCarlo/portfolio/actions/runs/50523592532) passed. The first deployment used Node.js 26. We staged the same source on Node.js 24 with Go 1.25, verified that anonymous requests to the staged URL required sign-in, then manually promoted it. The production hostname resolved to the promoted build. Vercel listed the previous build as a rollback candidate. We did not execute a rollback.

The [public portfolio](https://deandicarlo.vercel.app) now uses a shorter production address for the same revision. All seven pages and the PDF returned 200 there. An unknown project and the private Go health route returned 404. HTTP redirected to HTTPS with the path and query intact. The original address redirects to the approved hostname with HTTP 308, preserving paths and queries. The lab results below used the original address.

- All 11 Chromium regression tests passed against the public URL. Seven pages returned 200. Archive and unknown routes returned 404. Evidence links worked without JavaScript. The PDF matched the reviewed bytes and opened in Chromium's viewer. HTTP redirected to HTTPS with the path and query intact.
- The public `/api/v1/health` returned 404. A direct same-origin history request returned 200 with `no-store`, `unavailable` and null history. A matching request on the promoted Go service confirmed the binding, not just the fallback. Page loads made no history requests.
- Home and Observatory passed narrow keyboard and overflow checks in Chromium, Firefox and WebKit. Milestone disclosure and combined log filters worked in all three. Chromium showed no horizontal overflow at 320, 390, 640, 768, 1024 or 1440 CSS pixels. No third-party requests, cookies or browser storage writes were observed in the sampled fresh contexts. This does not rule out provider operational logs.

### Hosted lab results

We repeated the local baseline protocol below on the public Node.js 24 deployment: 48 fresh Chromium 160 contexts, eight routes including the 404, three runs per viewport. These are synthetic observations, not real-user data or an origin cold-start benchmark.

| Page | 390 x 844 median LCP (ms) | 1440 x 900 median LCP (ms) | Encoded HTML bytes |
| --- | ---: | ---: | ---: |
| Home | 224 | 236 | 80805 |
| About | 200 | 252 | 5101 |
| Observatory | 216 | 244 | 14106 |
| FinSight | 172 | 176 | 6778 |
| RedBrick | 184 | 176 | 6551 |
| TEACh | 180 | 240 | 6763 |
| Schneider Electric | 204 | 196 | 6651 |
| Missing page | 176 | 188 | 3178 |

Median TTFB ranged from 59 to 66 ms. Two warm Home reloads took 16 and 22 ms to first byte. Navigation used Brotli with HIT or PRERENDER cache responses. Home loaded 157027 encoded bytes of JavaScript, 99460 of fonts and 65381 of images. The largest early layout-shift sum was 0.084 on mobile RedBrick, compared with 0.029 locally. This is not full-session CLS.

### Phase 4B closeout

On 2026-12-19, [revision fee145b](https://github.com/DeanDiCarlo/portfolio/commit/fee145ba1219fdb53c4069f13391cab8a52e341c) passed [main CI](https://github.com/DeanDiCarlo/portfolio/actions/runs/50542634031) and was manually promoted to [deandicarlo.vercel.app](https://deandicarlo.vercel.app). The lab measurements above describe the earlier build, not this revision.

- All 11 hosted Chromium tests passed. The seven canonical pages were indexable, with Open Graph and Twitter metadata. [robots.txt](https://deandicarlo.vercel.app/robots.txt) advertised the [seven-page sitemap](https://deandicarlo.vercel.app/sitemap.xml). The PDF, API and missing pages retained noindex. Indexability does not prove search engine inclusion.
- The old address redirected with HTTP 308 and preserved paths and queries. The hosted homepage and Observatory passed checks at 390 and 1440 CSS pixels. A matching internal history request confirmed the private Go binding. The public Go health path returned 404.
- The owner confirmed phone use. Phase 4B closes the hosting milestone, not the later accessibility milestone. Manual screen-reader navigation remains an explicit follow-up; keyboard testing is not a substitute.

Keep `SITE_ORIGIN=https://deandicarlo.vercel.app` in Production only and previews protected and noindex. The prior `e65b870` build was listed as a rollback candidate but was not restored. It was built without `SITE_ORIGIN` and would restore noindex. Use the existing artifact rather than rebuilding that revision with the new origin.

### Repeatable promotion

Use a clean checkout of the approved revision. A CLI dry run included ignored local environment files before the upload safeguard was added. No such files were uploaded. Check `vercel deploy --dry` against tracked files before any approved CLI upload; `.vercelignore` is defense in depth. Keep automatic promotion off. Verify the staged revision, runtime and authentication before approving promotion, then repeat the public checks. Follow the [rollback procedure](hosting.md#launch-gates) if a gate fails.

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

Check the approved origin on loopback in both production and preview modes. Do not submit anything for indexing from these checks.

```sh
SITE_ORIGIN=https://deandicarlo.vercel.app VERCEL_ENV=production npm run build
SITE_ORIGIN=https://deandicarlo.vercel.app VERCEL_ENV=production npm run test:browser
SITE_ORIGIN=https://deandicarlo.vercel.app VERCEL_ENV=preview npm run build
SITE_ORIGIN=https://deandicarlo.vercel.app VERCEL_ENV=preview npm run test:browser
```

| Mode | Expected result |
| --- | --- |
| No origin, or a non-production `VERCEL_ENV` | No canonical or social URLs, no sitemap entries or sitemap announcement, `noindex, nofollow` headers. Crawling is allowed so robots can read those directives. |
| Approved production origin | A lowercase HTTPS origin without credentials, port, path, query or fragment. A trailing slash is optional. Invalid active values fail the build. Canonical and Open Graph URLs identify each page. Seven URLs appear in the sitemap. |
| All modes | The resume and API carry `X-Robots-Tag: noindex, nofollow`. Missing routes return 404, not a redirect. The history UI stays off with `OBSERVATORY_API_PORT` unset. |

Set `SITE_ORIGIN` in production only after approval. Do not derive it from a request, branch alias or generated deployment hostname. An unset `VERCEL_ENV` does not disable an explicit origin. Confirm preview isolation before any upload. Indexing directives are not authentication. Anyone with the PDF URL can read it.

The [headers](../next.config.ts) limit framing, base URLs, object embedding, form submission, referrer detail and unused device permissions. The PDF omits the object restriction for native viewers. This is not a script allowlist. Verify effective headers after any provider overrides. The [social card](../public/notebook.png) is a 1200 x 630 PNG using local fonts and the existing [Observatory illustration](../public/observatory-mark.svg). Check the image crop, per-page title and description, and [browser icon](../app/icon.svg) on the approved host.

## Verify local Vercel Services

Use Node 24 and Go 1.27.5 at the repository root. Leave both manual history variables and `SITE_ORIGIN` unset to keep history controls off and the site noindex. Do not set `OBSERVATORY_API_URL` yourself; Services supplies it. The beta Go build needs access to the repository root for the sibling `generated/` module.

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

## Owner checklist for future releases

- [ ] Confirm the exact source revision, public routes, contact choices and outbound links. Verify LinkedIn in a regular browser. Recheck the PDF itself, including visible contact details, embedded links, project claims and employer disclosures. Approve or replace it before any hosted preview.
- [ ] Confirm photo permissions and illustration provenance. Review the study versus mock scoring, staging versus client acceptance, synthetic demo versus real integrations, and proposed versus delivered capstone work. Keep archived claims within reviewed evidence.
- [ ] Follow the [provider checks](hosting.md#privacy-and-operations) before connecting Git. Confirm Hobby eligibility and quotas, opt out of model training before import, review logs and protect previews. Keep analytics and optional collection off. Verify that pushes cannot publish unapproved changes.
- [ ] Confirm domain control, canonical hostname, DNS backup, TLS, rollback owner and first-launch withdrawal plan. Approve the exact deployment separately. Follow the [launch and rollback procedure](hosting.md#launch-gates).
- [ ] On the approved URL, verify the seven pages, PDF, evidence links, 404s, image and metadata responses, disabled history and absence of unwanted requests or cookies. Test keyboard focus, screen-reader navigation, zoom, physical mobile devices and desktop browsers. Record the revision, date and results without visitor data. Stop and roll back on a failed gate.
