import { ArrowRight, ArrowUpRight } from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import { StageBadge } from "@/components/StageBadge";
import type { Project } from "@/lib/projects";

const evidence: Partial<Record<string, { kind: string; href: string; label: string }>> = {
  finsight: { kind: "Research", href: "#results", label: "Read the results" },
  redbrick: { kind: "Client work", href: "#evidence", label: "Check the migration" },
  teach: { kind: "Consulting", href: "#walkthrough", label: "See the walkthrough" },
};

export function ProjectSummary({ project }: { project: Project }) {
  const note = evidence[project.slug];
  if (note) return (
    <li className="study-column">
      <div className="study-meta">
        <span className="label">{String(project.order).padStart(2, "0")} / {note.kind}</span>
        <StageBadge stage={project.stage} />
      </div>
      <Link href={`/projects/${project.slug}`} className="study-main">
        {project.diagram && <Image className="study-plate" src={`/projects/${project.slug}.svg`} width={280} height={96} alt="" />}
        <h3>{project.title}<ArrowUpRight aria-hidden="true" size={22} /></h3>
        <p>{project.summary}</p>
      </Link>
      <p className="stack">{project.stack.join(" / ")}</p>
      <a className="study-proof" href={`/projects/${project.slug}${note.href}`}>{note.label} <ArrowRight size={15} aria-hidden="true" /></a>
    </li>
  );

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
