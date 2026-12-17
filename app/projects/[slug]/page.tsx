import { evaluate } from "@mdx-js/mdx";
import { ArrowLeft, ArrowUpRight } from "lucide-react";
import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";
import { notFound } from "next/navigation";
import * as runtime from "react/jsx-runtime";
import { Decision } from "@/components/Decision";
import { ProjectProgress } from "@/components/ProjectProgress";
import { StageBadge } from "@/components/StageBadge";
import { observatory } from "@/lib/observatory";
import { getProjects } from "@/lib/projects";

type RouteProps = { params: Promise<{ slug: string }> };

export const dynamicParams = false;

export function generateStaticParams() {
  return getProjects().filter((p) => p.body.trim()).map(({ slug }) => ({ slug }));
}

function findProject(slug: string) {
  return getProjects().find((p) => p.slug === slug && p.body.trim()) ?? notFound();
}

export async function generateMetadata({ params }: RouteProps): Promise<Metadata> {
  const project = findProject((await params).slug);
  return { title: project.title, description: project.summary };
}

export default async function ProjectPage({ params }: RouteProps) {
  const project = findProject((await params).slug);
  const progress = observatory.projects.find(({ slug }) => slug === project.slug);
  const { default: Content } = await evaluate(project.body, runtime);

  return (
    <article className="reading-page">
      <header className="reading-header project-header">
        <Link href="/#work" className="back-link"><ArrowLeft size={15} aria-hidden="true" /> Back to work</Link>
        <div className="project-kicker">
          <p className="label">Project / {String(project.order).padStart(2, "0")}</p>
          <StageBadge stage={project.stage} />
        </div>
        <h1>{project.title}<span>.</span></h1>
        <p className="lead">{project.summary}</p>
        <dl className="project-facts">
          {project.dates && <div><dt>Dates</dt><dd>{project.dates}</dd></div>}
          {project.role && <div><dt>Role</dt><dd>{project.role}</dd></div>}
          {project.collaborators && <div><dt>Collaborators</dt><dd>{project.collaborators}</dd></div>}
          <div><dt>Stack</dt><dd>{project.stack.join(", ")}</dd></div>
        </dl>
        {project.links.length > 0 && (
          <ul aria-label="Project references" className="reference-links">
            {project.links.map(({ label, url }) => (
              <li key={url}><a href={url}>{label} <ArrowUpRight size={14} aria-hidden="true" /></a></li>
            ))}
          </ul>
        )}
      </header>
      {project.diagram && (
        <figure className="case-diagram">
          <Image src={`/projects/${project.slug}.svg`} width={280} height={96} alt="" />
          <figcaption><span className="label">Fig. 01</span> {project.diagram}</figcaption>
        </figure>
      )}
      {progress && (
        <section className="case-scope" aria-labelledby="case-scope-title">
          <div>
            <h2 id="case-scope-title">Project scope</h2>
            <Link href={`/observatory#scope-${project.slug}`}>View in Observatory <ArrowUpRight size={14} aria-hidden="true" /></Link>
          </div>
          <ProjectProgress project={progress} />
        </section>
      )}
      <div className="prose"><Content components={{ Decision }} /></div>
    </article>
  );
}
