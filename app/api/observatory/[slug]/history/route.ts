import { observatory } from "@/lib/observatory";
import { apiPort, isJSON, parseHistory } from "@/lib/project-history";

export const dynamic = "force-dynamic";

const headers = { "Cache-Control": "no-store" };

export async function GET(request: Request, { params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  const project = observatory.projects.find((entry) => entry.slug === slug);
  if (!project) {
    return Response.json({ error: { code: "project_not_found", message: "Project not found" } }, { status: 404, headers });
  }

  const fallback = { slug, status: "unavailable", history: null };
  const port = apiPort(process.env.OBSERVATORY_API_PORT);
  if (port !== null) {
    try {
      const upstream = await fetch(`http://127.0.0.1:${port}/api/v1/projects/${project.slug}/history`, {
        cache: "no-store",
        redirect: "error",
        headers: { Accept: "application/json" },
        signal: AbortSignal.any([request.signal, AbortSignal.timeout(2500)]),
      });
      if (upstream.status === 200 && isJSON(upstream)) {
        const parsed = parseHistory(await upstream.json(), slug);
        if (parsed) return Response.json(parsed, { headers });
      }
    } catch {
      return Response.json(fallback, { headers });
    }
  }
  return Response.json(fallback, { headers });
}
