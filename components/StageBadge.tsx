import type { ObservatoryEntry } from "@/lib/projects";

export function StageBadge({ stage }: { stage: ObservatoryEntry["stage"] }) {
  return <span className="stage"><span aria-hidden="true" />{stage}</span>;
}
