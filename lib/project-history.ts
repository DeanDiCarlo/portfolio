import { z } from "zod";

const slugSchema = z.string().regex(/^[a-z0-9]+(-[a-z0-9]+)*$/);
const entry = z.strictObject({
  sourceRevision: z.string().regex(/^[0-9a-f]{40}$/),
  importedAt: z.iso.datetime().regex(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d{1,9})?Z$/),
  stage: z.enum(["Completed Study", "In Staging", "Local MVP", "Discovery", "Archived", "Discontinued", "In development"]),
  scopeVersion: z.int().positive().max(2_147_483_647).nullable(),
  completion: z.int().min(0).max(100).nullable(),
  frozen: z.boolean(),
}).refine((row) => row.scopeVersion !== null || row.completion === null);

const response = z.discriminatedUnion("status", [
  z.strictObject({ slug: slugSchema, status: z.literal("unavailable"), history: z.null() }),
  z.strictObject({ slug: slugSchema, status: z.literal("available"), history: z.array(entry).max(50) }),
]);

export type HistoryEntry = z.infer<typeof entry>;
export type SnapshotSummary = Pick<HistoryEntry, "stage" | "scopeVersion" | "completion" | "frozen">;

function timestampKey(timestamp: string) {
  const [seconds, fraction = ""] = timestamp.slice(0, -1).split(".");
  return `${seconds}.${fraction.padEnd(9, "0")}`;
}

export function parseHistory(data: unknown, slug: string) {
  const parsed = response.safeParse(data);
  if (!parsed.success || parsed.data.slug !== slug) return null;

  const revisions = new Set<string>();
  let previousTime = "";
  let previousRevision = "";
  for (const row of parsed.data.history ?? []) {
    const time = timestampKey(row.importedAt);
    if (revisions.has(row.sourceRevision) || (previousTime &&
      (time > previousTime || (time === previousTime && row.sourceRevision > previousRevision)))) return null;
    revisions.add(row.sourceRevision);
    previousTime = time;
    previousRevision = row.sourceRevision;
  }
  return parsed.data;
}

export function differsFromSnapshot(entry: HistoryEntry, current: SnapshotSummary) {
  return entry.scopeVersion !== current.scopeVersion || entry.stage !== current.stage ||
    entry.completion !== current.completion || entry.frozen !== current.frozen;
}

export function apiPort(value: string | undefined) {
  if (!value || !/^[0-9]+$/.test(value)) return null;
  const port = Number(value);
  return port >= 1 && port <= 65535 ? port : null;
}

export function isJSON(response: Response) {
  return response.headers.get("content-type")?.split(";", 1)[0].trim().toLowerCase() === "application/json";
}
