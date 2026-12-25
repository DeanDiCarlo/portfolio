import assert from "node:assert/strict";
import test from "node:test";
import { SpanKind, trace } from "@opentelemetry/api";
import { ExportResultCode } from "@opentelemetry/core";
import { GET, runtime } from "../app/api/observatory/[slug]/history/route.ts";
import { createHistoryGet } from "../lib/history-route.node.ts";
import { isValidatedPreviewOtlpConfig } from "../lib/preview-otlp.node.ts";
import { observatory } from "../lib/observatory.ts";

const site = "https://preview.invalid";
const path = "/api/observatory/portfolio/history";
const origin = "https://history.invalid";
const callerToken = "a".repeat(64);
const upstreamToken = "b".repeat(64);
const visitorTrace = "c".repeat(32);
const ordinaryHeaders = { Accept: "application/json" };
const unavailable = { slug: "portfolio", status: "unavailable", history: null };

function request({ method = "GET", url = site + path, token = callerToken, signal } = {}) {
  return new Request(url, {
    method, signal,
    headers: {
      "x-portfolio-synthetic": token,
      "x-portfolio-synthetic-upstream": "spoofed",
      traceparent: `00-${visitorTrace}-${"d".repeat(16)}-01`,
      baggage: "user=synthetic-canary",
    },
  });
}

function params(slug = "portfolio") {
  return { params: Promise.resolve({ slug }) };
}

function fixture(t, { env, fetcher, exporter, afterResponse } = {}) {
  const values = {
    OBSERVATORY_API_URL: origin,
    VERCEL_ENV: "preview",
    VERCEL_GIT_COMMIT_REF: "feat/protected-trace-preview",
    PORTFOLIO_PREVIEW_TRACES: "enabled",
    PORTFOLIO_SYNTHETIC_TRUSTED_ORIGIN: origin,
    PORTFOLIO_SYNTHETIC_CALLER_TOKEN: callerToken,
    PORTFOLIO_SYNTHETIC_UPSTREAM_TOKEN: upstreamToken,
    PORTFOLIO_OTLP_ENDPOINT: "https://otlp-gateway-prod-us-west-0.grafana.net/otlp",
    PORTFOLIO_OTLP_INSTANCE_ID: "12345",
    PORTFOLIO_OTLP_TOKEN: "synthetic-canary",
    ...env,
  };
  const lookup = t.mock.fn((key) => values[key]);
  const exports = [];
  const shutdown = t.mock.fn(async () => {});
  const createExporter = t.mock.fn(exporter ?? (() => ({
    export(spans, done) {
      exports.push(spans);
      done({ code: ExportResultCode.SUCCESS });
    },
    shutdown,
  })));
  const fetchHistory = t.mock.fn(fetcher ?? (async (url) => Response.json({
    slug: url.pathname.split("/").at(-2), status: "available", history: [],
  })));
  const pending = [];
  const handler = createHistoryGet({
    projects: observatory.projects,
    lookup,
    fetcher: fetchHistory,
    afterResponse: afterResponse ?? ((work) => pending.push(work)),
    exporterFactory(config) {
      assert.ok(isValidatedPreviewOtlpConfig(config));
      return createExporter;
    },
  });
  async function get(...args) {
    const response = await handler(...args);
    await Promise.all(pending.splice(0).map((work) => work()));
    return response;
  }
  return { get, exports, shutdown, createExporter, fetchHistory, lookup };
}

test("the Next GET export uses the Node runtime", () => {
  assert.equal(runtime, "nodejs");
  assert.equal(typeof GET, "function");
});

test("the three exact deployment gates precede all trace configuration reads", async (t) => {
  for (const env of [
    { VERCEL_ENV: "production" },
    { VERCEL_ENV: undefined },
    { VERCEL_GIT_COMMIT_REF: undefined },
    { VERCEL_GIT_COMMIT_REF: "refs/heads/feat/protected-trace-preview" },
    { VERCEL_GIT_COMMIT_REF: "main" },
    { PORTFOLIO_PREVIEW_TRACES: undefined },
    { PORTFOLIO_PREVIEW_TRACES: "enabled " },
  ]) {
    const local = fixture(t, { env });
    const response = await local.get(request(), params());
    assert.equal(response.headers.get("cache-control"), "no-store");
    assert.deepEqual(await response.json(), { slug: "portfolio", status: "available", history: [] });
    assert.deepEqual(local.fetchHistory.mock.calls[0].arguments[1].headers, ordinaryHeaders);
    assert.equal(local.createExporter.mock.callCount(), 0);
    assert.ok(local.lookup.mock.calls.every(({ arguments: [key] }) =>
      !key.startsWith("PORTFOLIO_") || key === "PORTFOLIO_PREVIEW_TRACES"));
  }
});

test("ineligible requests never construct an exporter", async (t) => {
  for (const [name, configuration, input, slug, fetches] of [
    ["HEAD", {}, { method: "HEAD" }, "portfolio", 1],
    ["wrong credential", {}, { token: "f".repeat(64) }, "portfolio", 1],
    ["query", {}, { url: site + path + "?visitor=synthetic" }, "portfolio", 1],
    ["different project", {}, { url: site + path.replace("portfolio", "finsight") }, "finsight", 1],
    ["unknown project", {}, {}, "missing", 0],
    ["loopback fallback", { env: { OBSERVATORY_API_URL: undefined, OBSERVATORY_API_PORT: "8080" } }, {}, "portfolio", 1],
    ["different destination", { env: { OBSERVATORY_API_URL: "https://other.invalid" } }, {}, "portfolio", 1],
    ["wrong upstream path", { env: { OBSERVATORY_API_URL: origin + "/nested" } }, {}, "portfolio", 1],
    ["same credentials", { env: { PORTFOLIO_SYNTHETIC_UPSTREAM_TOKEN: callerToken } }, {}, "portfolio", 1],
    ["missing trusted origin", { env: { PORTFOLIO_SYNTHETIC_TRUSTED_ORIGIN: undefined } }, {}, "portfolio", 1],
    ["uppercase caller credential", { env: { PORTFOLIO_SYNTHETIC_CALLER_TOKEN: callerToken.toUpperCase() } }, {}, "portfolio", 1],
    ["short upstream credential", { env: { PORTFOLIO_SYNTHETIC_UPSTREAM_TOKEN: "a" } }, {}, "portfolio", 1],
    ["invalid OTLP endpoint", { env: { PORTFOLIO_OTLP_ENDPOINT: site } }, {}, "portfolio", 1],
    ["missing OTLP token", { env: { PORTFOLIO_OTLP_TOKEN: undefined } }, {}, "portfolio", 1],
  ]) {
    await t.test(name, async (t) => {
      const { get, createExporter, fetchHistory } = fixture(t, configuration);
      const result = await get(request(input), params(slug));
      assert.equal(result.status, fetches ? 200 : 404);
      assert.equal(createExporter.mock.callCount(), 0);
      assert.equal(fetchHistory.mock.callCount(), fetches);
      if (fetches) assert.deepEqual(fetchHistory.mock.calls[0].arguments[1].headers, ordinaryHeaders);
    });
  }
});

test("concurrent eligible requests export independent traces with one cleanup each", async (t) => {
  const globalProvider = trace.getTracerProvider();
  let release;
  const bothStarted = new Promise((resolve) => { release = resolve; });
  let reads = 0;
  const local = fixture(t, {
    async fetcher() {
      if (++reads === 2) release();
      await bothStarted;
      return Response.json(unavailable);
    },
  });
  const responses = await Promise.all([local.get(request(), params()), local.get(request(), params())]);
  for (const response of responses) assert.deepEqual(await response.json(), unavailable);
  assert.equal(local.createExporter.mock.callCount(), 2);
  assert.equal(local.shutdown.mock.callCount(), 2);
  assert.equal(local.exports.length, 2);
  assert.equal(trace.getTracerProvider(), globalProvider);
  const parents = new Set();
  for (const batch of local.exports) {
    assert.equal(batch.length, 2);
    const server = batch.find((span) => span.kind === SpanKind.SERVER);
    const client = batch.find((span) => span.kind === SpanKind.CLIENT);
    assert.equal(server.parentSpanContext, undefined);
    assert.deepEqual(client.parentSpanContext, server.spanContext());
    assert.deepEqual({ ...server.resource.attributes }, { "service.name": "portfolio-app" });
    const { traceId, spanId } = client.spanContext();
    assert.notEqual(traceId, visitorTrace);
    assert.equal(server.attributes["portfolio.history.outcome"], "unavailable");
    parents.add(`00-${traceId}-${spanId}-01`);
  }
  assert.equal(parents.size, 2);
  for (const { arguments: [url, options] } of local.fetchHistory.mock.calls) {
    assert.equal(url.href, origin + "/api/v1/projects/portfolio/history");
    assert.equal(options.redirect, "error");
    assert.ok(parents.delete(options.headers.traceparent));
    assert.deepEqual(options.headers, {
      ...ordinaryHeaders,
      traceparent: options.headers.traceparent,
      "x-portfolio-synthetic-upstream": upstreamToken,
    });
  }
});

test("exporter startup, reporting and shutdown failures preserve product results", async (t) => {
  const local = fixture(t, { exporter() { throw Error("synthetic startup failure"); } });
  const response = await local.get(request(), params());
  assert.deepEqual(await response.json(), { slug: "portfolio", status: "available", history: [] });
  assert.equal(local.fetchHistory.mock.callCount(), 1);
  assert.deepEqual(local.fetchHistory.mock.calls[0].arguments[1].headers, ordinaryHeaders);

  const shutdown = t.mock.fn(async () => { throw Error("synthetic shutdown failure"); });
  for (const exportSpans of [
    () => { throw Error("synthetic export failure"); },
    async () => { throw Error("synthetic async export failure"); },
    (_spans, done) => done({ code: ExportResultCode.FAILED, error: Error("synthetic rejection") }),
  ]) {
    const failing = fixture(t, {
      exporter: () => ({ export: exportSpans, shutdown }),
      fetcher: async () => { throw Error("synthetic upstream failure"); },
    });
    assert.deepEqual(await (await failing.get(request(), params())).json(), unavailable);
    assert.equal(failing.fetchHistory.mock.callCount(), 1);
  }
  assert.equal(shutdown.mock.callCount(), 3);
});

test("an aborted eligible read still ends both spans and shuts down", async (t) => {
  const local = fixture(t, {
    async fetcher(_url, { signal }) { signal.throwIfAborted(); },
  });
  const signal = AbortSignal.abort();
  const response = await local.get(request({ signal }), params());
  assert.deepEqual(await response.json(), unavailable);
  assert.equal(local.fetchHistory.mock.callCount(), 1);
  assert.equal(local.shutdown.mock.callCount(), 1);
  assert.equal(local.exports.length, 1);
  assert.deepEqual(local.exports[0].map((span) => span.attributes["portfolio.history.outcome"]), ["canceled", "canceled"]);
});

test("stalled telemetry has a bounded wait and capacity, with recovery after cleanup", { timeout: 3000 }, async (t) => {
  const callbacks = [];
  const completeShutdown = [];
  const local = fixture(t, {
    exporter: () => ({
      export(_spans, done) { callbacks.push(done); },
      shutdown() { return new Promise((resolve) => completeShutdown.push(resolve)); },
    }),
  });
  const initial = await Promise.all(Array.from({ length: 5 }, () => local.get(request(), params())));
  assert.equal(local.createExporter.mock.callCount(), 4);
  assert.equal(local.fetchHistory.mock.callCount(), 5);
  for (const response of initial) assert.equal(response.status, 200);
  assert.equal(completeShutdown.length, 4);

  const saturated = await local.get(request(), params());
  assert.equal(saturated.status, 200);
  assert.equal(local.createExporter.mock.callCount(), 4);
  assert.deepEqual(local.fetchHistory.mock.calls.at(-1).arguments[1].headers, ordinaryHeaders);
  for (const done of callbacks) done({ code: ExportResultCode.SUCCESS });
  for (const stop of completeShutdown) stop();
  await new Promise(setImmediate);

  const recovered = await local.get(request(), params());
  assert.equal(recovered.status, 200);
  assert.equal(local.createExporter.mock.callCount(), 5);
  callbacks.at(-1)({ code: ExportResultCode.SUCCESS });
  completeShutdown.at(-1)();
});

test("the response completes before the scheduled export starts", async (t) => {
  const queue = [];
  const local = fixture(t, { afterResponse: (work) => queue.push(work) });
  const response = await local.get(request(), params());
  assert.equal(response.status, 200);
  assert.equal(local.exports.length, 0);
  assert.equal(queue.length, 1);
  await queue[0]();
  assert.equal(local.exports.length, 1);
  assert.equal(local.shutdown.mock.callCount(), 1);
});

test("failed callback registration drops telemetry and releases capacity", async (t) => {
  const local = fixture(t, { afterResponse() { throw Error("unavailable"); } });
  for (let i = 0; i < 5; i++) {
    assert.equal((await local.get(request(), params())).status, 200);
    await new Promise(setImmediate);
  }
  assert.equal(local.exports.length, 0);
  assert.equal(local.shutdown.mock.callCount(), 5);
});
