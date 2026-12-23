import type { ReadableSpan, SpanExporter } from "@opentelemetry/sdk-trace";

const maxActiveTraces = 4;
const maxSpans = 2;
const exportBudgetMs = 250;

type ExporterFactory = () => SpanExporter;

export function createPreviewTraceRuntime(createExporter: ExporterFactory) {
  let active = 0;

  return async function open() {
    if (active >= maxActiveTraces) return;
    active++;
    try {
      const [{ TracerProvider, AlwaysOnSampler }, { resourceFromAttributes }] = await Promise.all([
        import("@opentelemetry/sdk-trace"),
        import("@opentelemetry/resources"),
      ]);
      const spans: ReadableSpan[] = [];
      const provider = new TracerProvider({
        resource: resourceFromAttributes({ "service.name": "portfolio-app" }),
        sampler: new AlwaysOnSampler(),
        spanProcessors: [{
          onStart() {},
          onEnd(span) {
            if (spans.length < maxSpans) spans.push(span);
          },
          async forceFlush() {},
          async shutdown() {},
        }],
      });
      const tracer = provider.getTracer("portfolio/history");
      const exporter = createExporter();
      return {
        tracer,
        async finish(send = true) {
          let timer: ReturnType<typeof setTimeout> | undefined;
          const deadline = new Promise<void>((resolve) => {
            timer = setTimeout(resolve, exportBudgetMs);
          });
          const exported = new Promise<void>((resolve) => {
            if (!send || !spans.length) return resolve();
            // Treat a thrown or reported export failure as a completed attempt.
            try {
              Promise.resolve(exporter.export(spans.splice(0), () => resolve())).catch(() => resolve());
            } catch {
              resolve();
            }
          });
          const stopped = Promise.race([exported, deadline]).then(async () => {
            await Promise.allSettled([provider.shutdown(), Promise.resolve().then(() => exporter.shutdown())]);
          });

          // A stuck exporter keeps its slot until it settles. Later requests
          // fall back to ordinary history if all slots are occupied.
          const cleaned = Promise.allSettled([exported, stopped]).then(() => { active--; });
          try {
            await Promise.race([cleaned, deadline]);
          } finally {
            clearTimeout(timer);
          }
        },
      };
    } catch {
      active--;
      return undefined;
    }
  };
}
