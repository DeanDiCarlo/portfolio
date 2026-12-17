import { ArrowUpRight } from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import { StageBadge } from "@/components/StageBadge";
import type { Project } from "@/lib/projects";

export function ProjectSummary({ project }: { project: Project }) {
  return (
    <li className="project-row">
      <Link href={`/projects/${project.slug}`} className="project-link">
        <span className="label row-number" aria-hidden="true">{String(project.order).padStart(2, "0")}</span>
        <div className="project-summary">
          <div className="project-summary-heading">
            <h3>{project.title}</h3>
            <StageBadge stage={project.stage} />
          </div>
          <p>{project.summary}</p>
          <p className="stack">{project.stack.join(" / ")}</p>
        </div>
        {project.diagram && (
          <Image className="project-sketch" src={`/projects/${project.slug}.svg`} width={280} height={96} alt="" />
        )}
        <ArrowUpRight className="row-arrow" aria-hidden="true" size={21} strokeWidth={1.55} />
      </Link>
    </li>
  );
}
