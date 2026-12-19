import { evaluate } from "@mdx-js/mdx";
import { ArrowLeft, ArrowUp, ArrowUpRight, Maximize2 } from "lucide-react";
import type { Metadata } from "next";
import Image from "next/image";
import Link from "next/link";
import { notFound } from "next/navigation";
import type { ReactNode } from "react";
import * as runtime from "react/jsx-runtime";
import { Decision } from "@/components/Decision";
import { ProjectProgress } from "@/components/ProjectProgress";
import { StageBadge } from "@/components/StageBadge";
import { observatory } from "@/lib/observatory";
import { getProjects } from "@/lib/projects";
import { pageMetadata } from "@/lib/site";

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
  return pageMetadata(`/projects/${project.slug}`, project.title, project.summary);
}

function Study({ sections, children }: { sections: [string, string][]; children: ReactNode }) {
  return (
    <div className="case-reading">
      <nav aria-label="In this study" className="case-index">
        <p className="label">In this study</p>
        {sections.map(([id, label]) => <a key={id} href={`#${id}`}>{label}</a>)}
        <a href="#case-scope-title">Project scope</a>
      </nav>
      <div className="prose">{children}</div>
    </div>
  );
}

export default async function ProjectPage({ params }: RouteProps) {
  const project = findProject((await params).slug);
  const progress = observatory.projects.find(({ slug }) => slug === project.slug);
  const { default: Content } = await evaluate(project.body, runtime);
  const diagramSrc = `/projects/${project.slug}.svg`;

  return (
    <article className="case-page" id="study">
      <header className="reading-header project-header">
        <Link href="/#work" className="back-link"><ArrowLeft size={15} aria-hidden="true" /> Back to work</Link>
        <div className="case-opening">
          <div>
            <div className="project-kicker">
              <p className="label">Case study / {String(project.order).padStart(2, "0")}</p>
              <StageBadge stage={project.stage} />
            </div>
            <h1>{project.title}<span>.</span></h1>
            <p className="lead">{project.summary}</p>
            {project.links.length > 0 && (
              <ul aria-label="Project references" className="reference-links">
                {project.links.map(({ label, url }) => (
                  <li key={url}><a href={url}>{label} <ArrowUpRight size={14} aria-hidden="true" /></a></li>
                ))}
              </ul>
            )}
          </div>
          {project.diagram && (
            <figure className="case-diagram">
              <a href={diagramSrc} aria-label={`Open ${project.title} diagram at full size`}>
                <Image src={diagramSrc} width={280} height={96} alt="" loading="eager" />
                <Maximize2 size={16} aria-hidden="true" />
              </a>
              <figcaption><span className="label">Fig. 01</span> {project.diagram}</figcaption>
            </figure>
          )}
        </div>
        <dl className="project-facts">
          {project.role && <div><dt>Role</dt><dd>{project.role}</dd></div>}
          {project.dates && <div><dt>Dates</dt><dd>{project.dates}</dd></div>}
          {project.collaborators && <div><dt>Collaborators</dt><dd>{project.collaborators}</dd></div>}
          <div><dt>Stack</dt><dd>{project.stack.join(", ")}</dd></div>
        </dl>
      </header>
      <Content components={{ Decision, Study }} />
      {progress && (
        <section className="case-scope" aria-labelledby="case-scope-title" data-scope={progress.frozen ? "frozen" : progress.completion === 100 ? "complete" : "open"}>
          <div>
            <h2 id="case-scope-title">Project scope</h2>
            <div className="case-scope-links">
              <Link href={`/observatory#scope-${project.slug}`}>View in Observatory <ArrowUpRight size={14} aria-hidden="true" /></Link>
              <a href="#study">Back to top <ArrowUp size={14} aria-hidden="true" /></a>
            </div>
          </div>
          <ProjectProgress project={progress} />
        </section>
      )}
    </article>
  );
}
