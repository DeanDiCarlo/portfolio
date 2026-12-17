import { ArrowUpRight } from "lucide-react";
import type { Project } from "@/lib/projects";

export function ArchiveLinks({ project }: { project: Pick<Project, "title" | "links"> }) {
  if (!project.links.length) return null;
  return (
    <div className="archive-actions">
      {project.links.map(({ label, url }) => (
        <a key={url} href={url}>
          Visit site{project.links.length > 1 ? `: ${label}` : ""}<span className="sr-only"> ({project.title})</span>
          <ArrowUpRight size={14} aria-hidden="true" />
        </a>
      ))}
      <p>Archived work. The site may not be maintained.</p>
    </div>
  );
}
