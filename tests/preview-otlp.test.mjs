import assert from "node:assert/strict";
import { Buffer } from "node:buffer";
import test from "node:test";
import { inspect } from "node:util";
import { parsePreviewOtlpConfig } from "../lib/preview-otlp.node.ts";

const endpoint = "https://otlp-gateway-prod-us-west-0.grafana.net/otlp";
const defaults = {
  VERCEL_ENV: "preview",
  PORTFOLIO_PREVIEW_TRACES: "enabled",
  PORTFOLIO_OTLP_ENDPOINT: endpoint,
  PORTFOLIO_OTLP_INSTANCE_ID: "12345678901234567890",
  PORTFOLIO_OTLP_TOKEN: "synthetic-preview-token:!",
};

test("disabled configurations only consult the preview gates", () => {
  for (const overrides of [
    { VERCEL_ENV: undefined },
    { VERCEL_ENV: "production" },
    { VERCEL_ENV: "Preview" },
    { VERCEL_ENV: "preview " },
    { PORTFOLIO_PREVIEW_TRACES: undefined },
    { PORTFOLIO_PREVIEW_TRACES: "true" },
    { PORTFOLIO_PREVIEW_TRACES: "enabled\n" },
  ]) {
    const values = { ...defaults, ...overrides };
    const result = parsePreviewOtlpConfig((key) => {
      assert.ok(key === "VERCEL_ENV" || key === "PORTFOLIO_PREVIEW_TRACES");
      return values[key];
    });
    assert.deepEqual(result, { status: "disabled" });
  }
});

test("malformed inputs return fixed diagnostics", () => {
  for (const [key, diagnostic, invalidValues] of [
    ["PORTFOLIO_OTLP_ENDPOINT", "invalid_endpoint", [
      undefined, "", endpoint + "/", endpoint + "?x=synthetic", endpoint + "#synthetic",
      endpoint + "/v1/traces", endpoint.replace("https:", "http:"),
      endpoint.replace("grafana.net", "grafana.net:443"), ` ${endpoint}`,
      "https://synthetic@otlp-gateway-prod-us-west-0.grafana.net/otlp",
      "https://synthetic.invalid/otlp",
    ]],
    ["PORTFOLIO_OTLP_INSTANCE_ID", "invalid_instance_id", [
      undefined, "", "0", "012", "+12", "1e2", "12\n", "12 ", "１２", "1".repeat(21),
    ]],
    ["PORTFOLIO_OTLP_TOKEN", "invalid_token", [
      undefined, "", "synthetic token", "synthetic\t", "synthetic\r", "synthetic\n",
      "synthetic\x00", "synthetic\x7f", "syntheticé", "!".repeat(4097),
    ]],
  ]) {
    for (const value of invalidValues) {
      const values = { ...defaults, [key]: value };
      assert.deepEqual(parsePreviewOtlpConfig((name) => values[name]), {
        status: "invalid", diagnostic,
      });
    }
  }
});

test("valid config exposes only the pinned trace URL and on-demand authorization", () => {
  const config = parsePreviewOtlpConfig((key) => {
    assert.ok(Object.hasOwn(defaults, key), `Unexpected lookup: ${key}`);
    return defaults[key];
  });
  assert.equal(config.status, "enabled");
  assert.equal(config.tracesUrl, endpoint + "/v1/traces");

  const authorization = config.getAuthorization();
  const credentials = `${defaults.PORTFOLIO_OTLP_INSTANCE_ID}:${defaults.PORTFOLIO_OTLP_TOKEN}`;
  assert.equal(authorization, `Basic ${Buffer.from(credentials).toString("base64")}`);
  assert.deepEqual(JSON.parse(JSON.stringify(config)), {
    status: "enabled", tracesUrl: endpoint + "/v1/traces",
  });
  for (const formatted of [inspect(config), inspect(config, { showHidden: true }), String(config)]) {
    for (const secret of [defaults.PORTFOLIO_OTLP_INSTANCE_ID, defaults.PORTFOLIO_OTLP_TOKEN, authorization.slice(6)]) {
      assert.ok(!formatted.includes(secret));
    }
  }
});

test("accepts minimum and maximum credential lengths and visible ASCII boundaries", () => {
  for (const token of ["!", "~".repeat(4096)]) {
    const values = { ...defaults, PORTFOLIO_OTLP_INSTANCE_ID: "1", PORTFOLIO_OTLP_TOKEN: token };
    assert.equal(parsePreviewOtlpConfig((key) => values[key]).status, "enabled");
  }
});
