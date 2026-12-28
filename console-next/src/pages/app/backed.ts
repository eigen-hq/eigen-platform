// How safe an app is by its backups.
import type { components } from "$lib/api/schema";
import type { Standing } from "../../parts/Stand.svelte";

type Gap = components["schemas"]["BackupGap"];
const says: Record<Gap["state"], Standing> = {
  new: { say: "First one comes soon" },
  none: { say: "No backup", tone: "bad" },
  failed: { say: "Last one failed", tone: "bad" },
  late: { say: "Late", tone: "look" },
  incomplete: { say: "Not everything in it", tone: "look" },
};
export const backupStands = (gap: Gap | undefined, many: number): Standing => (gap ? says[gap.state] : many ? { say: "Backed up" } : { say: "None yet" });
