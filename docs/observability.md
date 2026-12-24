# Private observability

Implementation plan for [ADR 002](decisions/002-observability-architecture.md), not a deployment record. The [Project Observatory](observatory.md) scores reviewed evidence offline. Neither snapshot generation nor ordinary reading should initialize an exporter or call history.

## Local trace foundation

Run `go -C go test -race ./internal/telemetry ./cmd/api` with a C compiler. The API command's handler wiring requires explicit preview opt-in, a valid upstream token and a caller-supplied exporter factory. The executable loads these options only for the [opted-in preview branch](phase-4d-verification.md#first-hosted-trace). Synthetic tests inject an in-memory exporter and a separate fixture reader. Both handlers share one rate limit. Requests that pass the synthetic gate can use the trusted trace parent. Startup failure falls back to ordinary history, and trace shutdown follows HTTP drain with a two-second budget.

No endpoint, credentials or network receiver are needed for these tests. With an exporter, ambient `OTEL_RESOURCE_ATTRIBUTES` or `OTEL_SERVICE_NAME` disables initialization with a fixed error because the SDK merges environment resources. The handler builder cleans up any factory-created exporter that tracer initialization rejects.

The Go provider samples new roots and follows the sampling decision of a trusted parent. Its nonblocking queue holds 256 spans, with batches of up to 64 for the general provider and two for the synthetic preview, a 200 ms batch timer, a 1 s export timeout and a 2 s shutdown wait. These are local test settings, not delivery guarantees or production budgets. Exporters must honor cancellation. Hosted delivery remains unverified.

## Local Go HTTP instrumentation

`api.Options.Signals` defaults to nil. The preview handler pairs a tracer with a no-op meter. The default API startup initializes no exporter or SDK provider. Instrumented Go requests start new roots by default. The synthetic handler trusts remote parentage after authentication, as exercised locally with injected test exporters. The existing middleware records one `http.server.request.duration` histogram observation in seconds and ends the server span after resolving the final response. Unsupported methods use `_OTHER`; unmatched routes omit `http.route`. A recovered panic gets the bounded telemetry outcome `panic` while the log retains `server_error`.

For a known project, `portfolio.history.results` counts outcomes, including `not_configured` and `configuration_invalid`. Only an actual reader call creates a `history.read` child and a `portfolio.history.read.duration` measurement in seconds. A failed read can coexist with a successful HTTP fallback. Metric recording does not require a sampled span.

The existing terminal `slog` record includes private `trace_id` and `span_id` only for a recording, sampled server span. They identify the HTTP operation, not a history child. Disabled, no-op and unsampled requests keep the original fields. `X-Request-ID` stays independent. No log bridge is registered: forwarding the entire logger would include unreviewed startup diagnostics. Revisit a single allowlisted bridge when private log delivery is approved.

Run `go -C go test -race ./internal/api` and `go -C go test -run '^$' -bench '^BenchmarkHistoryRequest$' -benchmem ./internal/api`. The benchmark compares the no-database fallback with signals off and with local recording and aggregation. It excludes export and network I/O.

## Local trace evidence

With Node 24, Go 1.27.5 and `npm ci` complete, run `npm run test:tracing` from the repository root. The [Go test](../go/internal/api/loopback_test.go) starts a loopback HTTP listener and runs the [Node fixture](../tests/history-loopback.mjs) in a separate process. It calls the same [adapter](../lib/history-adapter.ts) as the Next.js route. CI runs this check without a database or exporter credentials.

**Observed locally with Node 24.21.0 and Go 1.27.5.** Two concurrent synthetic requests returned HTTP 200 but had different dependency outcomes. Sanitized output, omitting test-runner prefixes:

```text
HTTP 200 | adapter=available | Go history=available | Node server -> Node client -> Go server -> history.read
HTTP 200 | adapter=unavailable | Go history=reader_error | Node server -> Node client -> Go server -> history.read
Checked 3 HTTP measurements: 2 sampled Node client-to-Go server edges, 2 Go history children, and 1 unsampled request.
```

The test matched parent IDs in memory across two distinct traces. The failed read returned `history: null` without exposing its cause. A third request carried an unsampled parent and still contributed to the HTTP histogram. No visitor authorization, trace state or baggage crossed the boundary. This verifies local propagation, not a hosted Next.js invocation, Vercel header handling, OTLP delivery or latency.

## Propagation contract

The Node route creates a request-scoped tracer after synthetic authentication and transport validation. No global provider is registered. Propagation requires an exact trusted destination origin with redirects disabled. On an explicitly isolated Go listener, only a canonical GET matching the history template with one valid `traceparent` can continue a trace. A route match is not authentication. Keep this trust option off for ordinary requests, including on shared listeners.

The [Next.js route](../app/api/observatory/%5Bslug%5D/history/route.ts) uses an adapter that starts a fresh root when instrumented. Ignore visitor context, sampling decisions and baggage. Inject only a new [W3C traceparent](https://opentelemetry.io/docs/concepts/context-propagation/) for an actual trusted fetch. A [service binding](https://vercel.com/docs/services/bindings) grants network access, not caller authentication. Never return trace IDs. Preserve cancellation and deadlines: 2.5 s upstream, 2 s in the [Go lifecycle](../go/internal/api/middleware.go), 750 ms for an actual [history read](../go/internal/api/handler.go).

For a known slug keep the uncached HTTP 200 fallback with `status: unavailable` and `history: null`. Distinguish a valid unavailable result from no binding, non-success response, unreachable service, invalid content or schema, timeout and observed cancellation. The adapter cannot infer a database cause. Missing optional history is not an incident. An unknown project still returns 404 without a fetch.

## Signals and privacy

Allow only reviewed service name, environment and application version; fixed operations, normalized templates such as `/api/v1/projects/{slug}/history`, bounded methods, final status, bounded outcomes, timestamps and durations. Private span and log correlation may include trace and span IDs. Deny everything else by default.

- Apply the policy before export, including SDK resources, scope, span names, events, descriptions, exemplars, log bodies and exporter errors. No raw paths, slugs, URLs, queries, headers, bodies, credentials, environment contents, addresses, user agents, referrers, personal or session data, SQL, connection details, provider IDs or arbitrary exceptions. Never label metrics with IDs or user input. Use a fixed unmatched classification, not the path.
- Preserve local `slog` without export. Correlate reviewed terminal records only. Evaluate one sanitized bridge, never forward all startup logs or duplicate a log stream. Operational telemetry is not consent for analytics or public inspection.
- Use [HTTP duration histograms](https://opentelemetry.io/docs/specs/semconv/http/http-metrics/) in seconds (`http.server.request.duration`, `http.client.request.duration`). Derive volume, errors and rate limiting from counts and bounded classifications. Count history results separately from actual read durations. Omit unsafe attributes even where that limits semantic convention compliance.
- Sample all controlled synthetic traces. Decide production head sampling from measured traffic and quota, not visitor input. Go follows the trusted parent. Metrics must not depend on sampled traces. Test [temporality and resets](https://opentelemetry.io/docs/specs/otel/metrics/data-model/) against [Mimir label mapping](https://grafana.com/docs/grafana-cloud/send-data/otlp/otlp-format-considerations/). Concurrent cumulative writers can collide. Do not assume delta support or add instance IDs without review. Reconcile counts and measure bucket and series growth before trusting graphs.

## Local OTLP evidence

Run `npm run test:otlp` after `npm ci` with Go 1.27.5 and Node 24. This CI check runs the [Node exporter](../tests/otlp-loopback.mjs) and [Go exporter](../go/internal/api/otlp_test.go) against a temporary loopback receiver. These two trace fixtures send OTLP/HTTP protobuf traces. The Go metric and structured-log experiments below also run under this command. Only synthetic tests construct the transports. No account, database or external endpoint is needed.

Observed on Node 24.21.0 and Go 1.27.5, omitting runner prefixes:

```text
HTTP 200 fallback | reads=1 | decoded spans=4 | verified parent edges=3 | receiver rejected=false
HTTP 200 fallback | reads=1 | decoded spans=4 | verified parent edges=3 | receiver rejected=true
```

The reader failed deliberately. Both responses returned unavailable history with `no-store`. The receiver decoded the same four roles and checked their resource, scope, attributes and parent chain before accepting the first run and rejecting the second with HTTP 400. Decoded does not mean accepted. Neither run repeated the history read. The Node fixture checks the rejection callback and handles an expected shutdown rejection. The Go provider filters exporter errors before the SDK can report receiver text or URLs.

The [Go transport tests](../go/internal/api/otlp_failure_test.go) used one synthetic span per export. The receiver failed the first attempt only. Each fresh recovery span arrived once.

| First receiver response | Attempts for original span | Result |
|---|---:|---|
| 400 | 1 | Rejected |
| 429 or 503 | 2 | Retry succeeded |
| 200 with one span rejected | 1 | Partial success reported as an error, no retry |
| 307 | 1 | Redirect refused |

A separate 100 ms deadline canceled a stalled request and the next export succeeded. Export to a closed listener failed. These checks exercise the configured Go retry policy, not Node retries or provider behavior.

The [Go queue test](../go/internal/telemetry/trace_test.go) blocked an in-memory exporter after one idle span arrived, then ended 300 more spans before releasing it. The 256-slot queue drained at shutdown in batches of at most 64. Observed: `ended=301 | exported=257 | missing=44`. This deliberate overload demonstrates bounded loss, not a network delivery rate. Local shutdown does not establish serverless delivery, persistence or production latency.

### Node preview trace transport

The [Node exporter factory](../lib/preview-otlp-exporter.node.ts) accepts an enabled result from the preview transport parser. It projects at most one sampled history server span and one related client span into OTLP/HTTP protobuf. The projection uses a fixed service and scope, GET operation names and route template, bounded outcomes and HTTP status codes, timing, and private correlation IDs. It drops batches outside the reviewed shape and discards unreviewed SDK metadata before encoding.

Each attempt posts to the pinned HTTPS trace endpoint with a dedicated agent and a 225 ms deadline inside the history runtime's 250 ms post-response budget. Shutdown cancels pending I/O. Redirects, proxies and retries are disabled. Non-success responses, collector warnings, rejected spans, malformed or oversized replies, and connection failures produce a fixed failure result. The response body is capped at 4 KiB.

Run `node --test tests/preview-otlp-exporter.test.mjs` to exercise the factory with synthetic credentials and a loopback socket in place of the TLS connection. The test decodes the batch, checks destination and parentage, and exercises failure, redaction and shutdown. The Next.js route schedules export after responding to eligible requests. TLS handshakes and hosted delivery require separate verification.

## Local metric evidence

Run `npm run test:otlp` with the prerequisites above. The [test writer](../go/internal/api/otlp_metrics_test.go) uses the official Go OTLP/HTTP metric exporter, manual collection and a loopback protobuf receiver. Tracing, exemplars and retries are off. The [reconciliation tests](../go/internal/api/metric_reconciliation_test.go) exercise the actual history handler. They check the exact resource, scope, label sets, units, monotonic integer counter, histogram boundaries, bucket totals and collection intervals.

### Two collection windows

The first window had two available reads and one error. The second had one of each. All five requests returned uncached HTTP 200; errors retained the unavailable fallback. Observed locally with Go 1.27.5 and OpenTelemetry Go 1.48.0:

| Temporality | Receiver | HTTP counts decoded | Requests represented by accepted points |
|---|---|---|---:|
| Cumulative | Accept both | 3, 5 | 5/5 |
| Cumulative | Reject first with 400 | 3, 5 | 5/5 |
| Delta | Accept both | 3, 2 | 5/5 |
| Delta | Reject first with 400 | 3, 2 | 2/5 |

The receiver decoded each batch before responding. For one continuous writer the latest cumulative count includes earlier requests. Adding both snapshots would incorrectly report eight. Even when the second snapshot includes all five, it cannot restore the missing interval's timing. Delta counts are additive across contiguous accepted windows; collection advanced even when delivery failed.

### Series and writers

Thirty-two query values on the same route produced three OTLP streams. Adding a reader error on another project produced five, not a new HTTP route. Each explicit histogram has 14 finite bounds and 15 buckets including `+Inf`. A classic Prometheus projection with one series per bucket plus sum and count would grow from `2 * 17 + 1 = 35` to `3 * 17 + 2 = 53` series. This is a projection, not a Grafana series count. It excludes resource metadata, optional extra series and native histograms.

Two independent cumulative providers with identical resources and labels produced overlapping intervals for all five stream identities. Replacing the provider created a new start time and the HTTP count went from three to two. These tests compare decoded streams from separate receivers, not stored backend samples. Do not join writers as one counter or interpret a reset as negative traffic.

[Grafana Cloud's OTLP mapping](https://grafana.com/docs/grafana-cloud/send-data/otlp/otlp-format-considerations/) maps `service.name` to `job` without a namespace and `service.instance.id` to `instance`. The fixture sends only the fixed service name. Before hosted rollout, verify [single-writer semantics](https://opentelemetry.io/docs/specs/otel/metrics/data-model/#single-writer), reset handling, supported temporality and actual series growth. Neither adding instance identifiers nor assuming hosted delta conversion is approved by this test.

## Local structured-log evidence

Run `go -C go test -tags=integration -count=1 -v -run '^TestOTLPStructuredLogs$' ./internal/api` with Go 1.27.5, or use `npm run test:otlp`. The [fixture](../go/internal/api/otlp_logs_test.go) captures the existing Go terminal JSON log from a synthetic GET to the history route. A deliberately failing reader exercises the uncached fallback. After the handler returns, the fixture projects the terminal record into OTLP/HTTP protobuf and posts it once to `/v1/logs` on loopback.

| Mode | API result | Terminal records decoded by receiver | Server span correlation |
|---|---|---:|---|
| Export off | HTTP 200, history unavailable | 0 | Absent |
| Sampled, receiver accepts | HTTP 200, history unavailable | 1 | Exact trace and server span IDs |
| Sampled, receiver returns 400 | HTTP 200, history unavailable | 1 | Exact trace and server span IDs |
| Unsampled, receiver accepts | HTTP 200, history unavailable | 1 | Absent |

Each request called the reader once and produced one local terminal record. The receiver checked the fixed service, scope and message, timestamp, severity, method, route template, HTTP status, duration and outcome. The payload omitted startup diagnostics, the generated request ID, the project slug, request canaries and supplied trace context. The sampled log pointed to the HTTP server span. The history child recorded the reader error separately. The 400 row counts a decoded, rejected record.

The fixture uses an explicit post-response send with a bounded HTTP client. Live batching, saturation, retry, shutdown and backend ingestion remain unverified for logs.

## Local performance evidence

[Reproduce the Go history comparison](telemetry-performance.md) with `npm run test:performance`. It separates individual request latency from shutdown time and reconciles expected, attempted, accepted and rejected spans. This opt-in stress test is not a hosted capacity or loss estimate.

## Failure and delivery

Explicitly initialize server providers only when enabled. Invalid configuration disables export with a fixed diagnostic, never a secret or raw error. Use [OTLP/HTTP protobuf](https://opentelemetry.io/docs/specs/otlp/) over HTTPS, bounded nonblocking queues, batch sizes, export deadlines, retries and shutdown flushes. Drop under pressure. Count failures and drops where observable without recursive logging. Never await remote delivery on the response path.

Test a bounded Next.js [after callback](https://vercel.com/docs/functions/functions-api-reference/vercel-functions-package) within the function duration. It does not retry. [Vercel shutdown guidance](https://vercel.com/docs/functions/functions-api-reference) does not promise Go the Node shutdown hook. Local graceful shutdown is not hosted proof. Batches may be lost before export.

## Verification and rollout

- **Local:** Use synthetic fixtures, in-memory exporters and a loopback OTLP receiver. Compare responses with export off, enabled, misconfigured, stalled, unavailable and saturated. Check GET, HEAD, 304, unknown route and project, unsupported method, rate limit, panic, cancellation, deadline, late completion, shutdown and all history outcomes. Assert one terminal observation, correct parentage, no forged context and no sensitive canaries in decoded payloads. Run Go tests with `-race` for concurrency.
- **Baseline:** Compare equivalent disabled, enabled and failing runs. Use Go benchmarks with allocation reporting. Record median and tail latency, startup, memory, binary size, delivery, drops and series counts. Separate local measurements from hosted ones.
- **Hosted, approval required:** Start in protected preview with isolated credentials and synthetic requests. Reconcile expected, exported and received signals for a single request without follow-up, sparse traffic, concurrency, cold and warm runs, idle suspension, shutdown where observable, outage and recovery. Record gaps, duplicates and uncertainty. Verify no duplicate fetch spans and no public data leaks. Do not infer reliable delivery from one waterfall.
- **Rollout:** Obtain separate production approval. Recheck tracing configuration, deployment protection and the [promotion checklist](launch.md#repeatable-promotion). If privacy, latency or availability regresses, disable export via approved configuration and redeploy or request rollback to the known-good revision. Recheck unchanged responses and stopped ingestion. Revoke unused credentials.

## Cost and access

Target $0 additional spend. [Published Grafana Free limits](https://grafana.com/pricing/) as of 2026-12-19: 10,000 active metric series, 50 GB each for logs and traces per month, 14 days of retention. These are not verified account entitlements. Measure ingestion bytes, series churn and function overhead. Recheck plan limits before activation. No automatic paid upgrade.

Approve [region](https://grafana.com/docs/grafana-cloud/platform/security-and-account-management/account-management/regional-availability/), retention and [processing terms](https://grafana.com/legal/list-of-subprocessors/) first. Changing region requires a new stack. Restrict reads to the owner. Use stack-scoped write-only credentials for required signals, separate from management access. No anonymous sharing, public backend URLs or raw telemetry in evidence.

## Acceptance

- The [local dashboard and alert preview](private-dashboards.md) exercises query behavior and one alert lifecycle using synthetic samples.
- **Instrumentation, 55% to 62%:** Require local behavior, privacy and failure checks plus approved hosted cross-service evidence, correlated sanitized logs, reconciled metrics, measured overhead and documented delivery loss accepted by the owner. Publish only reviewed synthetic findings. Local tests alone do not count.
- **Private dashboards and alerts, 62% to 68%:** Verify private access, platform volume and latency, dependency outcomes and trace correlation, ingestion freshness, sampling, drops where measurable and quota usage. Version sanitized dashboards and alert definitions. Test firing, recovery and no-data behavior with synthetic scenarios. Idle API traffic says nothing about site uptime. No SLOs without baselines or external notifications without approval.
