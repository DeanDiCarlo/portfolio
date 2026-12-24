import { Buffer } from "node:buffer";
import { Agent, request } from "node:https";
import { performance } from "node:perf_hooks";
import { SpanKind, SpanStatusCode, TraceFlags, isSpanContextValid, type HrTime } from "@opentelemetry/api";
import { ExportResultCode } from "@opentelemetry/core";
import { ProtobufTraceSerializer } from "@opentelemetry/otlp-transformer";
import { resourceFromAttributes } from "@opentelemetry/resources";
import type { ReadableSpan, SpanExporter } from "@opentelemetry/sdk-trace";
import { isValidatedPreviewOtlpConfig, type PreviewOtlpConfig } from "./preview-otlp.node.ts";

// Leave time for cleanup within the history runtime's 250 ms budget.
const timeoutMs = 225;
const maxResponseBytes = 4096;
const route = "/api/observatory/[slug]/history";
const outcomes = new Set([
  "available", "unavailable", "upstream_unreachable", "upstream_status",
  "invalid_response", "canceled", "timeout", "no_binding",
]);
const protobuf = "application/x-protobuf";

const resource = resourceFromAttributes({ "service.name": "portfolio-app" });
const instrumentationScope = { name: "portfolio/history" };

function validTime([seconds, nanos]: HrTime) {
  return Number.isSafeInteger(seconds) && seconds > 0 && seconds <= 18_446_744_072 &&
    Number.isInteger(nanos) && nanos >= 0 && nanos < 1e9;
}

function projectSpan(span: ReadableSpan): ReadableSpan | undefined {
  const server = span.kind === SpanKind.SERVER && span.name === `GET ${route}`;
  const client = span.kind === SpanKind.CLIENT && span.name === "GET";
  if ((!server && !client) || span.resource.attributes["service.name"] !== "portfolio-app" ||
      span.instrumentationScope.name !== "portfolio/history" || !span.ended) return;

  const { traceId, spanId, traceFlags } = span.spanContext();
  const context = { traceId, spanId, traceFlags: TraceFlags.SAMPLED };
  if (traceFlags !== TraceFlags.SAMPLED || !isSpanContextValid(context) ||
      !/^[a-f0-9]{32}$/.test(traceId) || !/^[a-f0-9]{16}$/.test(spanId)) return;

  const startTime: HrTime = [...span.startTime];
  const endTime: HrTime = [...span.endTime];
  if (!validTime(startTime) || !validTime(endTime) || endTime[0] < startTime[0] ||
      (endTime[0] === startTime[0] && endTime[1] < startTime[1])) return;

  const outcome = span.attributes["portfolio.history.outcome"];
  const status = span.attributes["http.response.status_code"];
  if (span.attributes["http.request.method"] !== "GET" ||
      (server && (span.attributes["http.route"] !== route || status !== 200)) ||
      typeof outcome !== "string" || !outcomes.has(outcome) ||
      (status !== undefined && (typeof status !== "number" || !Number.isInteger(status) || status < 100 || status > 599))) return;

  const parent = span.parentSpanContext;
  if (server ? parent !== undefined : !parent || parent.traceId !== traceId || parent.isRemote ||
      parent.spanId === spanId || !/^[a-f0-9]{16}$/.test(parent.spanId) || !isSpanContextValid(parent)) return;

  // Construct the encoder input from scratch so arbitrary SDK metadata cannot leave the process.
  return {
    name: server ? `GET ${route}` : "GET",
    kind: server ? SpanKind.SERVER : SpanKind.CLIENT,
    spanContext: () => context,
    parentSpanContext: parent && { traceId, spanId: parent.spanId, traceFlags: TraceFlags.SAMPLED, isRemote: false },
    startTime,
    endTime,
    attributes: {
      "http.request.method": "GET",
      ...(server && { "http.route": route }),
      ...(status !== undefined && { "http.response.status_code": status }),
      "portfolio.history.outcome": outcome,
    },
    status: { code: client && outcome !== "available" && outcome !== "unavailable"
      ? SpanStatusCode.ERROR : SpanStatusCode.UNSET },
    duration: [0, 0], // OTLP encodes start and end times.
    ended: true,
    resource,
    instrumentationScope,
    events: [],
    links: [],
    droppedAttributesCount: 0,
    droppedEventsCount: 0,
    droppedLinksCount: 0,
  };
}

function encode(spans: ReadableSpan[]) {
  if (spans.length < 1 || spans.length > 2) return;
  const server = spans.find((span) => span.kind === SpanKind.SERVER);
  if (!server) return;
  const root = projectSpan(server);
  if (!root) return;
  if (spans.length === 1) return ProtobufTraceSerializer.serializeRequest([root]);

  const client = spans.find((span) => span.kind === SpanKind.CLIENT);
  if (!client) return;
  const child = projectSpan(client);
  if (!child || child.parentSpanContext?.spanId !== root.spanContext().spanId ||
      child.parentSpanContext.traceId !== root.spanContext().traceId) return;
  return ProtobufTraceSerializer.serializeRequest([root, child]);
}

export function createPreviewOtlpExporterFactory(config: PreviewOtlpConfig): () => SpanExporter {
  if (!isValidatedPreviewOtlpConfig(config)) throw new Error("invalid preview trace transport");

  return () => {
    // A private agent avoids Node's proxy-configured global agent.
    const agent = new Agent({ keepAlive: false, rejectUnauthorized: true });
    let cancel: (() => void) | undefined;
    let closed = false;

    return {
      export(spans, callback) {
        if (closed || cancel) {
          callback({ code: ExportResultCode.FAILED });
          return;
        }

        const deadline = performance.now() + timeoutMs;
        let outbound: ReturnType<typeof request> | undefined;
        let timer: ReturnType<typeof setTimeout> | undefined;
        let done = false;
        const finish = (code: ExportResultCode) => {
          if (done) return;
          done = true;
          clearTimeout(timer);
          cancel = undefined;
          outbound?.destroy();
          callback({ code: performance.now() < deadline ? code : ExportResultCode.FAILED });
        };
        const fail = () => finish(ExportResultCode.FAILED);
        cancel = fail;

        try {
          const body = encode(spans);
          const remaining = deadline - performance.now();
          if (!body || remaining <= 0) return fail();
          timer = setTimeout(fail, remaining);
          outbound = request(config.tracesUrl, {
            agent,
            method: "POST",
            headers: {
              "content-type": protobuf,
              "content-length": body.byteLength,
            },
          }, (response) => {
            response.on("error", fail);
            response.on("close", fail);
            if (response.statusCode !== 200) return fail();

            const chunks: Buffer[] = [];
            let bytes = 0;
            response.on("data", (chunk: Buffer) => {
              if (done) return;
              bytes += chunk.length;
              if (bytes > maxResponseBytes) return fail();
              chunks.push(chunk);
            });
            response.on("end", () => {
              if (done) return;
              try {
                const { partialSuccess } = ProtobufTraceSerializer.deserializeResponse(Buffer.concat(chunks, bytes));
                if (partialSuccess?.rejectedSpans || partialSuccess?.errorMessage) return fail();
              } catch {
                return fail();
              }
              finish(ExportResultCode.SUCCESS);
            });
          });
          outbound.on("error", fail);
          // Keep authorization out of the connection options used in Node debug output.
          outbound.setHeader("authorization", config.getAuthorization());
          outbound.end(body);
        } catch {
          fail();
        }
      },
      async shutdown() {
        closed = true;
        try {
          cancel?.();
        } finally {
          agent.destroy();
        }
      },
    };
  };
}
