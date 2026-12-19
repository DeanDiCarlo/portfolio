import { observatory } from "@/lib/observatory";
import { historyResponse } from "@/lib/history-adapter";

export const dynamic = "force-dynamic";

export async function GET(request: Request, { params }: { params: Promise<{ slug: string }> }) {
  const { slug } = await params;
  return historyResponse(request, slug, observatory.projects, {
    binding: process.env.OBSERVATORY_API_URL,
    localPort: process.env.OBSERVATORY_API_PORT,
  });
}
