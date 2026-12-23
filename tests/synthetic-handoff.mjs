import assert from "node:assert/strict";
import { syntheticHistoryResponse } from "../lib/history-adapter.ts";
import { localTracing } from "./history-tracer.mjs";

const base = new URL(process.argv[2]);
assert.ok(base.protocol === "http:" && base.hostname === "127.0.0.1" && base.port);
const local = localTracing(base.origin);
const callerToken = "a".repeat(64);
const upstreamToken = "b".repeat(64);
try {
  for (const [caller, upstream] of [["invalid", upstreamToken], [callerToken, upstreamToken], [callerToken, "c".repeat(64)]]) {
    const request = new Request("https://site.invalid/api/observatory/portfolio/history", {
      headers: { "x-portfolio-synthetic": caller },
    });
    const response = await syntheticHistoryResponse(request, "portfolio", [{ slug: "portfolio" }], {
      binding: base.origin,
    }, {
      environment: "preview", trustedOrigin: base.origin, callerToken, upstreamToken: upstream,
      getTracer: () => local.tracing.tracer,
    });
    assert.deepEqual(await response.json(), { slug: "portfolio", status: "available", history: [] });
  }
} finally {
  await local.provider.shutdown();
}
