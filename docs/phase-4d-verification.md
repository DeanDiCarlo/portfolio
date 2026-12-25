# Phase 4D protected preview verification

This runbook describes expected evidence for an owner-approved synthetic test on a protected Vercel Hobby preview. The planned test sends approved signals from the Next.js history adapter and private Go API directly to Grafana Cloud Free over OTLP/HTTP protobuf and HTTPS. Hosted results are pending. See [ADR 002](decisions/002-observability-architecture.md) and the [private observability guide](observability.md).

## Preview trace configuration

Phase 4D.5a defines a server-only configuration contract. Local tests supply a lookup function with synthetic values. The parsers do not activate either runtime.

| Input | Required value |
| --- | --- |
| `VERCEL_ENV` | Exactly `preview` |
| `PORTFOLIO_PREVIEW_TRACES` | Exactly `enabled` |
| `PORTFOLIO_OTLP_ENDPOINT` | Exact HTTPS base URL for the reviewed Grafana Cloud US West gateway, ending in `/otlp` |
| `PORTFOLIO_OTLP_INSTANCE_ID` | 1 to 20 decimal digits with no leading zero |
| `PORTFOLIO_OTLP_TOKEN` | Stack-scoped token with only `traces:write`, 1 to 4096 printable ASCII characters excluding spaces |

Check both activation flags before looking up credentials. Ignore ambient OTLP destinations and headers. Only construct Basic authorization for the pinned trace destination ending in `/otlp/v1/traces`. Never log the header, token or instance ID. Keep the Grafana token separate from both synthetic request credentials. A valid transport configuration alone cannot authorize a request.

The existing transport variables cover all preview branches. Other preview builds can access them. Prefer branch-specific secrets and restrict activation to the reviewed branch. A staged production build still fails the preview check. Verify the token's scope and expiry privately, record a revocation plan, and budget against Free allowances even during a trial.

## First hosted trace

Keep the switch unset during review. Require the exact Git branch `feat/protected-trace-preview` in `VERCEL_GIT_COMMIT_REF` in both services. Scope the switch and new synthetic settings to that preview branch. Generate separate random 32-byte credentials encoded as lowercase hexadecimal for `PORTFOLIO_SYNTHETIC_CALLER_TOKEN` and `PORTFOLIO_SYNTHETIC_UPSTREAM_TOKEN`. Set `PORTFOLIO_SYNTHETIC_TRUSTED_ORIGIN` from the independently verified private Go service origin. Never derive trust from incoming request headers.

After preflight and revision approval, allow one authenticated synthetic GET of the Portfolio history endpoint with no retries. Expect an empty available history from the fixture and four connected spans (Node server, Node client, Go server and history read). Check private Tempo results within five minutes. Record missing spans without repeating the request. Remove the switch and retire the enabled deployment after the window. A successful trace alone cannot close the metrics or logs milestones.

## Preflight

1. Confirm owner approval for the exact deployment revision. Document the test window, signal set, fixture cases, traffic and retry ceilings, and rollback revision. Confirm Vercel Hobby and Grafana Cloud Free can complete the run at **$0 additional spend**. Check current account limits, remaining allowances, retention, region and processing terms. Include function usage, ingestion bytes, active series and series churn in the budget. Start only if the maximum planned usage leaves headroom within both free allowances and no trial, paid feature, overage or automatic upgrade is required.
2. Verify effective preview protection with an unauthenticated request before enabling export. Keep Go reachable only through the private binding. Verify an explicit server-side synthetic gate defaults to off and rejects ordinary reads, unmarked calls and requests carrying only forged context. Keep continuous Vercel tracing off and check for injected or duplicate instrumentation. Verify the protected Go build and embedded snapshot with the candidate runtime.
3. Keep Grafana reads owner-only, with no anonymous sharing. Scope write-only credentials to the test stack and approved signals. Keep them in server-only preview configuration. Review decoded local payloads against the [export allowlist](observability.md#signals-and-privacy), including resources, span events, metric labels and exemplars, and log bodies. Use synthetic canaries and verify they are absent along with raw slugs, URLs, headers, visitor context and credentials.
4. Run the established loopback checks with Node 24, Go 1.27.5 and installed npm dependencies. Use `npm run test:tracing` and `npm run test:otlp`. Establish disabled and failing baselines before sending hosted signals. Confirm bounded queues, deadlines and retries, and that remote delivery does not hold the response open. Use only the fixture paths and fault controls verified on the candidate revision. Mark unavailable scenarios as unverified.

## Diagnosing missing Go spans

For an approved run, compare the sampled Go request log with the private exporter worker’s fixed stage messages. An `attempt` precedes HTTP dispatch. The transport reports `connected` when it obtains a connection and `request_written` when the local write finishes without error. Buffered bytes may still be pending. Neither event confirms receipt. A subsequent `acknowledged` means the receiver returned a successful OTLP response. Confirm ingestion separately in Tempo. A transport, HTTP, read or incomplete result narrows the failure stage. Missing messages alone cannot prove function suspension. Never send a second request to force a flush.

## Synthetic test matrix

| Case | Expected evidence |
| --- | --- |
| Export off, unauthorized request and ordinary reading | Access protection rejects unauthorized preview access. Static reading works without calling history or initializing an exporter. Off and unmarked requests produce no exports. Unknown project returns 404 without fetching Go. Check the public site remains snapshot-only. |
| Single eligible history call after idle, with no follow-up | Within the approved observation window, check Tempo for a fresh Node server root, one Node client span per actual trusted fetch and a Go server child. Check for a `history.read` child only when a fixture reader runs. Reconcile the request against the approved signal counts without sending a second call to flush a batch. |
| Successful synthetic read | Verify HTTP 200 with the expected fixture history and one reader span. Compare with a reader failure below to confirm that telemetry distinguishes the two outcomes despite identical HTTP status. |
| No database, synthetic reader error and adapter failure | For known projects, verify HTTP 200, `no-store`, unavailable status and null history. Distinguish Go outcomes from adapter failure. No database means no read child. A fixture reader error records one actual read. No binding means no fetch. Compare with export off. |
| Forged context and payload canaries | A gated synthetic call starts a fresh trace and sends only the new `traceparent` across the trusted binding. Verify forbidden fields are absent across enabled signals and authorized reads reveal only approved synthetic data. |
| Sparse, concurrent, cold and warm runs, with idle suspension or shutdown where observable | Reconcile expected, attempted and received signals by case. Record missing, duplicate and late signals, then compare response latency and function usage with the disabled baseline. Treat unobservable lifecycle events and unmeasurable loss as evidence gaps. |
| Metrics and terminal logs, when enabled | In Mimir reconcile HTTP observations, history outcomes and actual read histogram counts. Verify temporality, resets, concurrent writer behavior and actual series growth. In Loki expect one allowlisted Go terminal record per eligible request and exact server span correlation when sampled. Keep metric observations independent of trace sampling. |
| Bad configuration, rejection, stall or outage, then recovery | Use approved controlled faults within the same budget. Expect safe diagnostics, bounded work and the same application response without repeated history reads. Check the next synthetic case after recovery and record loss or duplication. Use local doubles for faults the protected preview cannot safely reproduce. |

Keep the evidence private. Record the revision, UTC window, fixture counts, responses, signal counts, delivery gaps, latency comparison and quota usage. Record provider acceptance separately from an export attempt and from queryable ingestion. Share only owner-reviewed sanitized findings. Apply the [instrumentation acceptance criteria](observability.md#acceptance) before updating milestone status.

## Stop and rollback

Stop synthetic traffic for any access or data leak, unexpected export, duplicate instrumentation, breached latency or delivery criteria, loss of quota visibility, or risk of spend. Disable export with the approved preview configuration and retire the enabled preview or restore the known-good revision. Revoke the test credentials and keep access restricted. Verify ingestion stops after the bounded delivery window, preview access still requires authorization, and static pages and the history fallback match the baseline. Record the trigger, rollback revision, recovery evidence and unresolved gaps. Require separate owner approval for production.
