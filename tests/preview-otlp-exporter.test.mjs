import assert from "node:assert/strict";
import { once } from "node:events";
import { createServer } from "node:http";
import { connect } from "node:net";
import { Agent, globalAgent } from "node:https";
import { performance } from "node:perf_hooks";
import test from "node:test";
import { SpanKind, SpanStatusCode, createTraceState, trace, ROOT_CONTEXT } from "@opentelemetry/api";
import { ExportResultCode } from "@opentelemetry/core";
import { resourceFromAttributes } from "@opentelemetry/resources";
import { TracerProvider } from "@opentelemetry/sdk-trace";
import { createHistoryGet } from "../lib/history-route.node.ts";
import { createPreviewOtlpExporterFactory } from "../lib/preview-otlp-exporter.node.ts";
import { parsePreviewOtlpConfig } from "../lib/preview-otlp.node.ts";

const endpoint = "https://otlp-gateway-prod-us-west-0.grafana.net/otlp";
const canary = "synthetic-private-canary";
const route = "/api/observatory/[slug]/history";
const inputs = {
  VERCEL_ENV: "preview",
  PORTFOLIO_PREVIEW_TRACES: "enabled",
  PORTFOLIO_OTLP_ENDPOINT: endpoint,
  PORTFOLIO_OTLP_INSTANCE_ID: "91234",
  PORTFOLIO_OTLP_TOKEN: canary,
};
const config = parsePreviewOtlpConfig((key) => inputs[key]);

async function receiver(t, reply) {
  const received = [];
  const server = createServer(async (req, res) => {
    const chunks = [];
    for await (const chunk of req) chunks.push(chunk);
    received.push({ path: req.url, method: req.method, headers: req.headers, body: Buffer.concat(chunks) });
    reply(res);
  });
  server.listen(0, "127.0.0.1");
  await once(server, "listening");
  t.after(() => {
    server.closeAllConnections();
    return new Promise((resolve) => server.close(resolve));
  });
  const local = `http://127.0.0.1:${server.address().port}`;
  const calls = [];
  t.mock.method(Agent.prototype, "createConnection", function (options) {
    calls.push({ agent: this, options });
    // Substitute the TLS socket with a loopback socket. Exercise the real HTTPS request API.
    return connect(server.address().port, "127.0.0.1");
  });
  const createExporter = createPreviewOtlpExporterFactory(config);
  return { createExporter, received, calls, local };
}

// Decode only the wire types in the reviewed trace envelope, preserving unknown field numbers.
function decode(bytes) {
  let offset = 0;
  const fields = new Map();
  function varint() {
    let value = 0;
    for (let shift = 0; offset < bytes.length && shift < 49; shift += 7) {
      const byte = bytes[offset++];
      value += (byte & 127) * 2 ** shift;
      if (byte < 128) return value;
    }
    assert.fail("invalid varint");
  }
  while (offset < bytes.length) {
    const tag = varint();
    const field = tag >> 3;
    let value;
    switch (tag & 7) {
      case 0: value = varint(); break;
      case 1: value = bytes.readBigUInt64LE(offset); offset += 8; break;
      case 2: {
        const length = varint();
        assert.ok(offset + length <= bytes.length);
        value = bytes.subarray(offset, offset + length);
        offset += length;
        break;
      }
      case 5: value = bytes.readUInt32LE(offset); offset += 4; break;
      default: assert.fail("unexpected wire type");
    }
    assert.ok(field > 0);
    if (!fields.has(field)) fields.set(field, []);
    fields.get(field).push(value);
  }
  return fields;
}

function entries(fields, key) {
  return (fields.get(key) ?? []).map(decode);
}

function attributes(fields, key) {
  return Object.fromEntries(entries(fields, key).map((entry) => {
    assert.deepEqual([...entry.keys()], [1, 2]);
    const [value] = entries(entry, 2);
    assert.equal(value.size, 1);
    return [entry.get(1)[0].toString(), value.has(1) ? value.get(1)[0].toString() : value.get(3)[0]];
  }));
}

function checkPayload(body, status, outcome, expectedParent) {
  const envelope = decode(body);
  assert.deepEqual([...envelope.keys()], [1]);
  const [group] = entries(envelope, 1);
  assert.equal(envelope.get(1).length, 1);
  assert.deepEqual([...group.keys()], [1, 2]);
  const [resource] = entries(group, 1);
  assert.deepEqual([...resource.keys()], [1]);
  assert.deepEqual(attributes(resource, 1), { "service.name": "portfolio-app" });
  const [scope] = entries(group, 2);
  assert.equal(group.get(2).length, 1);
  assert.deepEqual([...scope.keys()], [1, 2]);
  const [scopeMetadata] = entries(scope, 1);
  assert.deepEqual([...scopeMetadata.keys()], [1]);
  assert.equal(scopeMetadata.get(1)[0].toString(), "portfolio/history");

  const spans = entries(scope, 2);
  assert.equal(spans.length, 2);
  const [server, client] = spans;
  assert.deepEqual([...server.keys()], [1, 2, 5, 6, 7, 8, 9, 15, 16]);
  assert.deepEqual([...client.keys()], [1, 2, 4, 5, 6, 7, 8, 9, 15, 16]);
  assert.equal(server.get(5)[0].toString(), `GET ${route}`);
  assert.equal(client.get(5)[0].toString(), "GET");
  assert.equal(server.get(6)[0], 2);
  assert.equal(client.get(6)[0], 3);
  assert.equal(server.get(1)[0].length, 16);
  assert.equal(server.get(2)[0].length, 8);
  assert.deepEqual(server.get(1), client.get(1));
  assert.deepEqual(server.get(2), client.get(4));
  assert.notDeepEqual(server.get(2), client.get(2));
  for (const span of spans) {
    assert.ok(span.get(7)[0] > 0n && span.get(8)[0] >= span.get(7)[0]);
  }
  if (expectedParent) {
    const [, traceId, spanId] = expectedParent.split("-");
    assert.equal(client.get(1)[0].toString("hex"), traceId);
    assert.equal(client.get(2)[0].toString("hex"), spanId);
  }
  assert.deepEqual(attributes(server, 9), {
    "http.request.method": "GET", "http.route": route,
    "http.response.status_code": 200, "portfolio.history.outcome": outcome,
  });
  assert.deepEqual(attributes(client, 9), {
    "http.request.method": "GET", "http.response.status_code": status, "portfolio.history.outcome": outcome,
  });
  assert.deepEqual([...entries(server, 15)[0].keys()], []);
  assert.deepEqual([...entries(client, 15)[0].keys()], outcome === "upstream_status" ? [3] : []);
  assert.ok(!body.includes(canary));
}

function checkRequest(local) {
  assert.equal(local.calls.length, 1);
  assert.equal(local.received.length, 1);
  const [{ agent, options }] = local.calls;
  assert.equal(options.host, new URL(endpoint).hostname);
  assert.equal(Number(options.port), 443);
  assert.ok(agent instanceof Agent);
  assert.notEqual(agent, globalAgent);
  assert.equal(options.rejectUnauthorized, true);
  assert.equal(agent.options.proxyEnv, undefined);
  assert.ok(!JSON.stringify(options.headers ?? {}).includes(config.getAuthorization()));
  const [{ path, method, headers, body }] = local.received;
  assert.equal(path, "/otlp/v1/traces");
  assert.equal(method, "POST");
  assert.equal(headers.authorization, config.getAuthorization());
  assert.equal(headers["content-type"], "application/x-protobuf");
  assert.equal(Number(headers["content-length"]), body.length);
  assert.deepEqual(Object.keys(headers).sort(), ["authorization", "connection", "content-length", "content-type", "host"]);
}

test("the preview runtime sends exactly one projected trace after returning history", async (t) => {
  for (const key of ["HTTPS_PROXY", "HTTP_PROXY", "OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_HEADERS", "OTEL_EXPORTER_OTLP_TRACES_HEADERS", "OTEL_RESOURCE_ATTRIBUTES"]) {
    const previous = process.env[key];
    t.after(() => {
      if (previous === undefined) delete process.env[key];
      else process.env[key] = previous;
    });
    process.env[key] = key.endsWith("HEADERS") ? `x-ambient=${canary}` : "http://127.0.0.1:1";
  }
  const local = await receiver(t, (res) => res.end());
  const pending = [];
  let traceparent;
  const get = createHistoryGet({
    projects: [{ slug: "portfolio" }],
    lookup: (key) => ({
      ...inputs,
      VERCEL_GIT_COMMIT_REF: "feat/protected-trace-preview",
      OBSERVATORY_API_URL: "https://history.invalid",
      PORTFOLIO_SYNTHETIC_TRUSTED_ORIGIN: "https://history.invalid",
      PORTFOLIO_SYNTHETIC_CALLER_TOKEN: "a".repeat(64),
      PORTFOLIO_SYNTHETIC_UPSTREAM_TOKEN: "b".repeat(64),
    })[key],
    fetcher: async (_url, { headers }) => {
      traceparent = headers.traceparent;
      return new Response(null, { status: 503 });
    },
    afterResponse: (work) => pending.push(work),
  });
  const response = await get(new Request("https://preview.invalid/api/observatory/portfolio/history", {
    headers: { "x-portfolio-synthetic": "a".repeat(64), baggage: `visitor=${canary}` },
  }), { params: Promise.resolve({ slug: "portfolio" }) });
  assert.equal(response.status, 200);
  assert.deepEqual(await response.json(), { status: "unavailable", slug: "portfolio", history: null });
  assert.equal(local.calls.length, 0);
  assert.equal(pending.length, 1);
  await pending[0]();
  checkRequest(local);
  checkPayload(local.received[0].body, 503, "upstream_status", traceparent);
});

async function contaminatedSpans() {
  const spans = [];
  const provider = new TracerProvider({
    resource: resourceFromAttributes({ "service.name": "portfolio-app", "service.version": canary }, { schemaUrl: canary }),
    spanProcessors: [{
      onStart() {}, onEnd(span) { spans.push(span); },
      async forceFlush() {}, async shutdown() {},
    }],
  });
  const tracer = provider.getTracer("portfolio/history", canary, { schemaUrl: canary });
  const extras = { "http.request.method": "GET", "http.response.status_code": 200,
    "portfolio.history.outcome": "available", "url.full": canary };
  const root = tracer.startSpan(`GET ${route}`, { kind: SpanKind.SERVER, attributes: { ...extras, "http.route": route } }, ROOT_CONTEXT);
  const child = tracer.startSpan("GET", { kind: SpanKind.CLIENT, attributes: extras }, trace.setSpan(ROOT_CONTEXT, root));
  for (const span of [root, child]) {
    span.addEvent(canary, { credential: canary });
    span.addLink({ context: root.spanContext(), attributes: { credential: canary } });
    span.setStatus({ code: SpanStatusCode.ERROR, message: canary });
    span.end();
  }
  await provider.shutdown();
  return spans.map((span) => ({
    ...span,
    ended: span.ended,
    spanContext: () => ({ ...span.spanContext(), traceState: createTraceState(`vendor=${canary}`) }),
  }));
}

const sendBatch = (exporter, spans) => new Promise((resolve) => exporter.export(spans, resolve));
const failed = { code: ExportResultCode.FAILED };

test("projection removes unreviewed SDK fields and refuses unknown operations and forged configuration", async (t) => {
  const local = await receiver(t, (res) => res.end());
  const spans = await contaminatedSpans();
  const exporter = local.createExporter();
  t.after(() => exporter.shutdown());
  assert.throws(() => createPreviewOtlpExporterFactory({ ...config }), /^Error: invalid preview trace transport$/);
  for (const config of [{ status: "disabled" }, { status: "invalid", diagnostic: "invalid_token" }]) {
    assert.throws(() => createPreviewOtlpExporterFactory(config), /^Error: invalid preview trace transport$/);
  }
  for (const [index, overrides] of [
    [0, { name: canary }],
    [1, { attributes: { ...spans[1].attributes, "portfolio.history.outcome": canary } }],
    [1, { parentSpanContext: { ...spans[1].parentSpanContext, spanId: "f".repeat(16) } }],
  ]) {
    const invalid = spans.map((span, i) => i === index ? { ...span, ...overrides } : span);
    assert.deepEqual(await sendBatch(exporter, invalid), failed);
  }
  assert.equal(local.calls.length, 0);
  assert.deepEqual(await sendBatch(exporter, spans), { code: ExportResultCode.SUCCESS });
  checkRequest(local);
  checkPayload(local.received[0].body, 200, "available");
});

test("receiver and connection failures are redacted and never retried or redirected", async (t) => {
  const spans = await contaminatedSpans();
  const sink = await receiver(t, (res) => res.end());
  for (const [name, reply] of [
    ["redirect", (res) => res.writeHead(307, { location: sink.local + "/" + canary }).end()],
    ["rate limited", (res) => res.writeHead(429, { "retry-after": "0" }).end(canary)],
    ["collector unavailable", (res) => res.writeHead(503).end(canary)],
    ["partial rejection", (res) => res.end(Buffer.concat([
      Buffer.from([10, 4 + canary.length, 8, 1, 18, canary.length]), Buffer.from(canary),
    ]))],
    ["collector warning", (res) => res.end(Buffer.concat([
      Buffer.from([10, 2 + canary.length, 18, canary.length]), Buffer.from(canary),
    ]))],
    ["malformed response", (res) => res.end(Buffer.from([10, 255]))],
    ["oversized response", (res) => res.end(Buffer.alloc(4097))],
    ["socket reset", (res) => res.destroy(new Error(canary))],
  ]) {
    await t.test(name, async (t) => {
      const local = await receiver(t, reply);
      const exporter = local.createExporter();
      t.after(() => exporter.shutdown());
      assert.deepEqual(await sendBatch(exporter, spans), failed);
      checkRequest(local);
    });
  }
  assert.equal(sink.received.length, 0);
});

test("stalled requests time out and shutdown aborts an in-flight export", async (t) => {
  let arrived;
  const local = await receiver(t, () => arrived());
  const spans = await contaminatedSpans();
  const exporter = local.createExporter();
  try {
    const start = performance.now();
    arrived = () => {};
    assert.deepEqual(await sendBatch(exporter, spans), failed);
    assert.ok(performance.now() - start < 500);
    checkRequest(local);
  } finally {
    await exporter.shutdown();
  }

  const second = local.createExporter();
  const connected = new Promise((resolve) => { arrived = resolve; });
  const callback = t.mock.fn();
  second.export(spans, callback);
  await connected;
  assert.deepEqual(await sendBatch(second, spans), failed);
  await second.shutdown();
  assert.equal(callback.mock.callCount(), 1);
  assert.deepEqual(callback.mock.calls[0].arguments, [failed]);
  await second.shutdown();
  assert.deepEqual(await sendBatch(second, spans), failed);
  assert.equal(local.calls.length, 2);
});
