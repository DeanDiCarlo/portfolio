import { syntheticHistoryResponse, type SyntheticHistoryConfig } from "./history-adapter.ts";
import { createPreviewTraceRuntime } from "./history-preview.node.ts";

type RouteOptions = {
  projects: readonly { slug: string }[];
  readBinding: () => { binding?: string; localPort?: string };
  fetcher?: typeof fetch;
  preview?: Omit<SyntheticHistoryConfig, "getTracer"> & {
    afterResponse: (work: () => Promise<void>) => void;
    createExporter: Parameters<typeof createPreviewTraceRuntime>[0];
  };
};

export function createHistoryGet({ projects, readBinding, fetcher, preview }: RouteOptions) {
  const open = preview && createPreviewTraceRuntime(preview.createExporter);

  return async function GET(request: Request, { params }: { params: Promise<{ slug: string }> }) {
    const { slug } = await params;
    let traceSession: Awaited<ReturnType<NonNullable<typeof open>>>;
    try {
      return await syntheticHistoryResponse(request, slug, projects, { ...readBinding(), fetcher },
        preview && open ? {
          ...preview,
          async getTracer() {
            traceSession = await open();
            return traceSession?.tracer;
          },
        } : undefined);
    } finally {
      if (traceSession && preview) {
        const session = traceSession;
        try {
          preview.afterResponse(() => session.finish());
        } catch {
          // Registration failed. Release resources without exporting or delaying the read.
          void session.finish(false);
        }
      }
    }
  };
}
