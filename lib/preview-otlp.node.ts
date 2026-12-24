import { Buffer } from "node:buffer";

const endpoint = "https://otlp-gateway-prod-us-west-0.grafana.net/otlp";

type EnabledPreviewOtlpConfig = Readonly<{
  status: "enabled";
  tracesUrl: string;
  getAuthorization: () => string;
}>;

const validated = new WeakSet<EnabledPreviewOtlpConfig>();

export function isValidatedPreviewOtlpConfig(config: PreviewOtlpConfig): config is EnabledPreviewOtlpConfig {
  return config.status === "enabled" && validated.has(config);
}

export type PreviewOtlpConfig =
  | { status: "disabled" }
  | {
      status: "invalid";
      diagnostic: "invalid_endpoint" | "invalid_instance_id" | "invalid_token";
    }
  | EnabledPreviewOtlpConfig;

export function parsePreviewOtlpConfig(
  lookup: (key: string) => string | undefined,
): PreviewOtlpConfig {
  if (lookup("VERCEL_ENV") !== "preview" || lookup("PORTFOLIO_PREVIEW_TRACES") !== "enabled") {
    return { status: "disabled" };
  }

  if (lookup("PORTFOLIO_OTLP_ENDPOINT") !== endpoint) {
    return { status: "invalid", diagnostic: "invalid_endpoint" };
  }

  const instanceId = lookup("PORTFOLIO_OTLP_INSTANCE_ID");
  if (!instanceId || instanceId.length > 20 || instanceId.startsWith("0") || /[^0-9]/.test(instanceId)) {
    return { status: "invalid", diagnostic: "invalid_instance_id" };
  }

  const token = lookup("PORTFOLIO_OTLP_TOKEN");
  if (!token || token.length > 4096 || /[^!-~]/.test(token)) {
    return { status: "invalid", diagnostic: "invalid_token" };
  }

  const config = Object.freeze({
    status: "enabled",
    tracesUrl: `${endpoint}/v1/traces`,
    // Keep credentials in the closure so formatting the config cannot expose them.
    getAuthorization: () => `Basic ${Buffer.from(`${instanceId}:${token}`, "ascii").toString("base64")}`,
  } as const);
  validated.add(config);
  return config;
}
