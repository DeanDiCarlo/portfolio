import { ArrowUpRight } from "lucide-react";
import Link from "next/link";
import { ArchiveLinks } from "@/components/ArchiveLinks";
import { ProjectHistory } from "@/components/ProjectHistory";
import { MilestoneList } from "@/components/ProjectProgress";
import { StageBadge } from "@/components/StageBadge";
import type { ObservatoryProject } from "@/lib/observatory";
import type { Project } from "@/lib/projects";

const portfolioRepository = "https://github.com/DeanDiCarlo/portfolio";

export function ObservatoryRecord({ entry, project, showHistory }: {
  entry: ObservatoryProject; project?: Project; showHistory: boolean;
}) {
  const { slug, title, stage, completion, frozen, progress, nextMilestone, blocker } = entry;
  return (
    <li id={`scope-${slug}`} className="scope-row">
      <details className="scope-record">
        <summary className="scope-summary">
          <span className="scope-name">{title}</span>
          <StageBadge stage={stage} />
          {completion !== null && (
            <span className="scope-meter" aria-hidden="true"><span style={{ width: `${completion}%` }} /></span>
          )}
          <span className="scope-score">
            {completion === null ? <small>Scope not scored</small> : <>{completion}% <span className="sr-only">estimated scope completion</span></>}
          </span>
          <span className="scope-toggle" aria-hidden="true" />
        </summary>
        <div className="scope-detail">
          <div className="scope-brief">
            <div>
              {progress ? (
                <>
                  <p className="label">Scope / Version {progress.version}</p>
                  <p className="scope-goal">{progress.scope}</p>
                  {progress.reason && <p>{progress.reason}</p>}
                </>
              ) : <p>No scope has been documented.</p>}
              {frozen && <p className="scope-frozen">This is historical scope, not an active roadmap.</p>}
            </div>
            {(nextMilestone || blocker) && (
              <dl className="scope-next">
                {nextMilestone && <div><dt className="label">Next milestone</dt><dd>{nextMilestone}</dd></div>}
                {blocker && <div><dt className="label">Blocker</dt><dd>{blocker}</dd></div>}
              </dl>
            )}
          </div>
          {project?.body.trim() && (
            <div className="scope-links">
              <Link href={`/projects/${slug}`}>Read case study<span className="sr-only">: {title}</span> <ArrowUpRight size={14} aria-hidden="true" /></Link>
            </div>
          )}
          {slug === "portfolio" && (
            <div className="scope-links">
              <a href={portfolioRepository}>Source repository <ArrowUpRight size={14} aria-hidden="true" /></a>
              <a href={`${portfolioRepository}/releases`}>Source releases <ArrowUpRight size={14} aria-hidden="true" /></a>
            </div>
          )}
          {frozen && project && <ArchiveLinks project={project} />}
          {progress && (
            <div className="scope-evidence">
              <p className="label">Milestone evidence</p>
              {entry.completion !== null && entry.progress && (
                <>
                  <div className="scope-strip" aria-hidden="true">
                    {entry.progress.milestones.map((milestone, index) => (
                      <span key={index} data-status={milestone.status} style={{ flexGrow: milestone.weight }} />
                    ))}
                  </div>
                  <ul className="scope-key">
                    <li><span data-status="complete" aria-hidden="true" />Complete</li>
                    <li><span data-status="in-progress" aria-hidden="true" />In progress</li>
                    <li><span data-status="pending" aria-hidden="true" />{frozen ? "Unfinished" : "Pending"}</li>
                    <li><span data-status="blocked" aria-hidden="true" />Blocked</li>
                  </ul>
                </>
              )}
              <MilestoneList project={entry} />
            </div>
          )}
          {showHistory && (
            <div className="scope-history">
              <ProjectHistory title={title} slug={slug} current={{
                stage, scopeVersion: progress?.version ?? null, completion, frozen,
              }} />
            </div>
          )}
        </div>
      </details>
    </li>
  );
}
