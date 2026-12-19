import type { MetadataRoute } from "next";
import { getProjects } from "@/lib/projects";
import { origin } from "@/lib/site";

export default function sitemap(): MetadataRoute.Sitemap {
  const site = origin;
  if (!site) return [];
  const studies = getProjects().filter((project) => project.body.trim()).map(({ slug }) => `/projects/${slug}`);
  return ["/", "/about", "/observatory", ...studies].map((path) => ({ url: new URL(path, site).href }));
}
