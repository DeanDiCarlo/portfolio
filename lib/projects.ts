import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import matter from "gray-matter";
import { z } from "zod";

const stage = z.enum(["Completed Study", "In Staging", "Local MVP", "Discovery", "Archived", "Discontinued"]);
const text = z.string().trim().min(1);

const milestone = z.strictObject({
  name: text,
  status: z.enum(["complete", "in-progress", "pending", "blocked"]),
  evidence: text.optional(),
  weight: z.number().int().positive().max(100).optional(),
}).refine(({ status, evidence }) => status !== "complete" || evidence, {
  path: ["evidence"], message: "A complete milestone needs public evidence",
});

const progress = z.strictObject({
  scope: text,
  version: z.number().int().positive(),
  reviewed: z.boolean(),
  milestones: z.array(milestone),
  reason: text.optional(),
}).refine(({ version, reason }) => version === 1 || reason, {
  path: ["reason"], message: "A new scope version needs a reason",
}).refine(({ reviewed, milestones }) => reviewed || milestones.every(({ weight }) => weight === undefined), {
  path: ["milestones"], message: "Unreviewed scopes must omit all weights",
}).refine(({ reviewed, milestones }) => !reviewed || (
  milestones.every(({ weight }) => weight !== undefined) &&
  milestones.reduce((sum, { weight }) => sum + (weight ?? 0), 0) === 100
), {
  path: ["milestones"], message: "Reviewed scopes require a weight for every milestone and a total of 100",
});

const activity = z.strictObject({
  date: z.iso.date(),
  category: z.enum(["Research", "Architecture", "Deployment", "Verification", "Implementation", "Roadblock"]),
  title: text,
  detail: text,
});

const publicFields = {
  slug: z.string().regex(/^[a-z0-9]+(?:-[a-z0-9]+)*$/),
  title: text,
  progress: progress.optional(),
  blocker: text.optional(),
  nextMilestone: text.optional(),
  activity: z.array(activity).default([]),
};

const metadata = z.strictObject({
  ...publicFields,
  stage,
  order: z.number().int().positive(),
  summary: text,
  stack: z.array(text).min(1),
  dates: text.optional(),
  role: text.optional(),
  collaborators: text.optional(),
  diagram: text.optional(),
  links: z.array(z.strictObject({
    label: text,
    url: z.url({ protocol: /^https$/ }),
  })).default([]),
});

const portfolioMetadata = z.strictObject({
  ...publicFields,
  slug: z.literal("portfolio"),
  stage: z.literal("In development"),
});

export type Project = z.infer<typeof metadata> & { body: string };
type Portfolio = z.infer<typeof portfolioMetadata>;
export type ObservatoryEntry = Pick<Project | Portfolio, keyof typeof publicFields | "stage">;

export function getProjects(): Project[] {
  const directory = join(process.cwd(), "content", "projects");
  const slugs = new Set<string>();

  return readdirSync(directory).filter((file) => file.endsWith(".mdx")).map((file) => {
    const { data, content: body } = matter(readFileSync(join(directory, file), "utf8"));
    const result = metadata.safeParse(data);
    if (!result.success) throw new Error(`${file}: ${z.prettifyError(result.error)}`);
    const project = result.data;

    if (slugs.has(project.slug)) throw new Error(`${file}: duplicate project slug "${project.slug}"`);
    slugs.add(project.slug);

    const archived = project.stage === "Archived" || project.stage === "Discontinued";
    if (!archived && (!body.trim() || !project.dates || !project.role || !project.collaborators)) {
      throw new Error(`${file}: an active entry needs a write-up, dates, role, and collaborators`);
    }

    return { ...project, body };
  }).sort((a, b) => a.order - b.order || a.slug.localeCompare(b.slug));
}

export function getObservatoryManifest(): ObservatoryEntry[] {
  const file = "content/portfolio.json";
  const result = portfolioMetadata.safeParse(JSON.parse(readFileSync(join(process.cwd(), file), "utf8")));
  if (!result.success) throw new Error(`${file}: ${z.prettifyError(result.error)}`);

  return [...getProjects(), result.data].map(({ slug, title, stage, progress, blocker, nextMilestone, activity }) => ({
    slug, title, stage, progress, blocker, nextMilestone, activity,
  }));
}
