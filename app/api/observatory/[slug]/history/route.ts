import { after } from "next/server.js";
import { observatory } from "../../../../../lib/observatory.ts";
import { createHistoryGet } from "../../../../../lib/history-route.node.ts";

export const dynamic = "force-dynamic";
export const runtime = "nodejs";

export const GET = createHistoryGet({
  projects: observatory.projects,
  lookup: (key) => process.env[key],
  afterResponse: after,
});
