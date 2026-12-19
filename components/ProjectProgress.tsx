import type { ReactNode } from "react";
import type { ObservatoryProject } from "@/lib/observatory";

const statuses = {
  complete: "Complete",
  "in-progress": "In progress",
  pending: "Pending",
  blocked: "Blocked",
};

export function MilestoneList({ project }: { project: ObservatoryProject }) {
  if (!project.progress) return null;
  return (
    <ul className="milestone-list">
      {project.progress.milestones.map((milestone, index) => (
        <li key={`${index}-${milestone.name}`}>
          <span className="label">{project.frozen && milestone.status === "pending" ? "Unfinished" : statuses[milestone.status]}{milestone.weight !== undefined && ` / ${milestone.weight}% weight`}</span>
          <strong>{milestone.name}</strong>
          {milestone.evidence && <p>{milestone.evidence}</p>}
        </li>
      ))}
    </ul>
  );
}

export function ProjectProgress({ project, children }: { project: ObservatoryProject; children?: ReactNode }) {
  const { blocker, completion, frozen, nextMilestone, progress, title } = project;
  return (
    <div className="progress-panel">
      <p className="label progress-label">
        {frozen && <span>Frozen scope / </span>}
        {completion === null ? "Scope not scored" : `${completion}% estimated completion`}
      </p>
      {completion !== null && (
        <progress aria-label={`${title} estimated scope completion`} max={100} value={completion} />
      )}
      {nextMilestone && <p><strong>Next:</strong> {nextMilestone}</p>}
      {!progress && blocker && <p><strong>Blocker:</strong> {blocker}</p>}
      {progress && (
        <details className="progress-details">
          <summary aria-label={`Milestone evidence for ${title}`}>Milestone evidence</summary>
          <p className="label">Scope / Version {progress.version}</p>
          <p>{progress.scope}{progress.reason ? ` (${progress.reason})` : ""}</p>
          {frozen && <p>This is historical scope, not an active roadmap.</p>}
          {blocker && <p><strong>Blocker:</strong> {blocker}</p>}
          <MilestoneList project={project} />
        </details>
      )}
      {children}
    </div>
  );
}
