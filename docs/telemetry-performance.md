# Go history: request latency and trace delivery

All 102,400 measured calls returned the same uncached HTTP 200 fallback. In the eight-worker run the immediate receiver accepted every span it saw, but only 3,482 of 10,240 expected spans reached it. Receiver success alone cannot establish trace coverage.

## Reproduce

Run `npm run test:performance` from the repository root with Go 1.27.5 and npm. Use an idle machine, not a race build. The [request experiment](../go/internal/api/performance_test.go) and [startup check](../go/cmd/api/performance_test.go) run serially. They require no database, hosted endpoint or credentials. The startup check runs on Unix. This is a manual experiment, not a timing gate in CI.

This capture used Linux amd64, Intel Core i9-12900H and `GOMAXPROCS=4`. The workload uses the same no-reader history fallback as the [original benchmark](../go/internal/api/benchmark_test.go), but measures individual calls rather than averages over benchmark runs. Do not compare the two as a before-and-after release test.

## Request results

Each row pools five trials of 2,048 requests after a separate 128-request warm-up. Each mode ran once in each trial position. Workers issue requests without pacing. The test preloads the limiter with enough credits for every request, so this deliberately exceeds the normal rate limit. A shared Go handler receives in-process requests; only OTLP crosses loopback. There is no browser, Next.js hop or database in these timings.

| Workers | Mode | p50 us | p95 us | p99 us | Calls/s | Bytes/call | Allocs/call |
|---:|---|---:|---:|---:|---:|---:|---:|
| 1 | Disabled | 15.07 | 18.27 | 42.36 | 80,360 | 3,087 | 38.0 |
| 1 | Record | 20.08 | 37.60 | 78.58 | 48,448 | 5,842 | 64.1 |
| 1 | Accept | 8.57 | 33.62 | 142.43 | 65,446 | 10,803 | 122.1 |
| 1 | Delay | 20.28 | 35.32 | 97.60 | 49,702 | 7,166 | 76.2 |
| 1 | Reject | 8.49 | 34.98 | 147.38 | 65,256 | 10,807 | 122.5 |
| 8 | Disabled | 5.64 | 17.68 | 154.92 | 352,753 | 3,091 | 38.1 |
| 8 | Record | 9.11 | 46.57 | 533.44 | 199,158 | 5,847 | 64.1 |
| 8 | Accept | 10.16 | 66.12 | 845.45 | 155,207 | 7,822 | 84.5 |
| 8 | Delay | 10.16 | 68.72 | 893.51 | 162,983 | 7,000 | 74.1 |
| 8 | Reject | 9.78 | 65.64 | 986.46 | 161,140 | 7,469 | 79.9 |

Percentiles use the nearest rank of elapsed `ServeHTTP` times in microseconds. Calls/s divides total calls by total worker execution time, including recorder creation and response checks but excluding shutdown. Allocation deltas cover the whole Go process during requests and trace shutdown, including the receiver, protobuf decoder and test bookkeeping. They are neither resident memory nor application-only costs. Repeated SDK diagnostics and application logs go to a discard writer.

One worker had a lower median with immediate export than with tracing off, but worse p99 and throughput. This is not evidence of a speedup. Scheduling, garbage collection and receiver CPU contention affect this short local workload. Fewer deliveries also mean less serialization work.

## Delivery results

Disabled runs create no signals. Record runs sample spans and aggregate metrics without exporting. The other runs use the [Go batch provider](../go/internal/telemetry/trace.go) and official HTTP/protobuf exporter with retries off. The receiver accepts immediately, waits 20 ms per batch before responding successfully, or rejects every batch with HTTP 400. Each request should produce one server span and no history child. Each instrumented trial also checks the HTTP histogram count.

| Workers | Mode | Expected | Attempted | Accepted | Rejected | Not sent | Median drain (us) |
|---:|---|---:|---:|---:|---:|---:|---:|
| 1 | Accept | 10,240 | 10,240 | 10,240 | 0 | 0 | 603 |
| 1 | Delay | 10,240 | 1,987 | 1,987 | 0 | 8,253 | 88,270 |
| 1 | Reject | 10,240 | 10,240 | 0 | 10,240 | 0 | 438 |
| 8 | Accept | 10,240 | 3,482 | 3,482 | 0 | 6,758 | 1,945 |
| 8 | Delay | 10,240 | 1,600 | 1,600 | 0 | 8,640 | 97,987 |
| 8 | Reject | 10,240 | 2,626 | 0 | 2,626 | 7,614 | 2,430 |

Attempted counts spans passed to the exporter, not HTTP batches. The receiver counted unique root traces. No duplicates were observed. Accepted plus rejected matched attempted; rejected also matched spans in failed exports. Not sent is expected minus attempted after graceful shutdown, **not** a direct SDK drop counter. This gap is consistent with the [bounded queue experiment](observability.md#local-otlp-evidence). Median drain times measure tracer shutdown separately, not time added to every request.

## Startup and scope

The local API baseline (`CGO_ENABLED=0`, `go build -trimpath -buildvcs=false`) was 16,683,011 bytes. Across 11 launches the median from process start invocation to reading the listening log was 4,228 us. This excludes compilation, uses an ephemeral loopback port and does not measure first response or serverless cold start. Only the disabled executable exists today, so there is no enabled binary-size comparison.

Median in-process setup times in microseconds for Record, Accept, Delay and Reject were 54, 77, 64 and 80 with one worker and 46, 65, 62 and 77 with eight. This covers test provider, exporter and instrument setup where applicable, not receiver startup. The services remain disabled for hosted delivery. Use paced synthetic traffic and reconcile accepted traces in a separately approved preview before choosing production queue or sampling settings.
