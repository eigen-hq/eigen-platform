// What the operator found in the layers under the apps (E-212).
import { api } from "./api/client";
import type { components } from "./api/schema";
import type { Finding } from "./finding";

export { what, type Finding } from "./finding";

export type Health = components["schemas"]["CellHealth"];

/** The warnings no rule solves, which go to the ops agent (E-260, E-460). */
const defaults = ["oom", "restarts", "memory", "cert", "disk", "backup", "backup-target", "names-address", "restore-test", "capacity", "mail"];
export const isDefaultWarning = (f: Finding) => f.severity === "warn" && defaults.includes(f.id.split("/", 1)[0] ?? "");

/** What became of a warning, in words, or "": the ops agent has it, and
 * whether the admins were mailed. */
export function told(f: Finding): string {
  const w = f.warned ?? "";
  if (!f.task) return w;
  const mail = /^\d{4}-/.test(w) ? ", the admins were mailed" : w.startsWith("nobody: no admin") ? ", no admin has a mail address" : w.startsWith("with the cell's incident") ? ", part of the cell's incident" : w.startsWith("with the cell's planned work") ? ", held by planned work: no mail" : "";
  return `the ops agent took it up${mail}`;
}

/** The findings about one machine. */
export const onMachine = (h: Health | null, name: string) =>
  h?.findings.filter((f) => [`machine/${name}`, `runtime/${name}`, `disk/${name}`].includes(f.id)) ?? [];

/** Since when, if the operator ever checked. */
export const known = (f: Finding) => !f.since.startsWith("0001-");

// healthOf reads the findings, or null when they cannot be read: the views
// show their own data without them.
export const healthOf = (): Promise<Health | null> =>
  api.GET("/v0/health").then(
    (r) => r.data ?? null,
    () => null,
  );

export type Work = components["schemas"]["PlannedWork"];

const clock = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });

/** Planned work on a machine in a few words (E-421): what it is, and for a
 * window until when and who set it. */
export function plannedWords(w: Work): string {
  if (w.kind === "window") return `Planned work until ${clock(w.until!)}${w.by ? `, set by ${w.by}` : ""}`;
  if (w.kind === "packages") return "Updating its system";
  return "Restarting as planned";
}

/** What planned work means for the cell, in one sentence. */
export function plannedLine(w: Work): string {
  if (w.kind === "window") return `Until ${clock(w.until!)}${w.by ? `, set by ${w.by}` : ""}: the cell leaves it alone and raises no alarm meanwhile.`;
  if (w.kind === "packages") return "It updates its system: the cell leaves it alone until the update ends.";
  return "It restarts: the cell waits for it to come back.";
}

/** The short tag of a machine with planned work. */
export const plannedTag = (w: Work) => (w.kind === "window" ? "planned work" : w.kind === "packages" ? "updating" : "restarting");

/** The findings planned work on machine holds: they count only once it ended. */
export const heldBy = (h: Health | null, machine: string) => h?.findings.filter((f) => f.planned === machine) ?? [];
