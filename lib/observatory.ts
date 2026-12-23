import snapshot from "../generated/observatory.json" with { type: "json" };
import type { ObservatoryEntry } from "@/lib/projects";

export type ObservatoryProject = Omit<ObservatoryEntry, "activity"> & {
  completion: number | null;
  frozen: boolean;
};

export type ObservatoryNote = ObservatoryEntry["activity"][number] & { slug: string };

type Snapshot = {
  projects: ObservatoryProject[];
  activity: ObservatoryNote[];
  asOf: string;
};

export const observatory = snapshot as Snapshot;
