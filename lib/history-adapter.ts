import { timingSafeEqual } from "node:crypto";
import { ROOT_CONTEXT, SpanKind, SpanStatusCode, defaultTextMapSetter, trace, type Tracer } from "@opentelemetry/api";
import { W3CTraceContextPropagator } from "@opentelemetry/core";
import { historyURL, isJSON, parseHistory } from "./project-history.ts";

const headers = { "Cache-Control": "no-store" };
const route = "/api/observatory/[slug]/history";
const syntheticSlug = "portfolio";
const syntheticPath = "/api/observatory/portfolio/history";
const callerHeader = "x-portfolio-synthetic";
const upstreamHeader = "x-portfolio-synthetic-upstream";

type Options = {
  binding?: string;
  localPort?: string;
  tracing?: { tracer: Tracer; trustedOrigin: string };
  fetcher?: typeof fetch;
};

export type SyntheticHistoryConfig = {
  environment: string;
  trustedOrigin: string;
  callerToken: string;
  upstreamToken: string;
  getTracer: () => Tracer | undefined | Promise<Tracer | undefined>;
};

function validToken(value: unknown): value is string {
  return typeof value === "string" && value.length === 64 && /^[0-9a-f]+$/.test(value);
}

export async function syntheticHistoryResponse(
  request: Request,
  slug: string,
  projects: readonly { slug: string }[],
  options: Omit<Options, "tracing">,
  config?: SyntheticHistoryConfig,
) {
  const { binding, localPort, fetcher } = options;
  const ordinary = { binding, localPort, fetcher };
  if (config?.environment !== "preview" || request.method !== "GET" ||
      slug !== syntheticSlug || !projects.some((entry) => entry.slug === slug) || !binding) {
    return historyResponse(request, slug, projects, ordinary);
  }

  const inbound = new URL(request.url);
  const destination = historyURL(slug, binding, undefined);
  const { trustedOrigin, callerToken, upstreamToken } = config;
  const token = request.headers.get(callerHeader);
  if (inbound.href !== inbound.origin + syntheticPath ||
      !destination || destination.origin !== trustedOrigin ||
      destination.pathname !== "/api/v1/projects/portfolio/history" ||
      !validToken(callerToken) || !validToken(upstreamToken) || callerToken === upstreamToken ||
      !validToken(token) || !timingSafeEqual(Buffer.from(token, "hex"), Buffer.from(callerToken, "hex"))) {
    return historyResponse(request, slug, projects, ordinary);
  }

  let tracer: Tracer | undefined;
  try {
    tracer = await config.getTracer();
  } catch {
    // A tracer startup failure leaves the history read on its normal path.
  }
  return readHistory(request, slug, projects, {
    ...ordinary,
    tracing: tracer ? { tracer, trustedOrigin } : undefined,
  }, upstreamToken);
}

// Keep telemetry failures separate from fetch errors. Never retry the product request.
function observe<T>(operation: () => T): T | undefined {
  try {
    return operation();
  } catch {
    return undefined;
  }
}

export function historyResponse(request: Request, slug: string, projects: readonly { slug: string }[], options: Options) {
  return readHistory(request, slug, projects, options);
}

async function readHistory(
  request: Request,
  slug: string,
  projects: readonly { slug: string }[],
  options: Options,
  upstreamToken?: string,
) {
  const { tracing } = options;
  const method = request.method === "HEAD" ? "HEAD" : "GET";
  const server = tracing ? observe(() => tracing.tracer.startSpan(`${method} ${route}`, {
    kind: SpanKind.SERVER,
    attributes: { "http.route": route, "http.request.method": method },
  }, ROOT_CONTEXT)) : undefined;
  let outcome = "unknown_project";
  let status = 404;
  try {
    const project = projects.find((entry) => entry.slug === slug);
    if (!project) {
      return Response.json({ error: { code: "project_not_found", message: "Project not found" } }, { status, headers });
    }

    status = 200;
    outcome = "no_binding";
    const fallback = { slug, status: "unavailable", history: null };
    const url = historyURL(project.slug, options.binding, options.localPort);
    if (!url) return Response.json(fallback, { headers });

    const timeout = AbortSignal.timeout(2500);
    const signal = AbortSignal.any([request.signal, timeout]);
    const outbound: Record<string, string> = { Accept: "application/json" };
    const client = tracing && server ? observe(() => tracing.tracer.startSpan("GET", {
      kind: SpanKind.CLIENT,
      attributes: { "http.request.method": "GET" },
    }, trace.setSpan(ROOT_CONTEXT, server))) : undefined;
    if (client && url.origin === tracing?.trustedOrigin) {
      const parent = observe(() => {
        const carrier: Record<string, string> = {};
        new W3CTraceContextPropagator().inject(trace.setSpan(ROOT_CONTEXT, client), carrier, defaultTextMapSetter);
        return carrier.traceparent;
      });
      if (parent) {
        outbound.traceparent = parent;
        if (upstreamToken) outbound[upstreamHeader] = upstreamToken;
      }
    }

    outcome = "upstream_unreachable";
    let upstreamStatus: number | undefined;
    try {
      const upstream = await (options.fetcher ?? fetch)(url, {
        cache: "no-store", redirect: "error", headers: outbound, signal,
      });
      upstreamStatus = upstream.status;
      outcome = "upstream_status";
      if (upstreamStatus === 200) {
        outcome = "invalid_response";
        if (isJSON(upstream)) {
          const parsed = parseHistory(await upstream.json(), slug);
          if (parsed) {
            outcome = parsed.status;
            return Response.json(parsed, { headers });
          }
        }
      }
    } catch {
      if (signal.aborted) {
        outcome = request.signal.aborted && signal.reason === request.signal.reason ? "canceled" : "timeout";
      }
    } finally {
      if (client) observe(() => {
        try {
          if (upstreamStatus !== undefined) client.setAttribute("http.response.status_code", upstreamStatus);
          client.setAttribute("portfolio.history.outcome", outcome);
          if (outcome !== "available" && outcome !== "unavailable") client.setStatus({ code: SpanStatusCode.ERROR });
        } finally {
          client.end();
        }
      });
    }
    return Response.json(fallback, { headers });
  } finally {
    if (server) observe(() => {
      try {
        server.setAttributes({ "http.response.status_code": status, "portfolio.history.outcome": outcome });
      } finally {
        server.end();
      }
    });
  }
}
