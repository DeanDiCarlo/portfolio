import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import matter from "gray-matter";
import { z } from "zod";

const stage = z.enum(["Completed Study", "In Staging", "Local MVP", "Discovery", "Archived", "Discontinued"]);
const text = z.string().trim().min(1);

const metadata = z.strictObject({
  slug: z.string().regex(/^[a-z0-9]+(?:-[a-z0-9]+)*$/),
  title: text,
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

export type Project = z.infer<typeof metadata> & { body: string };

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
