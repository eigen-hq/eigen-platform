// What the operator found in the layers under the apps (E-212).
import { byWhom } from "./who.ts";
import { api } from "./api/client";
import type { components } from "./api/schema";
import type { Finding } from "./finding";
import { clock24 } from "./time";

export { what } from "./finding";

export type Health = components["schemas"]["CellHealth"];

/** The warnings no rule solves, which go to the ops agent (E-260, E-460). */
const defaults = ["oom", "restarts", "memory", "evicted", "pressure", "system-updates", "reboot", "clock", "cert", "disk", "disk-failing", "system-disk", "volume", "backup", "backup-target", "platform-db-backup", "identity-db-backup", "database-version", "names-address", "restore-test", "capacity", "mail", "admin-mail", "mail-server", "channel", "metrics", "vulns", "vuln-db"];
export const isDefaultWarning = (f: Finding) => f.severity === "warn" && defaults.includes(f.id.split("/", 1)[0] ?? "");

/** The findings about one machine. */
export const onMachine = (h: Health | null, name: string) =>
  h?.findings.filter((f) => [`machine/${name}`, `runtime/${name}`, `disk/${name}`, `system-disk/${name}`, `pressure/${name}`, `system-updates/${name}`, `reboot/${name}`, `clock/${name}`, `disk-failing/${name}`].includes(f.id)) ?? [];

// healthOf reads the findings, or null when they cannot be read: the views
// show their own data without them.
export const healthOf = (): Promise<Health | null> =>
  api.GET("/v0/health").then(
    (r) => r.data ?? null,
    () => null,
  );

type Work = components["schemas"]["PlannedWork"];


/** What planned work means for the cell, in one sentence. */
export function plannedLine(w: Work): string {
  if (w.kind === "window") return `Until ${clock24(w.until!)}${w.by ? `, set by ${byWhom(w.by)}` : ""}: the cell leaves it alone and raises no alarm meanwhile.`;
  if (w.kind === "packages") return "It updates its system: the cell leaves it alone until the update ends.";
  return "It restarts: the cell waits for it to come back.";
}

/** The short tag of a machine with planned work. */
export const plannedTag = (w: Work) => (w.kind === "window" ? "planned work" : w.kind === "packages" ? "updating" : "restarting");

/** The findings planned work on machine holds: they count only once it ended. */
export const heldBy = (h: Health | null, machine: string) => h?.findings.filter((f) => f.planned === machine) ?? [];
