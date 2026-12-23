import { observatory } from "../../../../../lib/observatory.ts";
import { createHistoryGet } from "../../../../../lib/history-route.node.ts";

export const dynamic = "force-dynamic";
export const runtime = "nodejs";

export const GET = createHistoryGet({
  projects: observatory.projects,
  readBinding: () => ({
    binding: process.env.OBSERVATORY_API_URL,
    localPort: process.env.OBSERVATORY_API_PORT,
  }),
});
