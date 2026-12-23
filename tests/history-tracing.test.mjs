import assert from "node:assert/strict";
import test from "node:test";
import { SpanKind, SpanStatusCode, TraceFlags } from "@opentelemetry/api";
import { historyResponse } from "../lib/history-adapter.ts";
import { localTracing } from "./history-tracer.mjs";

const origin = "https://adapter.invalid:8081";
const projects = [{ slug: "zeta" }];
const route = "/api/observatory/[slug]/history";
const visitorTrace = "11111111111111111111111111111111";
const visitorParent = "2222222222222222";
const unavailable = { slug: "zeta", status: "unavailable", history: null };
const available = { slug: "zeta", status: "available", history: [] };

function visitorRequest(options = {}) {
  return new Request("https://site.invalid/api/observatory/zeta/history?q=synthetic-query", {
    ...options,
    headers: {
      traceparent: `00-${visitorTrace}-${visitorParent}-00`,
      tracestate: "synthetic=private",
      baggage: "synthetic=visitor",
      authorization: "Bearer synthetic-authorization",
      cookie: "session=synthetic-session",
      referer: "https://referrer.invalid/synthetic-referrer",
      "user-agent": "synthetic-agent",
      "x-forwarded-for": "192.0.2.1",
      "x-request-id": "synthetic-request-id",
      ...options.headers,
    },
  });
}

function fixture(t, trustedOrigin = origin) {
  const local = localTracing(trustedOrigin);
  t.after(() => local.provider.shutdown());
  return local;
}

async function assertResponse(response, body, status = 200) {
  assert.equal(response.status, status);
  assert.deepEqual([...response.headers], [["cache-control", "no-store"], ["content-type", "application/json"]]);
  assert.deepEqual(await response.json(), body);
}

function assertSpan(span, name, attributes, status = SpanStatusCode.UNSET) {
  assert.equal(span.name, name);
  assert.deepEqual({ ...span.resource.attributes }, { "service.name": "portfolio-app" });
  assert.deepEqual({ ...span.instrumentationScope }, {
    name: "portfolio/history",
    version: undefined,
    schemaUrl: undefined,
  });
  assert.deepEqual({ ...span.attributes }, attributes);
  assert.equal(span.status.code, status);
  assert.equal(span.status.message, undefined);
  assert.deepEqual(span.events, []);
  assert.deepEqual(span.links, []);
  assert.equal(span.spanContext().traceFlags, TraceFlags.SAMPLED);
  assert.notEqual(span.spanContext().traceId, visitorTrace);
  assert.equal(span.spanContext().traceState, undefined);
}

async function finished(local, outcome, { method = "GET", status = 200, fetched = true, upstreamStatus } = {}) {
  await local.provider.forceFlush();
  const spans = local.exporter.getFinishedSpans();
  assert.equal(spans.length, fetched ? 2 : 1);
  const server = spans.find((span) => span.kind === SpanKind.SERVER);
  assert.ok(server);
  assert.equal(server.parentSpanContext, undefined);
  assertSpan(server, `${method} ${route}`, {
    "http.route": route,
    "http.request.method": method,
    "http.response.status_code": status,
    "portfolio.history.outcome": outcome,
  });
  if (!fetched) return;
  const client = spans.find((span) => span.kind === SpanKind.CLIENT);
  assert.ok(client);
  assert.deepEqual(client.parentSpanContext, server.spanContext());
  assertSpan(client, "GET", {
    "http.request.method": "GET",
    ...(upstreamStatus === undefined ? {} : { "http.response.status_code": upstreamStatus }),
    "portfolio.history.outcome": outcome,
  }, ["available", "unavailable"].includes(outcome) ? SpanStatusCode.UNSET : SpanStatusCode.ERROR);
  return client.spanContext();
}

test("lookup rejection and missing binding end only the adapter span", async (t) => {
  for (const [slug, binding, outcome, status, body] of [
    ["missing", origin, "unknown_project", 404, { error: { code: "project_not_found", message: "Project not found" } }],
    ["zeta", undefined, "no_binding", 200, unavailable],
  ]) {
    await t.test(outcome, async (t) => {
      const local = fixture(t);
      const fetcher = t.mock.fn();
      const response = await historyResponse(visitorRequest({ method: "HEAD" }), slug, projects, {
        binding, tracing: local.tracing, fetcher,
      });
      await assertResponse(response, body, status);
      assert.equal(fetcher.mock.callCount(), 0);
      await finished(local, outcome, { fetched: false, status, method: "HEAD" });
    });
  }
});

test("only an injected tracer and exact trusted origin can add a fresh traceparent", async (t) => {
  for (const mode of ["trusted binding", "trusted loopback", "different port", "disabled"]) {
    await t.test(mode, async (t) => {
      const trusted = mode === "trusted binding" || mode === "trusted loopback";
      const base = mode === "trusted loopback" ? "http://127.0.0.1:8082" : origin;
      const local = fixture(t, mode === "different port" ? "https://adapter.invalid:8083" : base);
      const fetcher = t.mock.fn(() => Response.json(available));
      const response = await historyResponse(visitorRequest(), "zeta", projects, {
        ...(mode === "trusted loopback" ? { localPort: "8082" } : { binding: `${base}/internal/` }),
        tracing: mode === "disabled" ? undefined : local.tracing,
        fetcher,
      });
      await assertResponse(response, available);
      assert.equal(fetcher.mock.callCount(), 1);
      const [url, options] = fetcher.mock.calls[0].arguments;
      assert.equal(url.origin, base);
      assert.equal(url.pathname, `${mode === "trusted loopback" ? "" : "/internal"}/api/v1/projects/zeta/history`);
      assert.equal(options.cache, "no-store");
      assert.equal(options.redirect, "error");
      assert.ok(options.signal instanceof AbortSignal);
      const client = mode === "disabled" ? undefined : await finished(local, "available", { upstreamStatus: 200 });
      assert.deepEqual(options.headers, trusted
        ? { Accept: "application/json", traceparent: `00-${client.traceId}-${client.spanId}-01` }
        : { Accept: "application/json" });
      if (mode === "disabled") assert.equal(local.exporter.getFinishedSpans().length, 0);
    });
  }
});

test("tracer failures do not change the response or repeat the fetch", async (t) => {
  for (const failure of ["startSpan", "end"]) {
    await t.test(failure, async (t) => {
      const local = fixture(t);
      const { tracer } = local.tracing;
      const startSpan = tracer.startSpan.bind(tracer);
      let ended = 0;
      const start = t.mock.method(tracer, "startSpan", (...args) => {
        if (failure === "startSpan") throw new Error("synthetic tracer start failure");
        const span = startSpan(...args);
        const end = span.end.bind(span);
        t.mock.method(span, "end", (...args) => {
          end(...args);
          ended++;
          throw new Error("synthetic span end failure");
        });
        return span;
      });
      const fetcher = t.mock.fn(() => Response.json(available));
      const response = await historyResponse(visitorRequest(), "zeta", projects, {
        binding: origin, tracing: local.tracing, fetcher,
      });
      await assertResponse(response, available);
      assert.equal(fetcher.mock.callCount(), 1);
      assert.equal(start.mock.callCount(), failure === "end" ? 2 : 1);
      assert.equal(ended, failure === "end" ? 2 : 0);
    });
  }
});

test("history adapter distinguishes safe upstream outcomes without exposing details", async (t) => {
  for (const [name, outcome, upstreamStatus, fetcher] of [
    ["valid unavailable", "unavailable", 200, () => Response.json(unavailable)],
    ["non-200 status", "upstream_status", 503, () => new Response("synthetic-private-error", { status: 503 })],
    ["invalid content type", "invalid_response", 200, () => new Response(JSON.stringify(available))],
    ["invalid JSON", "invalid_response", 200, () => new Response("{", { headers: { "content-type": "application/json" } })],
    ["invalid schema", "invalid_response", 200, () => Response.json({ ...available, extra: "synthetic-private-error" })],
    ["unreachable", "upstream_unreachable", undefined, () => { throw new Error("synthetic-private-error"); }],
  ]) {
    await t.test(name, async (t) => {
      const local = fixture(t);
      const request = visitorRequest({
        headers: { traceparent: `00-${visitorTrace}-${visitorParent}-01` },
      });
      request.headers.append("traceparent", "synthetic-malformed-parent");
      const fetch = t.mock.fn(fetcher);
      await assertResponse(await historyResponse(request, "zeta", projects, {
        binding: origin, tracing: local.tracing, fetcher: fetch,
      }), unavailable);
      assert.equal(fetch.mock.callCount(), 1);
      const client = await finished(local, outcome, { upstreamStatus });
      assert.deepEqual(fetch.mock.calls[0].arguments[1].headers, {
        Accept: "application/json",
        traceparent: `00-${client.traceId}-${client.spanId}-01`,
      });
    });
  }
});

test("cancellation and the 2.5 second timeout keep separate outcomes", async (t) => {
  for (const outcome of ["canceled", "timeout"]) {
    await t.test(outcome, async (t) => {
      const local = fixture(t);
      const request = new AbortController();
      const timeout = new AbortController();
      const timer = t.mock.method(AbortSignal, "timeout", () => timeout.signal);
      const source = outcome === "canceled" ? request : timeout;
      const reason = new Error("synthetic-private-error");
      const fetcher = t.mock.fn((_url, { signal }) => {
        source.abort(reason);
        signal.throwIfAborted();
      });
      await assertResponse(await historyResponse(visitorRequest({ signal: request.signal }), "zeta", projects, {
        binding: origin, tracing: local.tracing, fetcher,
      }), unavailable);
      assert.equal(timer.mock.callCount(), 1);
      assert.deepEqual(timer.mock.calls[0].arguments, [2500]);
      assert.equal(fetcher.mock.callCount(), 1);
      assert.equal(fetcher.mock.calls[0].arguments[1].signal.reason, reason);
      await finished(local, outcome);
    });
  }
});
