import assert from "node:assert/strict";
import { SpanKind, SpanStatusCode, TraceFlags } from "@opentelemetry/api";
import { historyResponse } from "../lib/history-adapter.ts";
import { localTracing } from "./history-tracer.mjs";

const route = "/api/observatory/[slug]/history";
const visitorTrace = "11111111111111111111111111111111";
const visitorSpan = "2222222222222222";
const projects = [{ slug: "zeta" }, { slug: "alpha" }];
let phase = "setup";

async function run() {
  const base = new URL(process.argv[2]);
  assert.ok(base.protocol === "http:" && base.hostname === "127.0.0.1" && base.port &&
    base.href === `${base.origin}/`);

  const sampled = localTracing(base.origin);
  const unsampled = localTracing(base.origin, false);
  async function request(local, slug, visitorSampled) {
    const inbound = new Request(`https://site.invalid/api/observatory/${slug}/history?test=synthetic-query`, {
      headers: {
        traceparent: `00-${visitorTrace}-${visitorSpan}-${visitorSampled ? "01" : "00"}`,
        tracestate: "synthetic=private",
        baggage: "synthetic=visitor",
        authorization: "Bearer synthetic-credential",
      },
    });
    const response = await historyResponse(inbound, slug, projects, { binding: base.origin, tracing: local.tracing });
    assert.equal(response.status, 200);
    assert.deepEqual([...response.headers], [["cache-control", "no-store"], ["content-type", "application/json"]]);
    assert.deepEqual(await response.json(), slug === "zeta"
      ? { slug, status: "available", history: [] }
      : { slug, status: "unavailable", history: null });
  }

  try {
    phase = "adapter response";
    await Promise.all([request(sampled, "zeta", false), request(sampled, "alpha", false)]);
    await request(unsampled, "zeta", true);
    await Promise.all([sampled.provider.forceFlush(), unsampled.provider.forceFlush()]);

    phase = "span validation";
    const spans = sampled.exporter.getFinishedSpans();
    const roots = spans.filter((span) => span.kind === SpanKind.SERVER);
    const clients = spans.filter((span) => span.kind === SpanKind.CLIENT);
    assert.equal(spans.length, 4);
    assert.equal(roots.length, 2);
    assert.equal(clients.length, 2);
    assert.equal(unsampled.exporter.getFinishedSpans().length, 0);
    for (const span of spans) {
      const sc = span.spanContext();
      assert.equal(sc.traceFlags, TraceFlags.SAMPLED);
      assert.notEqual(sc.traceId, visitorTrace);
      assert.notEqual(sc.spanId, visitorSpan);
      assert.equal(sc.traceState, undefined);
      assert.deepEqual(span.events, []);
      assert.deepEqual(span.links, []);
      assert.equal(span.status.code, SpanStatusCode.UNSET);
      assert.equal(span.status.message, undefined);
    }

    phase = "parentage and attributes";
    const traces = new Set();
    const outcomes = new Set();
    const edges = clients.map((client) => {
      const sc = client.spanContext();
      const root = roots.find((span) => span.spanContext().traceId === sc.traceId);
      assert.ok(root);
      assert.equal(root.parentSpanContext, undefined);
      assert.notEqual(root.spanContext().spanId, sc.spanId);
      assert.deepEqual(client.parentSpanContext, root.spanContext());
      assert.equal(root.name, `GET ${route}`);
      assert.equal(client.name, "GET");
      const outcome = client.attributes["portfolio.history.outcome"];
      assert.deepEqual({ ...client.attributes }, {
        "http.request.method": "GET",
        "http.response.status_code": 200,
        "portfolio.history.outcome": outcome,
      });
      assert.deepEqual({ ...root.attributes }, {
        "http.route": route,
        "http.request.method": "GET",
        "http.response.status_code": 200,
        "portfolio.history.outcome": outcome,
      });
      traces.add(sc.traceId);
      outcomes.add(outcome);
      return { trace: sc.traceId, client: sc.spanId, outcome };
    });
    assert.equal(traces.size, 2);
    assert.deepEqual(outcomes, new Set(["available", "unavailable"]));
    return edges;
  } finally {
    await Promise.all([sampled.provider.shutdown(), unsampled.provider.shutdown()]);
  }
}

try {
  process.stdout.write(JSON.stringify(await run()));
} catch {
  process.stderr.write(phase);
  process.exitCode = 1;
}
