# Observatory REST API

The local API exposes the public Observatory snapshot as read-only JSON. A **resource** is something addressable, such as the project list, one project, or its progress. `GET /api/v1/projects` reads the list. `GET /api/v1/projects/finsight/progress` reads progress for the project whose **path parameter**, `slug`, is `finsight`. A query string, such as `?limit=5`, comes after the path and would supply options rather than identify the project. This API has no query options.

## Start and make a request

With Go 1.25 on `PATH`, run from the repository root:

```sh
go -C go run ./cmd/api
```

By default it listens at `127.0.0.1:8080`. Use `-addr 127.0.0.1:8081` if that port is occupied. `-snapshot` can select another snapshot file; the default path is `../generated/observatory.json` relative to the Go module directory.

```sh
curl -i http://127.0.0.1:8080/api/v1/projects/finsight/health
```

The request sends an HTTP method and a path. The server responds with an HTTP status, headers, and a JSON body. Omitting automatic HTTP headers, the example returns:

```http
HTTP/1.1 200 OK
Content-Type: application/json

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
| `/projects/{slug}/history` | Explicitly unavailable (`history: null`), not a known empty history |
| `/activity` | Curated engineering notes and their latest date |

`completion: null` means no reviewed score; `0` means a reviewed scope with no completed weight. `asOf` is the newest note date, or `""` when there are no notes. See [OpenAPI 3.1](../api/openapi.yaml) for response schemas, field requirements, and examples.

## From source to response

1. Typed metadata in [MDX and the portfolio entry](../lib/projects.ts) is validated and projected into public fields. The [Observatory CLI `main.go`](../go/cmd/observatory/main.go) reads that manifest and writes the tracked [static snapshot](../generated/observatory.json) via `npm run observatory`.
2. The [shared Observatory package](../go/internal/observatory/snapshot.go) is importable Go code, not a program: it owns the types, scoring, and ordering. The [API `main.go`](../go/cmd/api/main.go) is a separate executable. It validates the snapshot once at startup, closes the file, and starts the server.
3. A Go `ServeMux` matches the request. The handler reads the slug from `r.PathValue("slug")`, finds the in-memory project, and encodes the response as JSON. No database, outbound network calls, or request-time writes are involved. Regenerate the snapshot and restart the server to pick up changes.

From the repository root, run `go -C go test ./...` for loader and HTTP tests and `go -C go vet ./...` for static checks. `npm run observatory && git diff --exit-code -- generated/observatory.json` checks that the service and tests did not change the generator output.
