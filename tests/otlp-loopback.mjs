import assert from "node:assert/strict";
import { ExportResultCode } from "@opentelemetry/core";
import { OTLPTraceExporter } from "@opentelemetry/exporter-trace-otlp-proto";
import { resourceFromAttributes } from "@opentelemetry/resources";
import { AlwaysOnSampler, BatchSpanProcessor, TracerProvider } from "@opentelemetry/sdk-trace";
import { historyResponse } from "../lib/history-adapter.ts";

function loopback(value) {
  const url = new URL(value);
  assert.ok(url.protocol === "http:" && url.hostname === "127.0.0.1" && url.port && url.href === `${url.origin}/`);
  return url.origin;
}

async function main() {
  assert.ok(!Object.keys(process.env).some((key) => /^OTEL_|_PROXY$/i.test(key)));
  const binding = loopback(process.argv[2]);
  const receiver = loopback(process.argv[3]);
  const expectRejection = process.argv[4] === "true";
  const transport = new OTLPTraceExporter({ url: `${receiver}/v1/traces`, timeoutMillis: 750, concurrencyLimit: 1 });
  const rejection = new Error("trace export rejected");
  const failure = new Error("trace export failed");
  let exportError;
  const exporter = {
    export(spans, callback) {
      transport.export(spans, (result) => {
        exportError = result.code === ExportResultCode.SUCCESS ? null : result.error?.code === 400 ? rejection : failure;
        callback(exportError ? { code: result.code, error: exportError } : result);
      });
    },
    shutdown: () => transport.shutdown(),
  };
  const provider = new TracerProvider({
    resource: resourceFromAttributes({ "service.name": "portfolio-app" }),
    sampler: new AlwaysOnSampler(),
    spanProcessors: [new BatchSpanProcessor({
      exporter, maxQueueSize: 256, maxExportBatchSize: 64, scheduledDelayMillis: 200, exportTimeoutMillis: 1000,
    })],
  });
  try {
    const request = new Request("https://site.invalid/synthetic-private?query=synthetic-private", {
      headers: { authorization: "synthetic-private", baggage: "key=synthetic-private" },
    });
    const response = await historyResponse(request, "zeta", [{ slug: "zeta" }], {
      binding, tracing: { tracer: provider.getTracer("portfolio/history"), trustedOrigin: binding },
    });
    assert.equal(response.status, 200);
    assert.equal(response.headers.get("cache-control"), "no-store");
    assert.deepEqual(await response.json(), { slug: "zeta", status: "unavailable", history: null });
  } finally {
    try {
      await provider.shutdown();
    } catch (error) {
      await transport.shutdown();
      if (!expectRejection || error !== rejection) throw error;
    }
  }
  assert.equal(exportError, expectRejection ? rejection : null);
}

try {
  await main();
} catch {
  process.exitCode = 1;
}
