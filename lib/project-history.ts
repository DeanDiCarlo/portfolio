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

// Node 24 Fetch rejects these HTTP ports before connecting (https://fetch.spec.whatwg.org/#port-blocking).
const blockedPorts = new Set([
  1, 7, 9, 11, 13, 15, 17, 19, 20, 21, 22, 23, 25, 37, 42, 43, 53, 69, 77, 79, 87, 95,
  101, 102, 103, 104, 109, 110, 111, 113, 115, 117, 119, 123, 135, 137, 139, 143, 161, 179,
  389, 427, 465, 512, 513, 514, 515, 526, 530, 531, 532, 540, 548, 554, 556, 563, 587, 601,
  636, 989, 990, 993, 995, 1719, 1720, 1723, 2049, 3659, 4045, 4190, 5060, 5061, 6000, 6566,
  6665, 6666, 6667, 6668, 6669, 6679, 6697, 10080,
]);

export function apiPort(value: string | undefined) {
  if (!value || !/^[0-9]+$/.test(value)) return null;
  const port = Number(value);
  return port >= 1 && port <= 65535 && !blockedPorts.has(port) ? port : null;
}

export function historyURL(slug: string, binding: string | undefined, localPort: string | undefined) {
  if (!slugSchema.safeParse(slug).success) return null;
  const port = binding === undefined ? apiPort(localPort) : null;
  const base = binding ?? (port === null ? undefined : `http://127.0.0.1:${port}/`);
  if (!base || !URL.canParse(base)) return null;
  const url = new URL(base);
  if (!["http:", "https:"].includes(url.protocol) || url.username || url.password || url.search || url.hash) return null;
  if (!url.pathname.endsWith("/")) url.pathname += "/";
  return new URL(`api/v1/projects/${slug}/history`, url);
}

export function isJSON(response: Response) {
  return response.headers.get("content-type")?.split(";", 1)[0].trim().toLowerCase() === "application/json";
}
