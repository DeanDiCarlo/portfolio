import { ROOT_CONTEXT, SpanKind, SpanStatusCode, defaultTextMapSetter, trace, type Tracer } from "@opentelemetry/api";
import { W3CTraceContextPropagator } from "@opentelemetry/core";
import { historyURL, isJSON, parseHistory } from "./project-history.ts";

const headers = { "Cache-Control": "no-store" };
const route = "/api/observatory/[slug]/history";

type Options = {
  binding?: string;
  localPort?: string;
  tracing?: { tracer: Tracer; trustedOrigin: string };
  fetcher?: typeof fetch;
};

// Keep telemetry failures separate from fetch errors. Never retry the product request.
function observe<T>(operation: () => T): T | undefined {
  try {
    return operation();
  } catch {
    return undefined;
  }
}

export async function historyResponse(request: Request, slug: string, projects: readonly { slug: string }[], options: Options) {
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
      if (parent) outbound.traceparent = parent;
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
