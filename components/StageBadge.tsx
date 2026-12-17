import type { Project } from "@/lib/projects";

export function StageBadge({ stage }: { stage: Project["stage"] }) {
  return <span className="stage"><span aria-hidden="true" />{stage}</span>;
}
