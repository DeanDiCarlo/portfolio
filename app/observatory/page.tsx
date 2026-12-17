import type { Metadata } from "next";
import { ArrowDown, ArrowUpRight } from "lucide-react";
import Image from "next/image";
import Link from "next/link";
import { ActivityFeed } from "@/components/ActivityFeed";
import { ArchiveLinks } from "@/components/ArchiveLinks";
import { ProjectHistory } from "@/components/ProjectHistory";
import { ProjectProgress } from "@/components/ProjectProgress";
import { StageBadge } from "@/components/StageBadge";
import { observatory } from "@/lib/observatory";
import { apiPort } from "@/lib/project-history";
import { getProjects } from "@/lib/projects";

export const metadata: Metadata = {
  title: "Project Observatory",
  description: "Project stages, milestone evidence, and a curated engineering log.",
};

const portfolioRepository = "https://github.com/DeanDiCarlo/portfolio";

export default function ObservatoryPage() {
  const projects = new Map(getProjects().map((project) => [project.slug, project]));
  const showHistory = apiPort(process.env.OBSERVATORY_API_PORT) !== null;
  if (process.env.OBSERVATORY_API_PORT && !showHistory) {
    console.warn("Import history disabled: OBSERVATORY_API_PORT must be a valid port allowed by Node Fetch. Try 8081.");
  }
  return (
    <>
      <header className="observatory-hero">
        <div>
          <p className="label hero-label"><span className="signal" aria-hidden="true" /> Project notebook / 02</p>
          <h1>Project<br />Observatory<span>.</span></h1>
          <p>I track what shipped, what the evidence supports, and what’s still open. A project’s stage and its scope completion tell different stories.</p>
          <nav aria-label="On this page" className="observatory-jumps">
            <a href="#scope">Project scope <ArrowDown size={14} aria-hidden="true" /></a>
            <a href="#log">Engineering log <ArrowDown size={14} aria-hidden="true" /></a>
          </nav>
        </div>
        <Image src="/observatory-mark.svg" width={600} height={300} alt="An Art Deco observatory above Pacific swells" />
      </header>

      <section id="scope" className="index-section" aria-labelledby="scope-title">
        <div className="section-heading">
          <h2 id="scope-title">Project scope</h2>
          <p className="label section-index">01 / {observatory.projects.length} entries</p>
        </div>
        <p className="section-note">I estimate progress by weighting milestones toward each project’s goal. These scores do not measure uptime or adoption. Archived and discontinued estimates are frozen.</p>
        <ol className="scope-list">
          {observatory.projects.map((entry, index) => {
            const project = projects.get(entry.slug);
            return (
              <li key={entry.slug} id={`scope-${entry.slug}`} className="scope-row">
                <span className="label row-number" aria-hidden="true">{String(index + 1).padStart(2, "0")}</span>
                <div className="scope-heading">
                  <h3>
                    {project?.body.trim() ? <Link href={`/projects/${entry.slug}`}>{entry.title}<ArrowUpRight size={16} aria-hidden="true" /></Link>
                      : entry.slug === "portfolio" ? <a href={portfolioRepository}>{entry.title}<ArrowUpRight size={16} aria-hidden="true" /></a>
                        : entry.title}
                  </h3>
                  <StageBadge stage={entry.stage} />
                  {entry.slug === "portfolio" && (
                    <div className="archive-actions">
                      <a href={`${portfolioRepository}/releases`}>Source releases <ArrowUpRight size={14} aria-hidden="true" /></a>
                    </div>
                  )}
                  {entry.frozen && project && <ArchiveLinks project={project} />}
                </div>
                <ProjectProgress project={entry}>
                  {showHistory && (
                    <ProjectHistory title={entry.title} slug={entry.slug} current={{
                      stage: entry.stage, scopeVersion: entry.progress?.version ?? null,
                      completion: entry.completion, frozen: entry.frozen,
                    }} />
                  )}
                </ProjectProgress>
              </li>
            );
          })}
        </ol>
      </section>

      <section id="log" className="index-section secondary" aria-labelledby="log-title">
        <div className="section-heading">
          <h2 id="log-title">Engineering log</h2>
          <p className="label section-index">02 / Dated notes</p>
        </div>
        <p className="section-note">Selected decisions, findings, and releases with a note on why each mattered.
          {observatory.asOf && <> Latest note: <time dateTime={observatory.asOf}>{observatory.asOf}</time>.</>}
        </p>
        <ActivityFeed notes={observatory.activity} projects={observatory.projects.map(({ slug, title }) => ({ slug, title }))} />
      </section>
    </>
  );
}
