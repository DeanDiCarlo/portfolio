import { syntheticHistoryResponse, type SyntheticHistoryConfig } from "./history-adapter.ts";
import { createPreviewTraceRuntime } from "./history-preview.node.ts";
import { createPreviewOtlpExporterFactory } from "./preview-otlp-exporter.node.ts";
import { parsePreviewOtlpConfig } from "./preview-otlp.node.ts";

type RouteOptions = {
  projects: readonly { slug: string }[];
  lookup: (key: string) => string | undefined;
  afterResponse: (work: () => Promise<void>) => void;
  fetcher?: typeof fetch;
  exporterFactory?: typeof createPreviewOtlpExporterFactory;
};

function readSyntheticConfig(lookup: RouteOptions["lookup"]): Omit<SyntheticHistoryConfig, "getTracer"> | undefined {
  if (lookup("VERCEL_ENV") !== "preview" ||
      lookup("VERCEL_GIT_COMMIT_REF") !== "feat/protected-trace-preview" ||
      lookup("PORTFOLIO_PREVIEW_TRACES") !== "enabled") return;

  const trustedOrigin = lookup("PORTFOLIO_SYNTHETIC_TRUSTED_ORIGIN");
  const callerToken = lookup("PORTFOLIO_SYNTHETIC_CALLER_TOKEN");
  const upstreamToken = lookup("PORTFOLIO_SYNTHETIC_UPSTREAM_TOKEN");
  if (!trustedOrigin || !callerToken || !upstreamToken) return;

  return { environment: "preview", trustedOrigin, callerToken, upstreamToken };
}

export function createHistoryGet({
  projects, lookup, afterResponse, fetcher, exporterFactory = createPreviewOtlpExporterFactory,
}: RouteOptions) {
  const open = createPreviewTraceRuntime();

  return async function GET(request: Request, { params }: { params: Promise<{ slug: string }> }) {
    const { slug } = await params;
    const binding = lookup("OBSERVATORY_API_URL");
    const localPort = lookup("OBSERVATORY_API_PORT");
    const preview = binding ? readSyntheticConfig(lookup) : undefined;
    let traceSession: Awaited<ReturnType<typeof open>>;
    try {
      return await syntheticHistoryResponse(request, slug, projects, { binding, localPort, fetcher },
        preview ? {
          ...preview,
          async getTracer() {
            const transport = parsePreviewOtlpConfig(lookup);
            if (transport.status !== "enabled") return;
            traceSession = await open(() => exporterFactory(transport)());
            return traceSession?.tracer;
          },
        } : undefined);
    } finally {
      if (traceSession) {
        const session = traceSession;
        try {
          afterResponse(() => session.finish());
        } catch {
          // Registration failed. Release resources without exporting or delaying the read.
          void session.finish(false);
        }
      }
    }
  };
}
