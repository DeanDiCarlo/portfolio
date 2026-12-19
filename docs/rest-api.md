# Observatory REST API

The API serves the public Observatory snapshot as read-only JSON. Its routes are available in standalone local development, not exposed by the [Vercel Services configuration](../vercel.json). A **resource** is something addressable, such as the project list, one project, or its progress. `GET /api/v1/projects` reads the list. `GET /api/v1/projects/finsight/progress` reads progress for the project whose **path parameter**, `slug`, is `finsight`. A query string, such as `?limit=5`, comes after the path and would supply options rather than identify the project. This API has no query options.

## Start and make a request

With Go 1.27.5 on `PATH`, run from the repository root:

```sh
go -C go run ./cmd/api
```

With `PORT` unset, it listens at `127.0.0.1:8080`. If the runtime supplies `PORT`, it uses that port on the same loopback address. Use `-addr 127.0.0.1:8081` to override either default. The binary embeds the tracked snapshot. `-snapshot` can select another snapshot file; an invalid override stops startup.

```sh
curl -i http://127.0.0.1:8080/api/v1/projects/finsight/health
```

The request sends an HTTP method and a path. The server responds with an HTTP status, headers, and a JSON body. Omitting automatic HTTP headers, the example returns:

```http
HTTP/1.1 200 OK
Content-Type: application/json
Cache-Control: no-store
X-Request-ID: 0123456789abcdef0123456789abcdef

{"slug":"finsight","status":"not_monitored"}
```

`200` means the request succeeded, not that the project is healthy. `/api/v1/health` reports readiness of the API itself. An unknown project on a project route returns `404` with `project_not_found`; an unknown route returns `404` with `route_not_found`. A method other than GET or HEAD on a known path returns `405` with `method_not_allowed` and `Allow: GET, HEAD`. HEAD returns headers without a body.

| GET path under `/api/v1` | Resource |
| --- | --- |
| `/health` | API readiness |
| `/projects` | Ordered public project summaries and latest note date |
| `/projects/{slug}` | One project and its recorded scope |
| `/projects/{slug}/progress` | Scope evidence, completion, and any blocker or next milestone |
| `/projects/{slug}/health` | Explicitly not monitored |
| `/projects/{slug}/history` | Optional local history for a known project, newest import first |
| `/activity` | Curated engineering notes and their latest date |

`completion` estimates progress by summing the integer weights of completed milestones in a reviewed scope, not uptime or adoption. `null` means no reviewed score; `0` means a reviewed scope with no completed weight. Older imports can still have `null`, as shown in the historical RedBrick v1 examples. Frozen estimates count unfinished original scope in their total, without treating it as active work. `asOf` is the newest note date, or `""` when there are no notes. See [OpenAPI 3.1](../api/openapi.yaml) for response schemas, field requirements, and examples.

## Optional project history

Follow the [local PostgreSQL walkthrough](postgres.md) to import a committed snapshot and enable history on the API. A successful read returns `200` with `status: "available"` and up to 50 entries, or `history: []` when the project has no imports. Each entry contains the source revision, UTC import time, stage, nullable scope version and completion, and frozen flag. Import time is not commit time.

Without configuration, or if the read fails or exceeds 750 ms, the same route returns `200`, `status: "unavailable"`, and `history: null`. Neither state is cached. Unknown project slugs return `404` without querying PostgreSQL. Snapshot routes and API readiness work without the database.

All five [Phase 3 steps](phase-3.md) are merged. After the PostgreSQL history backend in PR #8 (`9abdebf`) and cancellation and logging refinement in PR #10 (`bab05bb`), PR #9 (`c9de3aa`) completed the [optional Observatory preview](observatory.md#optional-import-history); [main CI passed](https://github.com/DeanDiCarlo/portfolio/actions/runs/50125035868). The same-origin Next adapter at `/api/observatory/{slug}/history` does not change the Go API or its version. It accepts only projects in the tracked snapshot and uses the private service binding `OBSERVATORY_API_URL` at request time, or the configured decimal loopback port when the binding is absent. It relays no client query, credentials, or headers, does not follow redirects, and checks the response shape and order. Invalid responses, timeouts, and unreachable upstreams become `unavailable` with `null` and `Cache-Control: no-store`. The public site has no database or history controls. [Production verification](launch.md#production-verification) confirms the binding to private Go without exposing its routes. History does not indicate exact source sync with the snapshot. There is no telemetry or project monitoring.

## Request lifecycle

- The server generates a fresh `X-Request-ID` rather than trusting one sent by the client. Match it to `request_id` in the JSON log on stderr. Each request logs a route template or `unmatched`, `GET`, `HEAD`, or `OTHER`, the response status, elapsed milliseconds, and the outcome. It does not log IP addresses, raw paths, queries, headers, or panic values.
- The local request budget starts at 60 and refills at 30 per second. Requests beyond it get JSON `429 rate_limited` and `Retry-After: 1`. The budget is shared across one API process, including readiness requests, not allocated by user or IP.
- The handler gets a two-second context deadline. A handler panic returns JSON `500 internal_error`; an elapsed deadline returns JSON `503 request_timeout`. Cancellation instead attempts JSON `503 request_canceled` and logs `canceled` with the attempted status `503`, not a guarantee of delivery if the client has disconnected. Partial output is discarded in all three cases. A deadline cannot forcibly stop handler code that ignores its context. This API buffers small snapshot responses and does not read request bodies or stream content.
- HTTP connection limits are 5 seconds for headers, 10 seconds for reads, 5 seconds for writes, and 60 seconds for idle keepalive. Those limits can close a connection without a JSON response. `SIGINT` or `SIGTERM` stops accepting connections and allows up to five seconds for active requests before forcing a close.

### Revalidate a cached response

Successful reads of the project list, one project, project progress, and activity return `Cache-Control: public, max-age=60` and a versioned `ETag` based on the JSON bytes. Readiness, project health, history, and all errors use `no-store`. A cache can replay an earlier origin request ID; it is not an ID for a fresh cache hit.

```sh
url=http://127.0.0.1:8080/api/v1/projects
etag=$(curl -fsSI "$url" | awk 'tolower($1) == "etag:" { sub(/\r$/, "", $2); print $2 }')
curl -i -H "If-None-Match: $etag" "$url"
```

An unchanged representation returns `304 Not Modified` with its `ETag` and cache headers but no body or `Content-Type`. A nonmatching tag returns the normal `200` response. `If-None-Match` supports tag lists, weak tags (`W/`), and `*`; `HEAD` follows the same conditional rules with no body.

## From source to response

1. Typed metadata in [MDX and the portfolio entry](../lib/projects.ts) is validated and projected into public fields. The [Observatory CLI `main.go`](../go/cmd/observatory/main.go) reads that manifest and writes the tracked [static snapshot](../generated/observatory.json) via `npm run observatory`.
2. The [shared Observatory package](../go/internal/observatory/snapshot.go) is importable Go code, not a program: it owns the types, scoring, and ordering. The [API `main.go`](../go/cmd/api/main.go) is a separate executable. It validates the snapshot embedded by the [local `generated` module](../generated/snapshot.go) once at startup before serving.
3. The [request middleware](../go/internal/api/middleware.go) sets the ID, deadline, and budget. A Go `ServeMux` matches the request. The handler reads the slug from `r.PathValue("slug")`, finds the in-memory project, and encodes the response as JSON. Only a configured history read queries the local database; no request writes data. Middleware finalizes the cache headers and logs the result. Regenerate the tracked snapshot and rebuild and restart the API to pick up changes.

From the repository root, run `go -C go test ./...` for loader and HTTP tests, `go -C go vet ./...` for static checks, and `go -C go test -race ./internal/api ./cmd/api` for request and shutdown concurrency checks. `npm run observatory && git diff --exit-code -- generated/observatory.json` checks that the service and tests did not change the generator output.
